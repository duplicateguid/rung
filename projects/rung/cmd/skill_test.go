package cmd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/duplicateguid/rung/projects/rung/internal/env"
	"github.com/duplicateguid/rung/projects/rung/internal/skill"
)

// asCLI makes this test binary behave as rung, so that update can run it as the installed binary.
const asCLI = "RUNG_TEST_AS_CLI"

// TestMain keeps every test, sandboxed or not, away from the user's own config and installed skills: each command
// refreshes the recorded copies as it starts.
func TestMain(m *testing.M) {
	if os.Getenv(asCLI) != "" {
		os.Exit(Run(context.Background(), os.Args[1:], Streams{In: os.Stdin, Out: os.Stdout, Err: os.Stderr}))
	}
	os.Exit(runIsolated(m))
}

func runIsolated(m *testing.M) int {
	home, err := os.MkdirTemp("", "rung-test-home-")
	if err != nil {
		panic(err)
	}
	defer func() { _ = os.RemoveAll(home) }()
	for name, value := range map[string]string{
		"HOME":              home,
		"XDG_CONFIG_HOME":   filepath.Join(home, ".config"),
		env.ClaudeConfigDir: filepath.Join(home, ".claude"),
		env.CopilotHome:     filepath.Join(home, ".copilot"),
	} {
		if err := os.Setenv(name, value); err != nil {
			panic(err)
		}
	}
	return m.Run()
}

const (
	oldSkillVersion = "0.0.1"
	foreignSkill    = "---\nname: rung\n---\nmine\n"
)

func skillFile(home, tool string) string {
	return filepath.Join(home, tool, "skills", skill.Name, skill.FileName)
}

func TestSkillShow(t *testing.T) {
	sandbox(t)
	got := runCLI("", "skill", "show")
	assertResult(t, got, 0)
	if got.out != string(skill.Render(Version)) {
		t.Errorf("show = %q", got.out[:min(len(got.out), 200)])
	}
	asJSON := decode[skillContent](t, runCLI("", "skill", "show", "--json").out)
	if asJSON != (skillContent{Name: skill.Name, Version: Version, Content: got.out}) {
		t.Errorf("show --json = %+v", asJSON.Name)
	}
	named := runCLI("", "skill", "show", "--fields", "name")
	if want := `{"name":"rung"}` + "\n"; named.out != want {
		t.Errorf("show --fields = %q", named.out)
	}
	if help := runCLI("", "skill"); !strings.Contains(help.out, "install") {
		t.Errorf("skill = %q", help.out)
	}
}

func TestSkillInstallDirectory(t *testing.T) {
	tests := []struct {
		name string
		args []string
		env  map[string]string
		// want is the file written, relative to the home.
		want string
	}{
		{name: "detected claude", env: map[string]string{env.ClaudeCode: "1"}, want: ".claude"},
		{name: "detected copilot", env: map[string]string{env.CopilotSession: "s"}, want: ".copilot"},
		{name: "variable", env: map[string]string{env.Target: "copilot", env.ClaudeCode: "1"}, want: ".copilot"},
		{name: "flag", args: []string{"--target", "claude"}, env: map[string]string{env.Target: "copilot"},
			want: ".claude"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := sandbox(t)
			a := &app{lookupEnv: env.Map(tt.env)}
			got := runApp(a, "", append([]string{"skill", "install"}, tt.args...)...)
			assertResult(t, got, 0)
			path := skillFile(home, tt.want)
			if got.out != "created "+path+"\n" {
				t.Errorf("install = %q, want %q", got.out, path)
			}
			if read(t, path) != string(skill.Render(Version)) {
				t.Error("the installed file is not the rendered skill")
			}
			if got := read(t, skillRegistry(0).Path); !strings.Contains(got, filepath.Dir(path)) {
				t.Errorf("record = %q", got)
			}
		})
	}
}

func TestSkillInstallIntoDir(t *testing.T) {
	home := sandbox(t)
	dir := filepath.Join(home, "custom")
	path := filepath.Join(dir, skill.FileName)
	install := func(args ...string) result {
		return runCLI("", append([]string{"skill", "install", "--dir", dir}, args...)...)
	}

	dry := install("--dry-run")
	assertResult(t, dry, 0)
	if dry.out != "would create "+path+"\n" {
		t.Errorf("dry run = %q", dry.out)
	}
	assertResult(t, install("--fields", "nope"), 2, "unknown field")
	for _, p := range []string{path, skillRegistry(0).Path} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s was written: %v", p, err)
		}
	}

	assertResult(t, install(), 0)
	if got := read(t, skillRegistry(0).Path); got != `[{"dir":"`+dir+`"}]` {
		t.Errorf("record = %q", got)
	}
	if again := install(); again.out != "unchanged "+path+"\n" {
		t.Errorf("again = %q", again.out)
	}

	writeAt(t, path, foreignSkill)
	assertResult(t, install(), 2, "was not written by rung", "--force")
	if read(t, path) != foreignSkill {
		t.Error("install overwrote a foreign file")
	}
	forced := install("--force", "--json")
	assertResult(t, forced, 0)
	want := skill.Result{Path: path, Action: skill.Update, Version: Version}
	if got := decode[skill.Result](t, forced.out); got != want {
		t.Errorf("--json = %+v, want %+v", got, want)
	}

	writeAt(t, path, string(skill.Render(oldSkillVersion)))
	if got := install("--dry-run"); got.out != "would update "+path+"\n" {
		t.Errorf("dry run over an old copy = %q", got.out)
	}
}

