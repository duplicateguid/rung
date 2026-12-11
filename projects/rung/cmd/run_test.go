package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/duplicateguid/rung/projects/rung/internal/audit"
	"github.com/duplicateguid/rung/projects/rung/internal/env"
)

const (
	testdataDir = "../testdata"
	goldenDir   = testdataDir + "/golden"
	// exploreBlock is a valid descriptor the built-in rules send to P0.
	exploreBlock = `{"id":"X1","work_kind":"explore","writes_code":false,"verifier":"unit_tests",` +
		`"spec_precision":"clear","novelty":"adapt_pattern","risk_domains":[],"independent_seams":1,` +
		`"est_context_tokens":60000,"depth":0,"attempt":0}`
)

type result struct {
	code        int
	out, errOut string
}

// sandbox points every user location at a temporary home, so no test sees real sessions, config or logins.
func sandbox(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GH_CONFIG_DIR", filepath.Join(home, "gh"))
	// No gh on the path: go-gh and the updater must not reach a real login.
	t.Setenv("PATH", t.TempDir())
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv(audit.EnvCopilotSession, "")
	return home
}

// noEnv is an empty environment: no RUNG_TARGET and no detected agent tool, wherever the tests run.
var noEnv = env.Map(nil)

// runApp runs a in an empty environment unless the test gave it one.
func runApp(a *app, stdin string, args ...string) result {
	if a.lookupEnv == nil {
		a.lookupEnv = noEnv
	}
	var out, errOut bytes.Buffer
	code := a.run(context.Background(), args, Streams{In: strings.NewReader(stdin), Out: &out, Err: &errOut})
	return result{code: code, out: out.String(), errOut: errOut.String()}
}

func runCLI(stdin string, args ...string) result {
	return runApp(&app{newGitHub: newGitHub}, stdin, args...)
}

func writeTemp(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	writeAt(t, path, content)
	return path
}

func writeAt(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func decode[T any](t *testing.T, text string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		t.Fatalf("decode %q: %v", text, err)
	}
	return v
}

// assertResult checks the exit code, and that standard error holds every wanted text.
func assertResult(t *testing.T, got result, code int, errTexts ...string) {
	t.Helper()
	if got.code != code {
		t.Errorf("exit code = %d, want %d (stderr %q)", got.code, code, got.errOut)
	}
	for _, text := range errTexts {
		if !strings.Contains(got.errOut, text) {
			t.Errorf("stderr = %q, want it to contain %q", got.errOut, text)
		}
	}
}

type fakeUpdater struct{ checks, forced *int }

func (f fakeUpdater) CheckAndUpdate(string) (string, error) { *f.checks++; return "", nil }

func (f fakeUpdater) ForceUpdate(string) (string, error) { *f.forced++; return "", nil }

func (fakeUpdater) FetchReleaseBody(string) (string, error) { return "", nil }

func TestUpdateChecks(t *testing.T) {
	tests := []struct {
		name           string
		args           []string
		checks, forced int
	}{
		{name: "a command checks", args: []string{"ladder"}, checks: 1},
		{name: "update forces", args: []string{"update"}, forced: 1},
		{name: "version is exempt", args: []string{"version"}},
		{name: "completion is exempt", args: []string{"completion", "bash"}},
		{name: "completing is exempt", args: []string{"__complete", "ladder", "--format", ""}},
		{name: "completing without descriptions is exempt", args: []string{"__completeNoDesc", "schema", ""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sandbox(t)
			var checks, forced int
			got := runApp(&app{updater: fakeUpdater{checks: &checks, forced: &forced}}, "", tt.args...)
			assertResult(t, got, 0)
			if checks != tt.checks || forced != tt.forced {
				t.Errorf("checks, forced = %d, %d, want %d, %d", checks, forced, tt.checks, tt.forced)
			}
		})
	}
}

func TestRootCommands(t *testing.T) {
	sandbox(t)
	tests := []struct {
		name    string
		args    []string
		code    int
		outText string
		errText string
	}{
		{name: "help", outText: "select"},
		{name: "version flag", args: []string{"--version"}, outText: "rung dev\n"},
		{name: "version command", args: []string{"version"}, outText: "rung dev (commit: unknown"},
		{name: "man page", args: []string{"man"}, outText: ".TH RUNG"},
		{name: "unknown command", args: []string{"nope"}, code: 2, errText: "unknown command"},
		{name: "unknown flag", args: []string{"select", "--nope"}, code: 2, errText: "unknown flag"},
		{name: "extra argument", args: []string{"select", "x"}, code: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := runCLI("", tt.args...)
			assertResult(t, got, tt.code, tt.errText)
			if !strings.Contains(got.out, tt.outText) {
				t.Errorf("stdout = %q, want it to contain %q", got.out, tt.outText)
			}
		})
	}
}

func TestCompletions(t *testing.T) {
	sandbox(t)
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{name: "audit source", args: []string{"audit", "--source", ""}, want: []string{"auto", "claude", "copilot"}},
		{name: "plan format", args: []string{"plan", "--format", ""}, want: []string{"markdown", "json"}},
		{name: "ladder format", args: []string{"ladder", "--format", "j"}, want: []string{"json"}},
		{name: "schema name", args: []string{"schema", ""}, want: []string{"request", "response", "config"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := runCLI("", append([]string{"__complete"}, tt.args...)...)
			assertResult(t, got, 0)
			if want := strings.Join(tt.want, "\n") + "\n:4\n"; !strings.HasPrefix(got.out, want) {
				t.Errorf("completions = %q, want %q", got.out, want)
			}
		})
	}
}

func TestFailingWriter(t *testing.T) {
	sandbox(t)
	for _, args := range [][]string{
		{"ladder"}, {"ladder", "--json"}, {"config", "show"}, {"config", "path"}, {"schema", "request"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var errOut bytes.Buffer
			streams := Streams{In: strings.NewReader(""), Out: failingWriter{}, Err: &errOut}
			if code := (&app{}).run(context.Background(), args, streams); code != exitFailure {
				t.Errorf("exit code = %d, want %d", code, exitFailure)
			}
		})
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

// runOnTerminal runs a command whose output the app takes for a terminal (or not).
func runOnTerminal(terminal bool, args ...string) result {
	a := &app{newGitHub: newGitHub, isTerminal: func(io.Writer) bool { return terminal }}
	return runApp(a, "", args...)
}
