package audit

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/duplicateguid/rung/projects/rung/internal/github"
)

const (
	runSession  = "coord-1"
	runPRText   = "o/r#5"
	runMarker   = "<!-- model-selection-audit:coord-1 -->"
	runMarkdown = "# Report\n\nSummary line\n\n## Unmatched spawns (x)\n\nnone\n\n## Per block\n\ntable\n\n" +
		"## PR comment rounds\n\nrounds\n"
)

var errRun = errors.New("boom")

type runReader struct {
	Reader
	source Source
	known  bool
	err    error
}

func (r runReader) Coordinator(id string) (Coordinator, error) {
	if r.err != nil {
		return Coordinator{}, r.err
	}
	if !r.known {
		return Coordinator{}, ErrSessionNotFound
	}
	return Coordinator{ID: id, Source: r.source}, nil
}

type runGitHub struct {
	reasons   []string
	open      map[int]bool
	fail      string
	gated     bool
	posted    string
	marker    string
	scopedRef github.PRRef
}

func (g *runGitHub) err(step string) error {
	if g.fail == step {
		return errRun
	}
	return nil
}

func (g *runGitHub) NotReadyReasons(context.Context, github.PRRef) ([]string, error) {
	g.gated = true
	return g.reasons, g.err("gate")
}

func (g *runGitHub) IsOpenDefaultBranchPR(_ context.Context, ref github.PRRef) (bool, error) {
	return g.open[ref.Number], g.err("lookup")
}

func (g *runGitHub) LoadPRScope(_ context.Context, ref github.PRRef) (*github.PRScope, error) {
	g.scopedRef = ref
	return &github.PRScope{Ref: ref}, g.err("scope")
}

func (g *runGitHub) UpsertComment(_ context.Context, _ github.PRRef, marker, body string) (github.CommentAction, error) {
	g.marker, g.posted = marker, body
	return github.CommentCreated, g.err("post")
}

func runWrite(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

type runFixture struct {
	runner Runner
	gh     *runGitHub
	out    *bytes.Buffer
	state  string
	blocks string
	env    string
	report RenderedReport
	repErr error
	req    ReportRequest
}

func newRunFixture(t *testing.T) *runFixture {
	t.Helper()
	f := &runFixture{
		gh: &runGitHub{}, out: &bytes.Buffer{}, state: t.TempDir(), env: runSession,
		report: RenderedReport{Markdown: runMarkdown},
	}
	f.blocks = runWrite(t, filepath.Join(t.TempDir(), "blocks.json"), "[]")
	f.runner = Runner{
		Readers: map[Source]Reader{
			SourceCopilot: runReader{source: SourceCopilot, known: true},
			SourceClaude:  runReader{source: SourceClaude},
		},
		GitHub: f.gh, Out: f.out, CopilotStateDir: f.state,
		Getenv: func(string) string { return f.env },
		Report: func(_ context.Context, req ReportRequest) (RenderedReport, error) {
			f.req = req
			return f.report, f.repErr
		},
	}
	return f
}

func (f *runFixture) options() RunOptions { return RunOptions{Blocks: f.blocks, PR: runPRText} }

func TestRunPostsComment(t *testing.T) {
	tests := []struct {
		name     string
		findings bool
		force    bool
		want     RunOutcome
		code     int
	}{
		{"clean", false, false, RunClean, 0},
		{"findings", true, false, RunFindings, 1},
		{"forced", false, true, RunClean, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newRunFixture(t)
			f.report.Findings = tt.findings
			opts := f.options()
			opts.Force = tt.force
			got, err := f.runner.Run(context.Background(), opts)
			if err != nil || got != tt.want || got.ExitCode() != tt.code {
				t.Fatalf("got %q, %v", got, err)
			}
			if f.gh.gated == tt.force || strings.Contains(f.gh.posted, "Provisional") != tt.force {
				t.Errorf("gated %v, body %q", f.gh.gated, f.gh.posted)
			}
			if f.gh.marker != runMarker || f.out.String() != "created audit comment on o/r#5\n" {
				t.Errorf("marker %q, output %q", f.gh.marker, f.out)
			}
			if f.req.BlocksPath != f.blocks || f.req.Coordinator.ID != runSession || f.req.Scope.Ref != f.gh.scopedRef {
				t.Errorf("request %+v", f.req)
			}
		})
	}
}