func TestSkillInstallErrors(t *testing.T) {
	custom := "targets:\n  cursor: {families: {}}\n"
	tests := []struct {
		name  string
		rules string
		args  []string
		err   string
	}{
		{name: "no target", err: "pass --dir"},
		{name: "empty target", args: []string{"--target", ""}, err: "pass --dir"},
		{name: "unknown target", args: []string{"--target", "cursor"}, err: "unknown target"},
		{name: "target without a directory", rules: custom, args: []string{"--target", "cursor"}, err: "pass --dir"},
		{name: "bad rules", rules: "nope: 1\n", err: "nope"},
		{name: "empty dir", args: []string{"--dir", ""}, err: "must not be empty"},
		{name: "dir and target", args: []string{"--dir", "x", "--target", "claude"}, err: "none of the others can be"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := sandbox(t)
			if tt.rules != "" {
				writeAt(t, filepath.Join(home, ".config", "rung", "config.yaml"), tt.rules)
			}
			assertResult(t, runCLI("", append([]string{"skill", "install"}, tt.args...)...), 2, tt.err)
		})
	}
}

func TestSkillInstallWithACorruptRecordWritesNothing(t *testing.T) {
	home := sandbox(t)
	writeAt(t, skillRegistry(0).Path, "nope")
	got := runCLI("", "skill", "install", "--target", "claude")
	assertResult(t, got, 2, skillRegistry(0).Path+" is not valid, delete it")
	if _, err := os.Stat(skillFile(home, ".claude")); !os.IsNotExist(err) {
		t.Errorf("the skill was written: %v", err)
	}
	if read(t, skillRegistry(0).Path) != "nope" {
		t.Error("the record was rewritten")
	}
}

func TestSkillInstallRecordsAnAbsoluteDirectory(t *testing.T) {
	home := sandbox(t)
	t.Chdir(home)
	a := &app{lookupEnv: env.Map(map[string]string{env.CopilotHome: "relative"})}
	assertResult(t, runApp(a, "", "skill", "install", "--target", "copilot"), 0)
	want := filepath.Join(home, "relative", "skills", skill.Name)
	if got := read(t, skillRegistry(0).Path); got != `[{"dir":"`+want+`"}]` {
		t.Errorf("record = %q, want %q", got, want)
	}
}

func TestSkillInstallReportsARegistryItCannotWrite(t *testing.T) {
	home := sandbox(t)
	if err := os.MkdirAll(filepath.Join(home, ".config", "rung", skillRegistryFile), 0o755); err != nil {
		t.Fatal(err)
	}
	got := runCLI("", "skill", "install", "--dir", filepath.Join(home, "custom"))
	assertResult(t, got, 2, "installed skill list")
}

// installSkills installs into the default claude directory and into each of dirs, and returns the files.
func installSkills(t *testing.T, home string, dirs ...string) []string {
	t.Helper()
	assertResult(t, runCLI("", "skill", "install", "--target", "claude"), 0)
	paths := []string{skillFile(home, ".claude")}
	for _, dir := range dirs {
		assertResult(t, runCLI("", "skill", "install", "--dir", dir), 0)
		paths = append(paths, filepath.Join(dir, skill.FileName))
	}
	return paths
}

// age replaces each file with the copy an older rung installed.
func age(t *testing.T, paths ...string) {
	t.Helper()
	for _, path := range paths {
		writeAt(t, path, string(skill.Render(oldSkillVersion)))
	}
}

func assertContent(t *testing.T, path, want string) {
	t.Helper()
	if got := read(t, path); got != want {
		t.Errorf("%s holds %d bytes, want %d", path, len(got), len(want))
	}
}

