package audit

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/duplicateguid/rung/projects/rung/internal/env"
	"github.com/duplicateguid/rung/projects/rung/internal/github"
)

// EnvCopilotSession is the variable GitHub Copilot sets to the running session's id.
const EnvCopilotSession = env.CopilotSession

// ErrSessionNotFound is what a Reader wraps when it does not know a session id. fs.ErrNotExist counts as well; any
// other error from a Reader is a failure to read, which autodetection reports instead of ignoring.
var ErrSessionNotFound = errors.New("session not found")

var errNoReader = errors.New("no reader")

// commentMarkerFormat identifies the one audit comment of a coordinator.
const commentMarkerFormat = "<!-- model-selection-audit:%s -->"

// ReportRequest is what the audit core needs to build its report. Rules, overrides and other settings are bound
// into the ReportFunc by its caller.
type ReportRequest struct {
	Reader      Reader
	Coordinator Coordinator
	// BlocksPath is the blocks.json file, known to exist.
	BlocksPath string
	// Scope narrows the report to one pull request; it is nil only on a dry run without one.
	Scope *github.PRScope
}

// RenderedReport is the core's report as Run needs it.
type RenderedReport struct {
	// Markdown is the full report: a summary followed by "## " sections.
	Markdown string
	// Findings is set when the audit found something to fix (exit 1).
	Findings bool
}

// ReportFunc builds the adherence report of one coordinator.
type ReportFunc func(ctx context.Context, req ReportRequest) (RenderedReport, error)

// GitHub is the part of *github.Client that Run uses.
type GitHub interface {
	NotReadyReasons(ctx context.Context, ref github.PRRef) ([]string, error)
	IsOpenDefaultBranchPR(ctx context.Context, ref github.PRRef) (bool, error)
	LoadPRScope(ctx context.Context, ref github.PRRef) (*github.PRScope, error)
	UpsertComment(ctx context.Context, ref github.PRRef, marker, body string) (github.CommentAction, error)
}

var _ GitHub = (*github.Client)(nil)

// RunOptions are the user's choices for one audit run. Empty fields are detected.
type RunOptions struct {
	Source  Source
	Session string
	Blocks  string
	// PR is owner/repo#number of the integration -> default-branch pull request.
	PR string
	// Force skips the readiness gate and labels the report provisional.
	Force bool
	// DryRun prints the comment instead of posting it.
	DryRun bool
}

// RunOutcome is how a run ended when it did not fail.
type RunOutcome string

// RunOutcome values.
const (
	RunClean    RunOutcome = "clean"
	RunFindings RunOutcome = "findings"
	RunNotReady RunOutcome = "not_ready"
)

// Exit codes of the audit command. A run that returns an error exits with RunErrorExitCode.
const (
	runCleanExitCode    = 0
	runFindingsExitCode = 1
	RunErrorExitCode    = 2
	runNotReadyExitCode = 10
)

// ExitCode is the process exit code for the outcome.
func (o RunOutcome) ExitCode() int {
	switch o {
	case RunClean:
		return runCleanExitCode
	case RunFindings:
		return runFindingsExitCode
	case RunNotReady:
		return runNotReadyExitCode
	}
	return RunErrorExitCode
}

// Runner runs the close-out audit: gate, report, then one marker-upserted pull request comment.
type Runner struct {
	// Readers holds the session reader of every source the run may use.
	Readers map[Source]Reader
	GitHub  GitHub
	Report  ReportFunc
	// Out receives the gate reasons, the dry-run comment and the posting result.
	Out io.Writer
	// Getenv is os.Getenv when nil.
	Getenv func(string) string
	// CopilotStateDir is Copilot's session-state directory; ~/.copilot/session-state when empty.
	CopilotStateDir string
}

// Run audits one coordinator session.
func (r Runner) Run(ctx context.Context, opts RunOptions) (RunOutcome, error) {
	reader, coord, err := r.resolveCoordinator(opts)
	if err != nil {
		return "", err
	}
	blocks, err := r.blocksPath(opts.Blocks, coord)
	if err != nil {
		return "", err
	}
	ref, scoped, err := r.targetPR(ctx, opts, coord)
	if err != nil {
		return "", err
	}
	// A dry run posts nothing, so it has nothing to hold back.
	if !opts.Force && !opts.DryRun {
		reasons, err := r.GitHub.NotReadyReasons(ctx, ref)
		if err != nil {
			return "", err
		}
		if len(reasons) > 0 {
			return RunNotReady, r.printNotReady(reasons)
		}
	}
	scope, err := r.loadScope(ctx, ref, scoped)
	if err != nil {
		return "", err
	}
	report, err := r.Report(ctx, ReportRequest{Reader: reader, Coordinator: coord, BlocksPath: blocks, Scope: scope})
	if err != nil {
		return "", err
	}
	if err := r.publish(ctx, ref, coord.ID, report.Markdown, opts); err != nil {
		return "", err
	}
	if report.Findings {
		return RunFindings, nil
	}
	return RunClean, nil
}