func TestRunNotReady(t *testing.T) {
	f := newRunFixture(t)
	f.gh.reasons = []string{"PR is a draft"}
	got, err := f.runner.Run(context.Background(), f.options())
	if err != nil || got != RunNotReady || got.ExitCode() != 10 {
		t.Fatalf("got %q, %v", got, err)
	}
	if f.out.String() != "NOT_READY\n- PR is a draft\n" || f.gh.posted != "" {
		t.Errorf("output %q, posted %q", f.out, f.gh.posted)
	}
}

func TestRunDryRun(t *testing.T) {
	tests := []struct {
		name   string
		source Source
		pr     string
		scoped bool
	}{
		{"given pull request", SourceCopilot, runPRText, true},
		{"copilot without a pull request", SourceCopilot, "", false},
		{"claude without a pull request", SourceClaude, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newRunFixture(t)
			f.runner.Readers[tt.source] = runReader{source: tt.source, known: true}
			f.gh.reasons = []string{"PR is a draft"}
			opts := f.options()
			opts.DryRun, opts.Source, opts.Session, opts.PR = true, tt.source, runSession, tt.pr
			if _, err := f.runner.Run(context.Background(), opts); err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(f.out.String(), runMarker+"\n# Report") || f.gh.posted != "" {
				t.Errorf("output %q, posted %q", f.out, f.gh.posted)
			}
			if f.gh.gated || (f.req.Scope != nil) != tt.scoped {
				t.Errorf("gated %v, scope %+v", f.gh.gated, f.req.Scope)
			}
		})
	}
}

// A failed lookup must not pass for "no pull request", which would widen the preview without saying so.
func TestRunDryRunReportsFailedLookup(t *testing.T) {
	f := newRunFixture(t)
	runWrite(t, filepath.Join(f.state, runSession, "events.jsonl"), runEvents("c1", toolCreatePR, "{}", 5))
	f.gh.fail = "lookup"
	opts := f.options()
	opts.DryRun, opts.PR = true, ""
	if _, err := f.runner.Run(context.Background(), opts); !errors.Is(err, errRun) {
		t.Fatalf("got %v, want %v", err, errRun)
	}
}

func TestRunErrors(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*runFixture, *RunOptions)
		want  string
	}{
		{"unknown source", func(_ *runFixture, o *RunOptions) { o.Source = "x" }, "unknown source"},
		{"no session", func(f *runFixture, _ *RunOptions) { f.env = "" }, "pass --session"},
		{"claude needs session", func(_ *runFixture, o *RunOptions) { o.Source = SourceClaude }, "pass --session"},
		{"no reader", func(f *runFixture, _ *RunOptions) { delete(f.runner.Readers, SourceCopilot) }, "no reader"},
		{"unreadable session", func(_ *runFixture, o *RunOptions) {
			o.Source, o.Session = SourceClaude, "x"
		}, "claude session x"},
		{"nowhere", func(f *runFixture, o *RunOptions) {
			o.Session = "other"
			f.runner.Readers[SourceCopilot] = runReader{}
		}, "not found"},
		{"other source unreadable", func(f *runFixture, o *RunOptions) {
			o.Session = "other"
			f.runner.Readers[SourceClaude] = runReader{err: errRun}
		}, "pass --source: claude session other: boom"},
		{"both sources", func(f *runFixture, o *RunOptions) {
			o.Session = "other"
			f.runner.Readers[SourceClaude] = runReader{source: SourceClaude, known: true}
		}, "pass --source"},
		{"missing blocks", func(_ *runFixture, o *RunOptions) { o.Blocks = "" }, "blocks.json not found"},
		{"blocks is a directory", func(f *runFixture, o *RunOptions) { o.Blocks = f.state }, "blocks.json not found"},
		{"blocks unreadable", func(f *runFixture, o *RunOptions) { o.Blocks = f.blocks + "/x" }, "blocks.json:"},
		{"claude blocks", func(f *runFixture, o *RunOptions) {
			f.runner.Readers[SourceClaude] = runReader{source: SourceClaude, known: true}
			o.Source, o.Session, o.Blocks = SourceClaude, "x", ""
		}, "pass --blocks"},
		{"bad pr", func(_ *runFixture, o *RunOptions) { o.PR = "bad" }, "owner/repo#number"},
		{"claude pr", func(f *runFixture, o *RunOptions) {
			f.runner.Readers[SourceClaude] = runReader{source: SourceClaude, known: true}
			o.Source, o.Session, o.PR = SourceClaude, "x", ""
		}, "pass --pr"},
		{"gate", func(f *runFixture, _ *RunOptions) { f.gh.fail = "gate" }, "boom"},
		{"scope", func(f *runFixture, _ *RunOptions) { f.gh.fail = "scope" }, "boom"},
		{"report", func(f *runFixture, _ *RunOptions) { f.repErr = errRun }, "boom"},
		{"post", func(f *runFixture, _ *RunOptions) { f.gh.fail = "post" }, "boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newRunFixture(t)
			opts := f.options()
			tt.setup(f, &opts)
			got, err := f.runner.Run(context.Background(), opts)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %q, %v; want %q", got, err, tt.want)
			}
			if got.ExitCode() != RunErrorExitCode {
				t.Errorf("exit code %d", got.ExitCode())
			}
		})
	}
}