func TestStartupRefreshesOldSkills(t *testing.T) {
	home := sandbox(t)
	paths := installSkills(t, home, filepath.Join(home, "custom"))
	age(t, paths...)

	got := runCLI("", "ladder", "--json")
	assertResult(t, got, 0)
	decode[[]map[string]string](t, got.out)
	for _, path := range paths {
		assertContent(t, path, string(skill.Render(Version)))
		if !strings.Contains(got.errOut, "refreshed "+path+" to rung "+Version+"\n") {
			t.Errorf("stderr = %q, want %s", got.errOut, path)
		}
	}
	if lines := strings.Count(got.errOut, "\n"); lines != len(paths) {
		t.Errorf("stderr has %d lines: %q", lines, got.errOut)
	}
	if again := runCLI("", "ladder"); again.errOut != "" {
		t.Errorf("an equal version printed %q", again.errOut)
	}
}

func TestStartupRefreshLeavesAlone(t *testing.T) {
	old := string(skill.Render(oldSkillVersion))
	tests := []struct {
		name    string
		content string
		args    []string
		env     map[string]string
	}{
		{name: "unstamped copy", content: foreignSkill, args: []string{"ladder"}},
		{name: "opted out", content: old, args: []string{"ladder"}, env: map[string]string{env.NoSkillRefresh: "1"}},
		{name: "completing", content: old, args: []string{"__complete", "ladder", "--format", ""}},
		{name: "install dry run", content: old, args: []string{"skill", "install", "--target", "claude", "--dry-run"}},
		{name: "edited copy of this version", content: string(skill.Render(Version)) + "note\n",
			args: []string{"ladder"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := sandbox(t)
			path := installSkills(t, home)[0]
			writeAt(t, path, tt.content)
			got := runApp(&app{lookupEnv: env.Map(tt.env)}, "", tt.args...)
			assertResult(t, got, 0)
			if strings.Contains(got.errOut, "refreshed") {
				t.Errorf("stderr = %q", got.errOut)
			}
			assertContent(t, path, tt.content)
		})
	}
}

func TestStartupWarnsOnceAboutAnEditedSkill(t *testing.T) {
	home := sandbox(t)
	path := installSkills(t, home)[0]
	edited := string(skill.Render(oldSkillVersion)) + "my note\n"
	writeAt(t, path, edited)

	first := runCLI("", "ladder")
	assertResult(t, first, 0, "warning: skill "+path+" not refreshed", "--force")
	if second := runCLI("", "ladder"); second.errOut != "" {
		t.Errorf("warned twice: %q", second.errOut)
	}
	assertContent(t, path, edited)

	// Installing over it starts afresh, so a later edit is reported again.
	assertResult(t, runCLI("", "skill", "install", "--target", "claude", "--force"), 0)
	writeAt(t, path, edited)
	assertResult(t, runCLI("", "ladder"), 0, "warning: skill "+path)
}

func TestStartupRefreshFailuresAreWarnings(t *testing.T) {
	t.Run("unwritable target", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root can write anywhere")
		}
		home := sandbox(t)
		dir := filepath.Join(home, "custom")
		path := installSkills(t, home, dir)[1]
		age(t, path)
		if err := os.Chmod(dir, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
		got := runCLI("", "ladder")
		assertResult(t, got, 0, "warning: skill "+path+" not refreshed", "permission denied")
		assertContent(t, path, string(skill.Render(oldSkillVersion)))
		if again := runCLI("", "ladder"); again.errOut != "" {
			t.Errorf("warned twice: %q", again.errOut)
		}
	})
	t.Run("broken record", func(t *testing.T) {
		sandbox(t)
		writeAt(t, skillRegistry(0).Path, "nope")
		assertResult(t, runCLI("", "ladder"), 0, "warning: installed skills not refreshed")
	})
}

// updateApp is an app whose installed binary is path, with an updater that does replace.
func updateApp(path string, err error, replace func()) *app {
	return &app{
		updater:    replacingUpdater{replace: replace},
		executable: func() (string, error) { return path, err },
	}
}

// replacingUpdater stands for an update: replace leaves the copies behind the binary.
type replacingUpdater struct {
	fakeUpdater
	replace func()
}

func (u replacingUpdater) ForceUpdate(string) (string, error) {
	u.replace()
	return "", nil
}

func TestUpdateRefreshesWithTheInstalledBinary(t *testing.T) {
	home := sandbox(t)
	paths := installSkills(t, home, filepath.Join(home, "custom"))
	t.Setenv(asCLI, "1")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	got := runApp(updateApp(self, nil, func() { age(t, paths...) }), "", "update")
	assertResult(t, got, 0, "refreshed "+paths[0], "refreshed "+paths[1])
	for _, path := range paths {
		assertContent(t, path, string(skill.Render(Version)))
	}
}

