package cmd

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/duplicateguid/rung/projects/rung/internal/audit"
	"github.com/duplicateguid/rung/projects/rung/internal/github"
)

const (
	copilotCoordinator = "coord-0000"
	claudeCoordinator  = "11111111-1111-4111-8111-111111111111"
	prFlag             = "example/app#7"
)

type fakeGitHub struct {
	reasons []string
	err     error
	posted  []string
}

func (f *fakeGitHub) NotReadyReasons(context.Context, github.PRRef) ([]string, error) {
	return f.reasons, f.err
}

func (f *fakeGitHub) IsOpenDefaultBranchPR(context.Context, github.PRRef) (bool, error) {
	return true, nil
}

func (f *fakeGitHub) LoadPRScope(_ context.Context, ref github.PRRef) (*github.PRScope, error) {
	return &github.PRScope{Ref: ref, Head: "feature/example"}, nil
}

func (f *fakeGitHub) UpsertComment(_ context.Context, _ github.PRRef, _, body string) (github.CommentAction, error) {
	f.posted = append(f.posted, body)
	return "created", nil
}

func runAudit(gh *fakeGitHub, args ...string) result {
	a := &app{newGitHub: func() (audit.GitHub, error) { return gh, nil }}
	return runApp(a, "", append([]string{"audit"}, args...)...)
}

// sessions copies the synthetic session fixtures into a sandboxed home.
func sessions(t *testing.T) string {
	t.Helper()
	home := sandbox(t)
	copyTree(t, filepath.Join(testdataDir, "copilot", "state"), filepath.Join(home, ".copilot", "session-state"))
	copyTree(t, filepath.Join(testdataDir, "claude", "projects"), filepath.Join(home, ".claude", "projects"))
	return home
}

func copyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err == nil {
			writeAt(t, filepath.Join(to, rel), read(t, path))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestAuditCopilot(t *testing.T) {
	sessions(t)
	t.Setenv(audit.EnvCopilotSession, copilotCoordinator)
	// B1 ran on sonnet, and the selector wants an exploration on haiku.
	blocks := writeTemp(t, "blocks.json", "["+strings.Replace(exploreBlock, "X1", "B1", 1)+"]")
	tests := []struct {
		name   string
		gh     *fakeGitHub
		args   []string
		code   int
		out    string
		posted int
	}{
		{
			name: "dry run with findings", gh: &fakeGitHub{}, args: []string{"--dry-run"}, code: 1,
			out: "<!-- model-selection-audit:" + copilotCoordinator + " -->",
		},
		{name: "posts", gh: &fakeGitHub{}, code: 1, out: "created audit comment on " + prFlag, posted: 1},
		{
			name: "not ready", gh: &fakeGitHub{reasons: []string{"PR is a draft"}}, code: 10,
			out: "NOT_READY\n- PR is a draft\n",
		},
		{
			name: "forced past the gate", gh: &fakeGitHub{reasons: []string{"PR is a draft"}},
			args: []string{"--force", "--dry-run"}, code: 1, out: "Provisional",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := runAudit(tt.gh, append([]string{"--blocks", blocks, "--pr", prFlag}, tt.args...)...)
			assertResult(t, got, tt.code)
			if !strings.Contains(got.out, tt.out) {
				t.Errorf("stdout = %q, want it to contain %q", got.out, tt.out)
			}
			if len(tt.gh.posted) != tt.posted {
				t.Errorf("posted %d comments, want %d", len(tt.gh.posted), tt.posted)
			}
		})
	}
}

func TestAuditPullRequestRequirement(t *testing.T) {
	sessions(t)
	blocks := writeTemp(t, "blocks.json", "[]")
	tests := []struct {
		name   string
		args   []string
		code   int
		out    string
		errOut string
	}{
		{
			name: "dry run needs none", args: []string{"--dry-run"}, code: 1,
			out: "<!-- model-selection-audit:" + claudeCoordinator + " -->",
		},
		{name: "posting needs one", code: 2, errOut: "pass --pr"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gh := &fakeGitHub{reasons: []string{"PR is a draft"}}
			got := runAudit(gh, append([]string{"--session", claudeCoordinator, "--blocks", blocks}, tt.args...)...)
			assertResult(t, got, tt.code, tt.errOut)
			if !strings.Contains(got.out, tt.out) || len(gh.posted) != 0 {
				t.Errorf("stdout = %q, posted %d", got.out, len(gh.posted))
			}
		})
	}
}

func TestAuditLabelsTheCoordinatorWithItsTitle(t *testing.T) {
	sessions(t)
	got := runAudit(&fakeGitHub{}, "--session", copilotCoordinator, "--source", "copilot",
		"--blocks", writeTemp(t, "blocks.json", "[]"), "--pr", prFlag, "--dry-run")
	if !strings.Contains(got.out, "Fix: the thing") {
		t.Errorf("comment lacks the session title: %q", got.out)
	}
}