func TestRunProbesSources(t *testing.T) {
	f := newRunFixture(t)
	f.env = ""
	opts := f.options()
	opts.Session = runSession
	if _, err := f.runner.Run(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	if f.req.Coordinator.Source != SourceCopilot {
		t.Errorf("source %q", f.req.Coordinator.Source)
	}
}

func runEvents(call, tool, args string, number int) string {
	return `{"type":"tool.execution_start","data":{"toolCallId":"` + call + `","toolName":"` + tool +
		`","arguments":` + args + `}}` + "\n" +
		`{"type":"tool.execution_complete","data":{"toolCallId":"` + call + `","result":{"content":` +
		`"https://github.com/o/r/pull/` + strconv.Itoa(number) + `"}}}` + "\n"
}

func TestRunDetectsDefaults(t *testing.T) {
	created := runEvents("a", "bash", `{"command":"gh pr create"}`, 3)
	second := runEvents("b", toolCreatePR, `{}`, 4)
	unrelated := runEvents("c", "bash", `{"command":"echo"}`, 9)
	tests := []struct {
		name   string
		events string
		open   map[int]bool
		fail   string
		want   int
	}{
		{"only created pull requests", created + created + unrelated + "{partial", map[int]bool{3: true, 9: true}, "", 3},
		{"default branch decides", created + second, map[int]bool{4: true}, "", 4},
		{"ambiguous", created + second, map[int]bool{3: true, 4: true}, "", 0},
		{"lookup fails", created, map[int]bool{3: true}, "lookup", 0},
		{"no events", "", nil, "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newRunFixture(t)
			dir := filepath.Join(f.state, runSession)
			blocks := runWrite(t, filepath.Join(dir, "files", "blocks.json"), "[]")
			if tt.events != "" {
				runWrite(t, filepath.Join(dir, "events.jsonl"), tt.events)
			}
			f.gh.open, f.gh.fail = tt.open, tt.fail
			_, err := f.runner.Run(context.Background(), RunOptions{})
			if tt.want == 0 {
				if !errors.Is(err, errNoUniquePR) {
					t.Fatalf("err = %v", err)
				}
				return
			}
			if err != nil || f.gh.scopedRef.Number != tt.want || f.req.BlocksPath != blocks {
				t.Fatalf("pr %v, blocks %q, %v", f.gh.scopedRef, f.req.BlocksPath, err)
			}
		})
	}
}

func TestRunEventsUnreadable(t *testing.T) {
	if _, err := createdPRs(t.TempDir()); err == nil {
		t.Error("want an error reading a directory")
	}
	file := runWrite(t, filepath.Join(t.TempDir(), "f"), "")
	if _, err := createdPRs(filepath.Join(file, "events.jsonl")); err == nil {
		t.Error("want an error opening below a file")
	}
}

