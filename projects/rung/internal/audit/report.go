package audit

import (
	"errors"
	"slices"
	"strings"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

// Input is everything one adherence report is built from.
type Input struct {
	Reader      Reader
	Coordinator Coordinator
	// Blocks are the plan's descriptors (ParseBlocks or LoadBlocks).
	Blocks []model.Descriptor
	Rules  *rules.Rules
	// Overrides are the recorded U0 acceptances (ParseOverrides or LoadOverrides).
	Overrides []Override
	// IntegrationBranch fills integration_branch on blocks that lack one; optional.
	IntegrationBranch string
	// Scope narrows the report to one pull request; nil audits every spawn, in one unscoped fix round.
	Scope *ReviewScope
}

// BlockStatus is a declared block's outcome.
type BlockStatus string

// BlockStatus values.
const (
	// StatusOK: every used pair is one the selector allows.
	StatusOK BlockStatus = "ok"
	// StatusEffortNotRecorded: the families are allowed but some calls have no recorded effort.
	StatusEffortNotRecorded BlockStatus = "effort_not_recorded"
	// StatusJustified: every mismatched pair is covered by a recorded U0 acceptance.
	StatusJustified BlockStatus = "justified"
	// StatusMismatch: a used pair is not allowed and no acceptance covers it.
	StatusMismatch BlockStatus = "mismatch"
	// StatusNoSession: no spawn ran the block.
	StatusNoSession BlockStatus = "no_session"
	// StatusCloud: the block ran in the cloud, so its usage is not available locally.
	StatusCloud BlockStatus = "cloud_usage_not_local"
)

// Report roles: where each call's cost is counted in the totals.
const (
	RoleCoordinator          = "coordinator"
	RoleCoordinatorSubagents = "coordinator_subagents"
	RoleSubCoordinators      = "sub_coordinators"
	RoleBlocks               = "blocks"
	RoleTaskAgentBlocks      = "task_agent_blocks"
	RoleUnmatched            = "unmatched"
	RoleUndeclaredComments   = "undeclared_pr_comment_blocks"
)

var roleOrder = []string{
	RoleCoordinator, RoleCoordinatorSubagents, RoleSubCoordinators, RoleBlocks, RoleTaskAgentBlocks, RoleUnmatched,
	RoleUndeclaredComments,
}

// FindingSpawnFailed: a block's only spawn attempts failed to start.
const FindingSpawnFailed SpawnFinding = "spawn_failed"

// FindingUndeclaredBlock: a PR-comment block ran that the plan does not declare.
const FindingUndeclaredBlock = "undeclared_added_block"

// Report exit codes: clean, or findings to fix.
const (
	reportExitClean    = 0
	reportExitFindings = 1
)

// Report is the adherence audit of one coordinator session.
type Report struct {
	Coordinator       Coordinator    `json:"coordinator"`
	IntegrationBranch string         `json:"integration_branch,omitempty"`
	Summary           ReportSummary  `json:"summary"`
	Blocks            []BlockEntry   `json:"blocks"`
	UnmatchedSpawns   []UnmatchedRow `json:"unmatched_spawns"`
	CommentRounds     CommentRounds  `json:"pr_comment_rounds"`
	// Findings lists the report-level findings: undeclared PR-comment blocks.
	Findings []ReportFinding `json:"findings"`
	// R4bBlocks are the blocks the selector routed to rule R4b, whose certainty inputs deserve a second look.
	R4bBlocks []string `json:"r4b_blocks"`
	// SkippedOtherCoordinator lists sessions that looked like spawns but belong to another coordinator.
	SkippedOtherCoordinator []string `json:"skipped_other_coordinator"`
	// UnpricedModels lists model ids whose unbilled calls have no price-table rate, so add no dollars.
	UnpricedModels []string `json:"unpriced_models"`
	// UntieredModels lists model ids with aggregated usage records (several calls in one record) priced at the base
	// rate, because a long-prompt tier needs each call's prompt length.
	UntieredModels []string `json:"untiered_models"`
	// UnpricedCalls lists, as "model: reason", unbilled calls whose speed or inference geo has no price in the table,
	// so add no dollars.
	UnpricedCalls []string `json:"unpriced_calls"`
	Totals        Totals   `json:"totals"`
	// AmbiguousBlockIDs maps a spawn block id that matched several declared ids to those ids.
	AmbiguousBlockIDs map[string][]string `json:"ambiguous_block_ids"`
	Usage             UsageSummary        `json:"usage"`
	ExcludedByScope   ExcludedSummary     `json:"excluded_by_pr_scope"`
	ExitCode          int                 `json:"exit_code"`
}

// HasFindings reports whether the audit found something to fix.
func (r *Report) HasFindings() bool { return r.ExitCode != reportExitClean }

// ReportSummary counts the outcomes.
type ReportSummary struct {
	Blocks                int     `json:"blocks"`
	UnmatchedSpawns       int     `json:"unmatched_spawns"`
	MismatchedBlocks      int     `json:"mismatched_blocks"`
	JustifiedBlocks       int     `json:"justified_blocks"`
	BlocksWithoutSession  int     `json:"blocks_without_session"`
	SpawnFindings         int     `json:"spawn_findings"`
	EffortNotRecordedCost float64 `json:"effort_not_recorded_cost"`
	UndeclaredAddedBlocks int     `json:"undeclared_added_blocks"`
}

// ReportFinding is a report-level finding about one block.
type ReportFinding struct {
	Finding string `json:"finding"`
	Block   string `json:"block"`
}

// BlockEntry is the audit of one declared block.
type BlockEntry struct {
	ID      string         `json:"id"`
	Title   string         `json:"title,omitempty"`
	Rule    string         `json:"rule"`
	Pattern model.Pattern  `json:"pattern"`
	Unit    string         `json:"unit,omitempty"`
	Expect  []ExpectedPair `json:"expected"`
	// Sessions are the session (or agent call) ids of the block's spawns.
	Sessions []string     `json:"sessions"`
	Used     []UsageEntry `json:"used"`
	Tally
	Status            BlockStatus    `json:"status"`
	Mismatches        []PairMismatch `json:"mismatches"`
	EffortNotRecorded []UsageEntry   `json:"effort_not_recorded"`
	// ExpectedNotUsed lists the allowed pairs no call used, as family/effort labels.
	ExpectedNotUsed []string            `json:"expected_not_used"`
	HasOverride     bool                `json:"has_u0"`
	LegacyFormat    bool                `json:"legacy_format"`
	Spawns          []SpawnDetail       `json:"spawns"`
	SpawnFindings   []SpawnFindingEntry `json:"spawn_findings"`
	UsageMissing    []string            `json:"usage_missing"`
	UsageCloud      []string            `json:"usage_cloud"`
}

// PairMismatch is a used pair the selector does not allow for the block.
type PairMismatch struct {
	UsageEntry
	// RecordedOverride is set when a recorded U0 acceptance covers the pair.
	RecordedOverride bool `json:"recorded_u0"`
}

// SpawnDetail is how one of a block's spawns was made.
type SpawnDetail struct {
	SessionID    string    `json:"session_id,omitempty"`
	Kind         SpawnKind `json:"kind"`
	Discovery    Discovery `json:"discovery"`
	ModelPassed  string    `json:"model_passed,omitempty"`
	EffortPassed string    `json:"effort_passed,omitempty"`
	Archived     bool      `json:"archived"`
}

// SpawnFindingEntry is a problem with one spawn call.
type SpawnFindingEntry struct {
	Finding    SpawnFinding `json:"finding"`
	SessionID  string       `json:"session_id,omitempty"`
	ToolCallID string       `json:"tool_call_id,omitempty"`
	// Justified is set when a recorded U0 acceptance exists for the block.
	Justified bool `json:"justified"`
}

// UnmatchedRow is a spawn whose block the plan does not declare (and that is not a PR-comment round).
type UnmatchedRow struct {
	Spawn SpawnRecord  `json:"spawn"`
	Used  []UsageEntry `json:"used"`
	Tally
	UsageSource   UsageOrigin         `json:"usage_source"`
	SpawnFindings []SpawnFindingEntry `json:"spawn_findings"`
}

// SpawnRef names a spawn (or the coordinator) whose usage could not be found locally.
type SpawnRef struct {
	BlockID   string `json:"block_id"`
	SessionID string `json:"session_id"`
	Kind      string `json:"kind"`
}

// UsageSummary says where the usage came from and what is missing.
type UsageSummary struct {
	CoordinatorSource UsageOrigin `json:"coordinator_source"`
	Missing           []SpawnRef  `json:"missing"`
	Cloud             []SpawnRef  `json:"cloud"`
}

// ExcludedRow is a spawn the pull-request scope left out of the report.
type ExcludedRow struct {
	BlockID   string       `json:"block_id"`
	SessionID string       `json:"session_id,omitempty"`
	Kind      SpawnKind    `json:"kind"`
	Used      []UsageEntry `json:"used"`
	Tally
	UsageSource UsageOrigin `json:"usage_source"`
}

// ExcludedSummary sums the spawns the pull-request scope left out.
type ExcludedSummary struct {
	Spawns []ExcludedRow `json:"spawns"`
	Tally
	UsageMissing int `json:"usage_missing"`
	UsageCloud   int `json:"usage_cloud"`
}

// Totals sums every costed call once, by pair and by role.
type Totals struct {
	// ByModelEffort is sorted by descending cost.
	ByModelEffort []ModelTotal `json:"by_model_effort"`
	ByRole        []RoleTotal  `json:"by_role"`
	Tally
}

// ModelTotal is the usage of one pair.
type ModelTotal struct {
	Pair
	Tally
}

// RoleTotal is the usage counted under one role.
type RoleTotal struct {
	Role string `json:"role"`
	Tally
}

var errNoInput = errors.New("audit: a report needs a reader and rules")

// BuildReport audits the coordinator's spawns against the selector's expectation for every block, and prices them.
// Invalid blocks (a selection error) are *model.ValidationError; reader failures are returned as they are.
func BuildReport(in Input) (*Report, error) {
	if in.Reader == nil || in.Rules == nil {
		return nil, errNoInput
	}
	blocks := withIntegrationBranch(in.Blocks, in.IntegrationBranch)
	exps, err := expectAll(blocks, in.Rules, sourceTarget(in.Coordinator.Source, in.Rules))
	if err != nil {
		return nil, err
	}
	raw, skipped, err := in.Reader.Spawns(in.Coordinator)
	if err != nil {
		return nil, err
	}
	b := newBuilder(in)
	plan := b.planSpawns(raw, exps)
	rep, err := b.build(plan)
	if err != nil {
		return nil, err
	}
	rep.SkippedOtherCoordinator = nonNil(skipped)
	return rep, nil
}

// expectAll runs the selector on every block, in order, mapping each selection onto target ("" for none).
func expectAll(blocks []model.Descriptor, r *rules.Rules, target string) ([]expectation, error) {
	out := make([]expectation, 0, len(blocks))
	for i, d := range blocks {
		exp, err := expect(d, r, target, model.IndexPath(model.RootPath, i))
		if err != nil {
			return nil, err
		}
		out = append(out, exp)
	}
	return out, nil
}

// r4bRule is the rule whose blocks the report lists for a second look at their certainty inputs.
const r4bRule = "R4b"

// assemble counts the outcomes and sets the exit code.
func assemble(rep *Report) {
	s := ReportSummary{
		Blocks: len(rep.Blocks), UnmatchedSpawns: len(rep.UnmatchedSpawns),
		UndeclaredAddedBlocks: len(rep.CommentRounds.UndeclaredBlocks),
	}
	for _, e := range rep.Blocks {
		s.countBlock(e)
		if strings.Contains(e.Rule, r4bRule) {
			rep.R4bBlocks = append(rep.R4bBlocks, e.ID)
		}
	}
	for _, u := range rep.UnmatchedSpawns {
		s.SpawnFindings += unjustified(u.SpawnFindings)
	}
	for _, id := range rep.CommentRounds.UndeclaredBlocks {
		rep.Findings = append(rep.Findings, ReportFinding{Finding: FindingUndeclaredBlock, Block: id})
	}
	rep.Summary = s
	rep.R4bBlocks = nonNil(rep.R4bBlocks)
	rep.Findings = nonNil(rep.Findings)
	rep.ExitCode = reportExitClean
	if s.UnmatchedSpawns > 0 || s.MismatchedBlocks > 0 || s.SpawnFindings > 0 || s.UndeclaredAddedBlocks > 0 {
		rep.ExitCode = reportExitFindings
	}
}

func (s *ReportSummary) countBlock(e BlockEntry) {
	switch e.Status {
	case StatusMismatch:
		s.MismatchedBlocks++
	case StatusJustified:
		s.JustifiedBlocks++
	case StatusNoSession:
		s.BlocksWithoutSession++
	case StatusOK, StatusEffortNotRecorded, StatusCloud:
	}
	s.SpawnFindings += unjustified(e.SpawnFindings)
	for _, u := range e.EffortNotRecorded {
		s.EffortNotRecordedCost += u.Cost
	}
}

func unjustified(findings []SpawnFindingEntry) int {
	n := 0
	for _, f := range findings {
		if !f.Justified {
			n++
		}
	}
	return n
}

// nonNil turns a nil slice into an empty one, so JSON shows [] rather than null.
func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// sortedKeys lists a set's members in order.
func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