func TestAuditJSON(t *testing.T) {
	sessions(t)
	args := []string{"--session", claudeCoordinator, "--blocks", writeTemp(t, "blocks.json", "[]"), "--pr", prFlag}
	got := runAudit(&fakeGitHub{}, append(args, "--json")...)
	res := decode[auditResult](t, got.out)
	if res.ExitCode != got.code || res.Report == nil || res.Report.Coordinator.Source != audit.SourceClaude {
		t.Errorf("result = %+v, exit %d (%s)", res, got.code, got.errOut)
	}
	if !strings.Contains(got.errOut, "created audit comment") {
		t.Errorf("stderr = %q", got.errOut)
	}
	notReady := runAudit(&fakeGitHub{reasons: []string{"draft"}}, append(args, "--fields", "outcome,report")...)
	if want := `{"outcome":"not_ready","report":null}` + "\n"; notReady.out != want || notReady.code != 10 {
		t.Errorf("not ready = %d %q, want %q", notReady.code, notReady.out, want)
	}
}

func TestAuditUnknownFieldPostsNothing(t *testing.T) {
	sessions(t)
	gh := &fakeGitHub{}
	got := runAudit(gh, "--session", claudeCoordinator, "--blocks", writeTemp(t, "blocks.json", "[]"), "--pr", prFlag,
		"--fields", "outcome,nope")
	assertResult(t, got, 2, "unknown field")
	if len(gh.posted) != 0 || got.out != "" {
		t.Errorf("posted %d comments, stdout %q", len(gh.posted), got.out)
	}
}

func TestAuditClean(t *testing.T) {
	home := sessions(t)
	writeAt(t, filepath.Join(home, ".copilot", "session-state", "quiet", "workspace.yaml"), "id: quiet\n")
	// The default blocks file is the Copilot session's.
	writeAt(t, filepath.Join(home, ".copilot", "session-state", "quiet", "files", "blocks.json"), "[]")
	gh := &fakeGitHub{}
	got := runAudit(gh, "--session", "quiet", "--source", "copilot", "--pr", prFlag)
	assertResult(t, got, 0)
	if len(gh.posted) != 1 {
		t.Errorf("posted %d comments", len(gh.posted))
	}
}

func TestAuditErrors(t *testing.T) {
	home := sessions(t)
	blocks := writeTemp(t, "blocks.json", "[]")
	base := []string{"--session", copilotCoordinator, "--blocks", blocks, "--pr", prFlag}
	with := func(args ...string) []string { return append(append([]string{}, base...), args...) }
	tests := []struct {
		name string
		gh   *fakeGitHub
		args []string
		want string
	}{
		{name: "no session", args: []string{"--pr", prFlag}, want: "session id not found"},
		{name: "claude needs a session", args: []string{"--source", "claude"}, want: "session id not found"},
		{name: "unknown source", args: []string{"--source", "other"}, want: "must be one of auto, claude, copilot"},
		{name: "unknown session", args: []string{"--session", "nope"}, want: "not found"},
		{name: "missing blocks", args: []string{"--session", copilotCoordinator}, want: "blocks.json not found"},
		{
			name: "invalid blocks",
			args: with("--blocks", writeTemp(t, "bad.json", "{}")), want: "$",
		},
		{name: "invalid overrides", args: with("--overrides", writeTemp(t, "o.json", "{}")), want: "overrides"},
		{name: "invalid rules", args: with("--rules", "nope.yaml"), want: "read rules"},
		{name: "bad pull request", args: with("--pr", "nope"), want: "invalid pull request"},
		{name: "github failure", gh: &fakeGitHub{err: errors.New("boom")}, args: base, want: "boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gh := tt.gh
			if gh == nil {
				gh = &fakeGitHub{}
			}
			assertResult(t, runAudit(gh, tt.args...), 2, tt.want)
		})
	}

	failing := &app{newGitHub: func() (audit.GitHub, error) { return nil, errors.New("no login") }}
	assertResult(t, runApp(failing, "", append([]string{"audit"}, base...)...), 2, "no login")

	// A store that cannot be opened is reported, unless only Claude sessions are wanted.
	writeAt(t, filepath.Join(home, ".copilot", "session-store.db"), "not a database")
	assertResult(t, runAudit(&fakeGitHub{}, base...), 2, "session")
	assertResult(t, runAudit(&fakeGitHub{}, "--source", "claude", "--session", claudeCoordinator,
		"--blocks", blocks, "--pr", prFlag, "--dry-run", "--force"), 0)
}

func TestAuditNeedsAHome(t *testing.T) {
	sandbox(t)
	t.Setenv("HOME", "")
	for _, source := range []string{"claude", "copilot"} {
		assertResult(t, runAudit(&fakeGitHub{}, "--source", source, "--session", "x"), 2, "HOME")
	}
}

func TestNewGitHub(t *testing.T) {
	sandbox(t)
	if client, err := newGitHub(); err == nil || client != nil {
		t.Errorf("newGitHub() without a login = %v, %v, want an error", client, err)
	}
	t.Setenv("GH_TOKEN", "example-token")
	if client, err := newGitHub(); err != nil || client == nil {
		t.Errorf("newGitHub() = %v, %v", client, err)
	}
	if got := reviewScope(nil); got != nil {
		t.Errorf("reviewScope(nil) = %+v", got)
	}
}

func TestRun(t *testing.T) {
	sandbox(t)
	var out strings.Builder
	streams := Streams{In: strings.NewReader(""), Out: &out, Err: &out}
	if code := Run(context.Background(), []string{"--version"}, streams); code != 0 {
		t.Errorf("Run() = %d, %q", code, out.String())
	}
}