func TestRunDefaultStateDirAndEnv(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv(EnvCopilotSession, runSession)
	r := Runner{}
	dir, err := r.copilotStateDir()
	if err != nil || dir != filepath.Join(home, ".copilot", "session-state") {
		t.Errorf("dir %q, %v", dir, err)
	}
	if r.getenv(EnvCopilotSession) != runSession {
		t.Error("getenv must default to os.Getenv")
	}
}

func TestRunComposeComment(t *testing.T) {
	tests := []struct {
		name, report string
		forced       bool
		want         string
	}{
		{"no sections", "# R\n", false,
			"# R\n\n<details><summary>Full report</summary>\n\n# R\n\n</details>\n"},
		{"order", runMarkdown, true, provisional + "\n\n# Report\n\nSummary line\n\n## PR comment rounds\n\nrounds" +
			"\n\n## Unmatched spawns (x)\n\nnone\n\n<details><summary>Full report</summary>\n\n" +
			strings.TrimSpace(runMarkdown) + "\n\n</details>\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := composeComment(tt.report, tt.forced, maxCommentChars); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRunTruncatesComment(t *testing.T) {
	long := strings.Repeat("é", 200)
	report := "Summary\n\n## PR comment rounds\n\n" + long + "\n\n## Pair mismatches\n\nbad pair\n\n## Per block\n\n" + long
	tests := []struct {
		name          string
		limit         int
		keeps, leaves []string
	}{
		{"fits", maxCommentChars, []string{"<details>", "bad pair"}, []string{truncated}},
		{"drops the full report", 400, []string{"Summary", "## PR comment rounds", "bad pair", truncated},
			[]string{"<details>"}},
		{"then the rounds", 200, []string{"Summary", "bad pair", truncated}, []string{"## PR comment rounds"}},
		{"then cuts", 110, []string{"Summary", truncated}, []string{"bad pair"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := composeComment(report, false, tt.limit)
			if n := utf8.RuneCountInString(got); n > tt.limit {
				t.Errorf("%d characters, limit %d", n, tt.limit)
			}
			for _, s := range tt.keeps {
				if !strings.Contains(got, s) {
					t.Errorf("missing %q in %q", s, got)
				}
			}
			for _, s := range tt.leaves {
				if strings.Contains(got, s) {
					t.Errorf("unexpected %q in %q", s, got)
				}
			}
		})
	}
}

func TestRunPostsWithinTheLimit(t *testing.T) {
	f := newRunFixture(t)
	f.report.Markdown = "Summary\n\n## Per block\n\n" + strings.Repeat("x", maxCommentChars)
	if _, err := f.runner.Run(context.Background(), f.options()); err != nil {
		t.Fatal(err)
	}
	if n := utf8.RuneCountInString(github.WithMarker(f.gh.marker, f.gh.posted)); n > maxCommentChars {
		t.Errorf("%d characters", n)
	}
}

func TestRunInvokesPRCreate(t *testing.T) {
	tests := []struct {
		name, command string
		want          bool
	}{
		{"plain", "gh pr create --fill", true},
		{"after cd", "cd repo && gh pr create", true},
		{"assignment and keyword", "if true; then GH_TOKEN=x gh pr create; fi", true},
		{"substitution in quotes", `url="$(gh pr create --fill)"; echo "$url"`, true},
		{"continuation", "git push && \\\ngh pr create", true},
		{"heredoc body argument", "gh pr create --body \"$(cat <<'EOF'\ntext\nEOF\n)\"", true},
		{"after a heredoc", "cat <<EOF > f\nx\nEOF\ngh pr create", true},
		{"after a here-string", "cat <<<word\ngh pr create", true},
		{"quoted mention", `echo "run gh pr create"`, false},
		{"single quoted", `grep 'a; gh pr create' log`, false},
		{"escaped quote", `echo "\"; gh pr create"`, false},
		{"comment", "ls # then; gh pr create", false},
		{"heredoc mention", "cat <<'EOF' > notes\ngh pr create\nEOF", false},
		{"argument words", "echo gh pr create", false},
		{"another command", "gh pr create-x", false},
		{"trailing backslash", `ls \`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := invokesPRCreate(tt.command); got != tt.want {
				t.Errorf("invokesPRCreate(%q) = %v", tt.command, got)
			}
		})
	}
}
