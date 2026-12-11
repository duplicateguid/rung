package github

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/cli/go-gh/v2/pkg/api"
)

const (
	stateOpen          = "OPEN"
	statusCompleted    = "COMPLETED"
	typeStatusContext  = "StatusContext"
	ruleRequiredChecks = "required_status_checks"
	unknownCheck       = "unknown"
	stateSuccess       = "SUCCESS"
	msgNoPull          = "pull request %s not found"
)

// checkOutcome is how one check on the head commit ended.
type checkOutcome string

const (
	outcomePass    checkOutcome = "pass"
	outcomePending checkOutcome = "pending"
	outcomeFail    checkOutcome = "fail"
)

var passingConclusions = []string{stateSuccess, "NEUTRAL", "SKIPPED"}

const pullQuery = `query($owner:String!,$name:String!,$number:Int!,$after:String){
repository(owner:$owner,name:$name){pullRequest(number:$number){
state isDraft headRefName baseRefName
commits(last:1){nodes{commit{statusCheckRollup{contexts(first:100,after:$after){
pageInfo{hasNextPage endCursor}
nodes{__typename ... on CheckRun{name status conclusion} ... on StatusContext{context state}}}}}}}}}}`

const threadsQuery = `query($owner:String!,$name:String!,$number:Int!,$after:String){
repository(owner:$owner,name:$name){pullRequest(number:$number){
reviewThreads(first:100,after:$after){pageInfo{hasNextPage endCursor} nodes{isResolved}}}}}`

// check is one entry of a status check rollup: a check run (Name, Status, Conclusion) or a commit status
// (Context, State).
type check struct {
	Typename   string `json:"__typename"`
	Name       string
	Status     string
	Conclusion string
	Context    string
	State      string
}

func (c check) label() string {
	if c.Typename == typeStatusContext {
		return c.Context
	}
	return c.Name
}

func (c check) outcome() checkOutcome {
	if c.Typename == typeStatusContext {
		switch c.State {
		case stateSuccess:
			return outcomePass
		case "PENDING", "EXPECTED":
			return outcomePending
		}
		return outcomeFail
	}
	if c.Status != statusCompleted {
		return outcomePending
	}
	if slices.Contains(passingConclusions, c.Conclusion) {
		return outcomePass
	}
	return outcomeFail
}

type pull struct {
	State       string
	IsDraft     bool
	HeadRefName string
	BaseRefName string
	Commits     struct {
		Nodes []struct {
			Commit struct {
				StatusCheckRollup *struct {
					Contexts struct {
						PageInfo pageInfo
						Nodes    []check
					}
				}
			}
		}
	}
}

// page returns the pull request's checks on this page and the page cursor.
func (p pull) page() ([]check, pageInfo) {
	if len(p.Commits.Nodes) == 0 || p.Commits.Nodes[0].Commit.StatusCheckRollup == nil {
		return nil, pageInfo{}
	}
	contexts := p.Commits.Nodes[0].Commit.StatusCheckRollup.Contexts
	return contexts.Nodes, contexts.PageInfo
}

// NotReadyReasons lists why the pull request is not ready for the close-out audit; none means ready. Ready means
// open, not a draft, every check green, every required check reported, no unresolved review thread and no open pull
// request targeting its head branch.
func (c *Client) NotReadyReasons(ctx context.Context, ref PRRef) ([]string, error) {
	pr, checks, err := c.pullWithChecks(ctx, ref)
	if err != nil {
		return nil, err
	}
	var reasons []string
	if pr.State != stateOpen {
		reasons = append(reasons, fmt.Sprintf("PR is %s, not %s", pr.State, stateOpen))
	}
	if pr.IsDraft {
		reasons = append(reasons, "PR is a draft")
	}
	reasons = append(reasons, checkReasons(checks)...)
	required, err := c.requiredChecks(ctx, ref, pr.BaseRefName)
	if err != nil {
		return nil, err
	}
	reasons = append(reasons, missingCheckReasons(checks, required)...)
	more, err := c.reviewReasons(ctx, ref, pr.HeadRefName)
	if err != nil {
		return nil, err
	}
	return append(reasons, more...), nil
}

// reviewReasons covers unresolved review threads and open pull requests into the head branch.
func (c *Client) reviewReasons(ctx context.Context, ref PRRef, head string) ([]string, error) {
	unresolved, err := c.unresolvedThreads(ctx, ref)
	if err != nil {
		return nil, err
	}
	var reasons []string
	if unresolved > 0 {
		reasons = append(reasons, fmt.Sprintf("%d unresolved review thread(s)", unresolved))
	}
	blockers, err := c.openPRsInto(ctx, ref, head)
	if err != nil {
		return nil, err
	}
	if len(blockers) > 0 {
		reasons = append(reasons, fmt.Sprintf("open block PR(s) targeting %s: %s", head, strings.Join(blockers, ", ")))
	}
	return reasons, nil
}

func queryVars(ref PRRef, after string) map[string]any {
	vars := map[string]any{"owner": ref.Owner, "name": ref.Repo, "number": ref.Number}
	if after != "" {
		vars["after"] = after
	}
	return vars
}