// targetPR resolves the pull request. A dry run that names none, and detects none or several, goes on unscoped.
func (r Runner) targetPR(ctx context.Context, opts RunOptions, coord Coordinator) (github.PRRef, bool, error) {
	ref, err := r.resolvePR(ctx, opts.PR, coord)
	// Only the bare error: one joined with failed lookups means a pull request may exist.
	if opts.DryRun && err == errNoUniquePR {
		return github.PRRef{}, false, nil
	}
	return ref, err == nil, err
}

// loadScope is the pull request's scope, or nil for an unscoped run.
func (r Runner) loadScope(ctx context.Context, ref github.PRRef, scoped bool) (*github.PRScope, error) {
	if !scoped {
		return nil, nil
	}
	return r.GitHub.LoadPRScope(ctx, ref)
}

func (r Runner) getenv(name string) string {
	if r.Getenv != nil {
		return r.Getenv(name)
	}
	return os.Getenv(name)
}

// resolveCoordinator picks the session id and source, then reads the coordinator.
func (r Runner) resolveCoordinator(opts RunOptions) (Reader, Coordinator, error) {
	if opts.Source != "" && !opts.Source.Valid() {
		return nil, Coordinator{}, fmt.Errorf("unknown source %q", opts.Source)
	}
	id, source := opts.Session, opts.Source
	env := r.getenv(EnvCopilotSession)
	if id == "" && source != SourceClaude {
		id = env
	}
	if id == "" {
		return nil, Coordinator{}, fmt.Errorf(
			"coordinator session id not found: pass --session, or set %s for Copilot", EnvCopilotSession)
	}
	if source == "" && id == env {
		source = SourceCopilot
	}
	if source != "" {
		return r.readCoordinator(source, id)
	}
	return r.probeCoordinator(id)
}

func (r Runner) readCoordinator(source Source, id string) (Reader, Coordinator, error) {
	reader := r.Readers[source]
	if reader == nil {
		return nil, Coordinator{}, fmt.Errorf("%w for source %q", errNoReader, source)
	}
	coord, err := reader.Coordinator(id)
	if err != nil {
		return nil, Coordinator{}, fmt.Errorf("%s session %s: %w", source, id, err)
	}
	return reader, coord, nil
}

// probeCoordinator asks every source for the id; exactly one must know it.
func (r Runner) probeCoordinator(id string) (Reader, Coordinator, error) {
	var (
		found  []Source
		reader Reader
		coord  Coordinator
		errs   []error
		broken []error
	)
	for _, source := range sources {
		rd, c, err := r.readCoordinator(source, id)
		if err != nil {
			errs = append(errs, err)
			if !unknownSession(err) {
				broken = append(broken, err)
			}
			continue
		}
		found, reader, coord = append(found, source), rd, c
	}
	if len(found) == 1 && len(broken) > 0 {
		return nil, Coordinator{}, fmt.Errorf("cannot tell which source has session %s, pass --source: %w", id,
			errors.Join(broken...))
	}
	switch len(found) {
	case 1:
		return reader, coord, nil
	case 0:
		return nil, Coordinator{}, fmt.Errorf("coordinator session %s not found: %w", id, errors.Join(errs...))
	}
	return nil, Coordinator{}, fmt.Errorf("session %s exists in several sources %v: pass --source", id, found)
}

// unknownSession reports whether a Reader's error only says it has no such session.
func unknownSession(err error) bool {
	return errors.Is(err, ErrSessionNotFound) || errors.Is(err, fs.ErrNotExist) || errors.Is(err, errNoReader)
}

func (r Runner) copilotStateDir() (string, error) {
	if r.CopilotStateDir != "" {
		return r.CopilotStateDir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locate the Copilot session state: %w", err)
	}
	return filepath.Join(home, ".copilot", "session-state"), nil
}

