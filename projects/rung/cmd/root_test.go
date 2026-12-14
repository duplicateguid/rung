package cmd

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// completionPath is the bash completion file under home.
func completionPath(home string) string {
	return filepath.Join(home, configDirName, programName, programName+completionSuffix)
}

// TestCompletionDest checks that an update rewrites the completion file under the home directory, whatever
// XDG_CONFIG_HOME says, and a relative one without a home directory.
func TestCompletionDest(t *testing.T) {
	cases := []struct {
		name   string
		noHome bool
		xdg    bool
	}{
		{name: "install.sh path"},
		{name: "xdg config home is ignored", xdg: true},
		{name: "no home directory", noHome: true},
		{name: "no home directory with xdg config home", noHome: true, xdg: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			want := completionPath(home)
			if tc.noHome {
				home, want = "", completionPath(".")
			}
			t.Setenv("HOME", home)
			xdg := ""
			if tc.xdg {
				xdg = t.TempDir()
			}
			t.Setenv("XDG_CONFIG_HOME", xdg)
			if got := (&app{}).updateOptions().CompletionDest(); got != want {
				t.Errorf("update completion destination = %q, want %q", got, want)
			}
		})
	}
}

// TestCompletionDestMatchesInstallScript checks that scripts/install.sh writes and sources the file an update
// rewrites.
func TestCompletionDestMatchesInstallScript(t *testing.T) {
	script, err := os.ReadFile(filepath.Join("..", "..", "..", "scripts", "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)

	vars := map[string]string{"HOME": home}
	assignment := regexp.MustCompile(`(?m)^(NAME|CONFIG_DIR|COMPLETION_FILE)=(.*)$`)
	for _, m := range assignment.FindAllStringSubmatch(string(script), -1) {
		vars[m[1]] = os.Expand(strings.Trim(m[2], `"`), func(name string) string { return vars[name] })
	}
	want := completionDest()
	if got := vars["COMPLETION_FILE"]; got != want {
		t.Errorf("COMPLETION_FILE = %q, want %q", got, want)
	}

	line := regexp.MustCompile(`(?m)^COMPLETION_LINE='(.*)'$`).FindStringSubmatch(string(script))
	if line == nil {
		t.Fatal("no COMPLETION_LINE in install.sh")
	}
	paths := regexp.MustCompile(`"([^"]*)"`).FindAllStringSubmatch(line[1], -1)
	if len(paths) != 2 {
		t.Fatalf("COMPLETION_LINE names %d paths, want the tested and the sourced one", len(paths))
	}
	for _, p := range paths {
		if got := os.Expand(p[1], func(name string) string { return vars[name] }); got != want {
			t.Errorf("COMPLETION_LINE path = %q, want %q", got, want)
		}
	}
}

// TestUpdateOptionsKeepRepo checks that the update options still point at the release repo and the updater.
func TestUpdateOptionsKeepRepo(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	opts := (&app{}).updateOptions()
	if opts.Repo != releaseRepo {
		t.Errorf("Repo = %q, want %q", opts.Repo, releaseRepo)
	}
	if opts.CompletionDest == nil {
		t.Fatal("CompletionDest is nil")
	}
}
