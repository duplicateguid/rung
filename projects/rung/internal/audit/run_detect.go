package audit

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"

	"github.com/duplicateguid/rung/projects/rung/internal/github"
)

var prURL = regexp.MustCompile(`https://[^/\s"']+/([\w.-]+)/([\w.-]+)/pull/(\d+)`)

const (
	eventToolStart    = "tool.execution_start"
	eventToolComplete = "tool.execution_complete"
	toolCreatePR      = "create_pull_request"
	msgReadEvents     = "read the coordinator's events: %w"
)

type toolEvent struct {
	Type string `json:"type"`
	Data struct {
		ToolCallID string          `json:"toolCallId"`
		ToolName   string          `json:"toolName"`
		Arguments  json.RawMessage `json:"arguments"`
		Result     json.RawMessage `json:"result"`
	} `json:"data"`
}

func (e toolEvent) createsPR() bool {
	if e.Data.ToolName == toolCreatePR {
		return true
	}
	var args struct {
		Command string `json:"command"`
	}
	return json.Unmarshal(e.Data.Arguments, &args) == nil && invokesPRCreate(args.Command)
}

// createdPRs lists the pull requests a Copilot coordinator created itself: the URLs in the results of its
// create_pull_request and `gh pr create` calls. Lines that do not parse (a live log may end mid-write) are skipped,
// and a missing log lists nothing.
func createdPRs(path string) ([]github.PRRef, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf(msgReadEvents, err)
	}
	defer func() { _ = f.Close() }()
	creating := map[string]bool{}
	var found []github.PRRef
	for r := bufio.NewReader(f); ; {
		line, readErr := r.ReadBytes('\n')
		found = append(found, refsCreatedBy(line, creating)...)
		if errors.Is(readErr, io.EOF) {
			return found, nil
		}
		if readErr != nil {
			return nil, fmt.Errorf(msgReadEvents, readErr)
		}
	}
}

// refsCreatedBy records a PR-creating call in creating, or returns the pull requests named by such a call's result.
func refsCreatedBy(line []byte, creating map[string]bool) []github.PRRef {
	var e toolEvent
	if json.Unmarshal(line, &e) != nil {
		return nil
	}
	if e.Type == eventToolStart && e.createsPR() {
		creating[e.Data.ToolCallID] = true
	}
	if e.Type != eventToolComplete || !creating[e.Data.ToolCallID] {
		return nil
	}
	var refs []github.PRRef
	for _, m := range prURL.FindAllStringSubmatch(string(e.Data.Result), -1) {
		number, err := strconv.Atoi(m[3])
		if err == nil {
			refs = append(refs, github.PRRef{Owner: m[1], Repo: m[2], Number: number})
		}
	}
	return refs
}

// errNoUniquePR reports that detection found none or several candidate pull requests.
var errNoUniquePR = errors.New("could not uniquely identify the integration -> default-branch PR this coordinator " +
	"created; pass --pr owner/repo#number")

// resolvePR parses the given pull request, or finds the one open default-branch pull request a Copilot
// coordinator created.
func (r Runner) resolvePR(ctx context.Context, given string, coord Coordinator) (github.PRRef, error) {
	if given != "" {
		return github.ParsePRRef(given)
	}
	if coord.Source != SourceCopilot {
		return github.PRRef{}, errNoUniquePR
	}
	dir, err := r.copilotStateDir()
	if err != nil {
		return github.PRRef{}, err
	}
	created, err := createdPRs(filepath.Join(dir, coord.ID, "events.jsonl"))
	if err != nil {
		return github.PRRef{}, err
	}
	var seen, matches []github.PRRef
	var lookupErrs []error
	for _, ref := range created {
		if slices.Contains(seen, ref) {
			continue
		}
		seen = append(seen, ref)
		open, err := r.GitHub.IsOpenDefaultBranchPR(ctx, ref)
		if err != nil {
			lookupErrs = append(lookupErrs, err)
		} else if open {
			matches = append(matches, ref)
		}
	}
	if len(matches) != 1 && len(lookupErrs) == 0 {
		return github.PRRef{}, errNoUniquePR
	}
	if len(matches) != 1 {
		return github.PRRef{}, errors.Join(append([]error{errNoUniquePR}, lookupErrs...)...)
	}
	return matches[0], nil
}