func TestUpdateRefreshWarnings(t *testing.T) {
	tests := []struct {
		name      string
		installed bool
		err       error
		warning   string
	}{
		{name: "nothing installed", err: errors.New("not asked")},
		{name: "no executable", installed: true, err: errors.New("gone"), warning: "not refreshed: gone"},
		{name: "executable fails", installed: true, warning: "installed skills not refreshed: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := sandbox(t)
			if tt.installed {
				installSkills(t, home)
			}
			got := runApp(updateApp(filepath.Join(home, "missing"), tt.err, func() {}), "", "update")
			assertResult(t, got, 0, tt.warning)
			if tt.warning == "" && got.errOut != "" {
				t.Errorf("stderr = %q", got.errOut)
			}
		})
	}
}

// whileLocked runs run while the skill record is locked, as another rung installing would hold it.
func whileLocked(t *testing.T, run func()) {
	t.Helper()
	release := errors.New("release without saving")
	err := skillRegistry(0).Add("held", func() error {
		run()
		return release
	})
	if !errors.Is(err, release) {
		t.Fatalf("lock the record: %v", err)
	}
}

func TestStartupRefreshSkipsALockedRecord(t *testing.T) {
	home := sandbox(t)
	path := installSkills(t, home)[0]
	age(t, path)
	whileLocked(t, func() {
		got := runCLI("", "ladder", "--json")
		assertResult(t, got, 0)
		if got.errOut != "" {
			t.Errorf("stderr = %q", got.errOut)
		}
		decode[[]map[string]string](t, got.out)
		assertContent(t, path, string(skill.Render(oldSkillVersion)))
	})
	assertResult(t, runCLI("", "ladder"), 0, "refreshed "+path)
}

func TestSkillInstallTimesOutOnALockedRecord(t *testing.T) {
	home := sandbox(t)
	whileLocked(t, func() {
		a := &app{lockWait: 50 * time.Millisecond}
		got := runApp(a, "", "skill", "install", "--target", "claude")
		assertResult(t, got, 2, "another rung holds the lock: "+skillRegistry(0).Path+".lock")
	})
	if _, err := os.Stat(skillFile(home, ".claude")); !os.IsNotExist(err) {
		t.Errorf("the skill was written: %v", err)
	}
}

// makeUnwritable takes away the write permission of each directory until the test ends.
func makeUnwritable(t *testing.T, dirs ...string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	for _, dir := range dirs {
		if err := os.Chmod(dir, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	}
}

// The update has happened by the time the skills are refreshed, so a failed refresh is one warning and no error.
func TestUpdateOnlyWarnsWhenTheRefreshFails(t *testing.T) {
	tests := []struct {
		name string
		// run runs update, whose new binary leaves the copy at path behind, while something stops the refresh.
		run  func(t *testing.T, path string, update func(replace func()) result) result
		want string
	}{
		{name: "locked record", want: "another rung holds the lock: ",
			run: func(t *testing.T, path string, update func(func()) result) (got result) {
				whileLocked(t, func() { got = update(func() { age(t, path) }) })
				return got
			}},
		// The warning about the copy has to be saved in the record, which cannot be written either.
		{name: "unwritable skill and record directories", want: "installed skill list: ",
			run: func(t *testing.T, path string, update func(func()) result) result {
				return update(func() {
					age(t, path)
					makeUnwritable(t, filepath.Dir(path), filepath.Dir(skillRegistry(0).Path))
				})
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := sandbox(t)
			path := installSkills(t, home, filepath.Join(home, "custom"))[1]
			t.Setenv(asCLI, "1")
			self, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			got := tt.run(t, path, func(replace func()) result {
				return runApp(updateApp(self, nil, replace), "", "update")
			})
			assertOneRefreshWarning(t, got, tt.want)
			assertContent(t, path, string(skill.Render(oldSkillVersion)))
		})
	}
}

func TestUpdateOnlyWarnsWhenTheInstalledBinaryFails(t *testing.T) {
	home := sandbox(t)
	installSkills(t, home)
	broken := writeTemp(t, "rung", "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(broken, 0o700); err != nil {
		t.Fatal(err)
	}
	got := runApp(updateApp(broken, nil, func() {}), "", "update")
	assertOneRefreshWarning(t, got, "exit status 1")
}

// assertOneRefreshWarning checks that the command succeeded and warned once, with reason, that it did not refresh.
func assertOneRefreshWarning(t *testing.T, got result, reason string) {
	t.Helper()
	const warning = "warning: installed skills not refreshed: "
	assertResult(t, got, 0, warning, reason)
	if n := strings.Count(got.errOut, warning); n != 1 || strings.Contains(got.errOut, "error:") {
		t.Errorf("stderr = %q, want one warning and no error", got.errOut)
	}
}

type failingUpdater struct{ fakeUpdater }

func (failingUpdater) ForceUpdate(string) (string, error) { return "", errors.New("offline") }

func TestFailedUpdate(t *testing.T) {
	sandbox(t)
	got := runApp(&app{updater: failingUpdater{}}, "", "update")
	assertResult(t, got, 2, "offline")
}