// blocksPath is the given file, or Copilot's per-session files/blocks.json. Claude Code has no standard location.
func (r Runner) blocksPath(given string, coord Coordinator) (string, error) {
	path := given
	if path == "" {
		if coord.Source != SourceCopilot {
			return "", errors.New("blocks.json location unknown for this source: pass --blocks")
		}
		dir, err := r.copilotStateDir()
		if err != nil {
			return "", err
		}
		path = filepath.Join(dir, coord.ID, "files", "blocks.json")
	}
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && info.IsDir()) {
		return "", fmt.Errorf("blocks.json not found at %s; pass --blocks", path)
	}
	if err != nil {
		return "", fmt.Errorf("blocks.json: %w", err)
	}
	return path, nil
}

func (r Runner) printNotReady(reasons []string) error {
	var b strings.Builder
	b.WriteString("NOT_READY\n")
	for _, reason := range reasons {
		fmt.Fprintf(&b, "- %s\n", reason)
	}
	_, err := io.WriteString(r.Out, b.String())
	return err
}

// publish composes the comment and posts it, or prints it on a dry run.
func (r Runner) publish(ctx context.Context, ref github.PRRef, coordID, report string, opts RunOptions) error {
	marker := fmt.Sprintf(commentMarkerFormat, coordID)
	// The marker and its newline count towards GitHub's limit.
	body := composeComment(report, opts.Force, maxCommentChars-utf8.RuneCountInString(marker)-1)
	if opts.DryRun {
		_, err := fmt.Fprintln(r.Out, github.WithMarker(marker, body))
		return err
	}
	action, err := r.GitHub.UpsertComment(ctx, ref, marker, body)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(r.Out, "%s audit comment on %s\n", action, ref)
	return err
}

const (
	sectionHeading = "## "
	roundsHeading  = sectionHeading + "PR comment rounds"
	provisional    = "> **Provisional**: gate skipped with `--force`; the PR may still change."
	truncated      = "> **Truncated**: the report is longer than a GitHub comment allows; parts of it are left out."
	// maxCommentChars is the longest comment GitHub accepts.
	maxCommentChars = 65536
)

// findingHeadings are the report sections repeated above the fold, by heading prefix.
var findingHeadings = []string{
	sectionHeading + "Unmatched spawns",
	sectionHeading + "Pair mismatches",
	sectionHeading + "Spawn calls without",
	sectionHeading + "Blocks with no session",
}

var sectionStart = regexp.MustCompile(`(?m)^## `)

// splitSections cuts a report into its summary and its "## " sections.
func splitSections(report string) (summary string, sections []string) {
	starts := sectionStart.FindAllStringIndex(report, -1)
	if len(starts) == 0 {
		return strings.TrimSpace(report), nil
	}
	for i, at := range starts {
		end := len(report)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		sections = append(sections, report[at[0]:end])
	}
	return strings.TrimSpace(report[:starts[0][0]]), sections
}

// composeComment puts the summary, the comment rounds and the findings first, and the full report in a fold. A
// comment longer than limit characters loses the full report, then the rounds, and is cut only if the summary and
// findings alone do not fit.
func composeComment(report string, forced bool, limit int) string {
	summary, sections := splitSections(report)
	var rounds, findings []string
	for _, s := range sections {
		if strings.HasPrefix(s, roundsHeading) {
			rounds = append(rounds, s)
		}
		if slices.ContainsFunc(findingHeadings, func(h string) bool { return strings.HasPrefix(s, h) }) {
			findings = append(findings, s)
		}
	}
	var top []string
	if forced {
		top = append(top, provisional)
	}
	top = append(top, summary)
	fold := "<details><summary>Full report</summary>\n\n" + strings.TrimSpace(report) + "\n\n</details>"
	var body string
	for _, parts := range [][]string{
		slices.Concat(top, rounds, findings, []string{fold}),
		slices.Concat(top, rounds, findings, []string{truncated}),
		slices.Concat(top, findings, []string{truncated}),
	} {
		body = joinParts(parts)
		if utf8.RuneCountInString(body) <= limit {
			return body
		}
	}
	return cut(body, limit)
}

// joinParts separates the non-empty parts by blank lines.
func joinParts(parts []string) string {
	var kept []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, "\n\n") + "\n"
}

// cut shortens body to limit characters, ending with the truncation note.
func cut(body string, limit int) string {
	tail := "\n\n" + truncated + "\n"
	keep := max(limit-utf8.RuneCountInString(tail), 0)
	return string([]rune(body)[:keep]) + tail
}