func (c *Client) pullWithChecks(ctx context.Context, ref PRRef) (pull, []check, error) {
	var checks []check
	after := ""
	for {
		var data struct {
			Repository struct{ PullRequest *pull }
		}
		if err := c.gql.DoWithContext(ctx, pullQuery, queryVars(ref, after), &data); err != nil {
			return pull{}, nil, fmt.Errorf("read %s: %w", ref, err)
		}
		pr := data.Repository.PullRequest
		if pr == nil {
			return pull{}, nil, fmt.Errorf(msgNoPull, ref)
		}
		nodes, info := pr.page()
		checks = append(checks, nodes...)
		if !info.HasNextPage {
			return *pr, checks, nil
		}
		after = info.EndCursor
	}
}

func checkReasons(checks []check) []string {
	var reasons []string
	for _, ch := range checks {
		if outcome := ch.outcome(); outcome != outcomePass {
			name := ch.label()
			if name == "" {
				name = unknownCheck
			}
			reasons = append(reasons, fmt.Sprintf("check %s is %s", name, outcome))
		}
	}
	return reasons
}

func missingCheckReasons(checks []check, required map[string]bool) []string {
	missing := maps.Clone(required)
	for _, ch := range checks {
		delete(missing, ch.label())
	}
	var reasons []string
	for _, name := range slices.Sorted(maps.Keys(missing)) {
		reasons = append(reasons, fmt.Sprintf("required check %s has not reported", name))
	}
	return reasons
}

type requiredCheck struct {
	Context string `json:"context"`
}

type branchRule struct {
	Type       string `json:"type"`
	Parameters struct {
		Checks []requiredCheck `json:"required_status_checks"`
	} `json:"parameters"`
}

// requiredChecks names the checks the base branch requires, from branch protection and rulesets.
func (c *Client) requiredChecks(ctx context.Context, ref PRRef, base string) (map[string]bool, error) {
	names := map[string]bool{}
	if err := c.protectionChecks(ctx, ref, base, names); err != nil {
		return nil, err
	}
	rules, err := listAll[branchRule](ctx, c, ref.repoPath("/rules/branches/%s", escapeBranch(base)))
	if err != nil {
		return nil, err
	}
	for _, rule := range rules {
		if rule.Type == ruleRequiredChecks {
			addChecks(names, rule.Parameters.Checks)
		}
	}
	delete(names, "")
	return names, nil
}

// protectionChecks adds branch protection's required checks; a branch without protection answers 404.
func (c *Client) protectionChecks(ctx context.Context, ref PRRef, base string, names map[string]bool) error {
	var protection struct {
		Checks   []requiredCheck `json:"checks"`
		Contexts []string        `json:"contexts"`
	}
	path := ref.repoPath("/branches/%s/protection/required_status_checks", escapeBranch(base))
	if err := c.get(ctx, path, &protection); err != nil {
		var httpErr *api.HTTPError
		if errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusNotFound {
			return nil
		}
		return err
	}
	addChecks(names, protection.Checks)
	for _, name := range protection.Contexts {
		names[name] = true
	}
	return nil
}

func addChecks(names map[string]bool, checks []requiredCheck) {
	for _, ch := range checks {
		names[ch.Context] = true
	}
}

func (c *Client) unresolvedThreads(ctx context.Context, ref PRRef) (int, error) {
	count, after := 0, ""
	for {
		var data struct {
			Repository struct {
				PullRequest *struct {
					ReviewThreads struct {
						PageInfo pageInfo
						Nodes    []struct{ IsResolved bool }
					}
				}
			}
		}
		if err := c.gql.DoWithContext(ctx, threadsQuery, queryVars(ref, after), &data); err != nil {
			return 0, fmt.Errorf("read review threads of %s: %w", ref, err)
		}
		if data.Repository.PullRequest == nil {
			return 0, fmt.Errorf(msgNoPull, ref)
		}
		threads := data.Repository.PullRequest.ReviewThreads
		for _, node := range threads.Nodes {
			if !node.IsResolved {
				count++
			}
		}
		if !threads.PageInfo.HasNextPage {
			return count, nil
		}
		after = threads.PageInfo.EndCursor
	}
}

// openPRsInto lists, as "#n", the open pull requests whose base is branch.
func (c *Client) openPRsInto(ctx context.Context, ref PRRef, branch string) ([]string, error) {
	prs, err := listAll[struct {
		Number int `json:"number"`
	}](ctx, c, ref.repoPath("/pulls?state=open&base=%s", queryEscape(branch)))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range prs {
		out = append(out, fmt.Sprintf("#%d", p.Number))
	}
	return out, nil
}

// IsOpenDefaultBranchPR reports whether the pull request is open against its repository's default branch.
func (c *Client) IsOpenDefaultBranchPR(ctx context.Context, ref PRRef) (bool, error) {
	var pr restPull
	if err := c.get(ctx, ref.pullPath(), &pr); err != nil {
		return false, err
	}
	var repo struct {
		DefaultBranch string `json:"default_branch"`
	}
	if err := c.get(ctx, ref.repoPath(""), &repo); err != nil {
		return false, err
	}
	return strings.EqualFold(pr.State, stateOpen) && pr.Base.Ref == repo.DefaultBranch, nil
}
