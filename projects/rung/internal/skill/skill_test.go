package skill

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/duplicateguid/rung/projects/rung/internal/env"
	"github.com/duplicateguid/rung/projects/rung/internal/target"
)

const (
	oldVersion = "0.0.1"
	newVersion = "1.2.3"
	foreign    = "---\nname: rung\n---\nmine\n"
)

func put(t *testing.T, dir string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(dir, dirMode); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, FileName), data, fileMode); err != nil {
		t.Fatal(err)
	}
}

func TestRenderStampsValidFrontmatter(t *testing.T) {
	text := string(Render(newVersion))
	head, _, ok := strings.Cut(strings.TrimPrefix(text, "---\n"), frontmatterEnd)
	if !ok {
		t.Fatalf("no frontmatter in %q", text[:100])
	}
	var front struct {
		Name        string            `yaml:"name"`
		Description string            `yaml:"description"`
		Metadata    map[string]string `yaml:"metadata"`
	}
	if err := yaml.Unmarshal([]byte(head), &front); err != nil {
		t.Fatal(err)
	}
	if front.Name != Name || front.Metadata["rung-version"] != newVersion {
		t.Errorf("frontmatter = %+v", front)
	}
	// Agent Skills limits the description to 1024 characters.
	if front.Description == "" || len(front.Description) > 1024 {
		t.Errorf("description has %d characters", len(front.Description))
	}
}

func TestOwnership(t *testing.T) {
	rendered := Render(newVersion)
	tests := []struct {
		name           string
		data           []byte
		stamped, owned bool
	}{
		{"rendered", rendered, true, true},
		{"another version", Render(oldVersion), true, true},
		{"edited after install", append(slices.Clone(rendered), "note\n"...), true, false},
		{"not stamped", []byte(foreign), false, false},
		{"embedded source", []byte(source), false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, got := stampedVersion(tt.data); got != tt.stamped {
				t.Errorf("stampedVersion() ok = %v", got)
			}
			if got := Owned(tt.data); got != tt.owned {
				t.Errorf("Owned() = %v", got)
			}
		})
	}
}

func TestDir(t *testing.T) {
	userHome := t.TempDir()
	t.Setenv("HOME", userHome)
	moved := t.TempDir()
	workingDir := t.TempDir()
	t.Chdir(workingDir)
	tests := []struct {
		name   string
		target string
		env    map[string]string
		want   string
	}{
		{"claude", target.Claude, nil, filepath.Join(userHome, ".claude", "skills", Name)},
		{"claude moved", target.Claude, map[string]string{env.ClaudeConfigDir: moved}, filepath.Join(moved, "skills", Name)},
		{"copilot", target.Copilot, nil, filepath.Join(userHome, ".copilot", "skills", Name)},
		{"copilot moved", target.Copilot, map[string]string{env.CopilotHome: moved}, filepath.Join(moved, "skills", Name)},
		{"empty variable", target.Copilot, map[string]string{env.CopilotHome: ""},
			filepath.Join(userHome, ".copilot", "skills", Name)},
		{"relative variable", target.Claude, map[string]string{env.ClaudeConfigDir: "rel"},
			filepath.Join(workingDir, "rel", "skills", Name)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Dir(tt.target, env.Map(tt.env))
			if err != nil || got != tt.want {
				t.Errorf("Dir() = %q, %v, want %q", got, err, tt.want)
			}
		})
	}
	for _, name := range []string{"", "cursor"} {
		if _, err := Dir(name, env.Map(nil)); err == nil || !strings.Contains(err.Error(), "--dir") {
			t.Errorf("Dir(%q) error = %v", name, err)
		}
	}
	t.Setenv("HOME", "")
	if _, err := Dir(target.Claude, env.Map(nil)); err == nil {
		t.Error("Dir() without a home succeeded")
	}
}

func TestInstall(t *testing.T) {
	edited := append(Render(oldVersion), "note\n"...)
	tests := []struct {
		name    string
		before  []byte
		opts    Options
		action  Action
		wantErr error
		written bool
	}{
		{name: "new", action: Create, written: true},
		{name: "new dry run", opts: Options{DryRun: true}, action: Create},
		{name: "same", before: Render(newVersion), action: Unchanged, written: true},
		{name: "older", before: Render(oldVersion), action: Update, written: true},
		{name: "older dry run", before: Render(oldVersion), opts: Options{DryRun: true}, action: Update},
		{name: "foreign", before: []byte(foreign), wantErr: ErrNotOwned},
		{name: "foreign dry run", before: []byte(foreign), opts: Options{DryRun: true}, wantErr: ErrNotOwned},
		{name: "edited", before: edited, wantErr: ErrNotOwned},
		{name: "forced", before: []byte(foreign), opts: Options{Force: true}, action: Update, written: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "skills", Name)
			if tt.before != nil {
				put(t, dir, tt.before)
			}
			got, err := Install(dir, newVersion, tt.opts)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Install() error = %v, want %v", err, tt.wantErr)
			}
			if got.Action != tt.action {
				t.Errorf("action = %q, want %q", got.Action, tt.action)
			}
			after, _ := os.ReadFile(filepath.Join(dir, FileName))
			want := tt.before
			if tt.written {
				want = Render(newVersion)
			}
			if !bytes.Equal(after, want) {
				t.Errorf("file holds %d bytes, want %d", len(after), len(want))
			}
		})
	}
}

func TestInstallErrors(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, fileMode); err != nil {
		t.Fatal(err)
	}
	unreadable := t.TempDir()
	if err := os.Mkdir(filepath.Join(unreadable, FileName), dirMode); err != nil {
		t.Fatal(err)
	}
	for name, dir := range map[string]string{
		"under a file": filepath.Join(file, Name), "unreadable": unreadable, "unwritable": readOnly(t),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Install(dir, newVersion, Options{}); err == nil {
				t.Error("Install() succeeded")
			}
		})
	}
}

// readOnly is a directory nothing can be created in, or the test is skipped where permissions do not apply.
func readOnly(t *testing.T) string {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	return dir
}

func TestInstallKeepsASymlink(t *testing.T) {
	dir, store := t.TempDir(), t.TempDir()
	put(t, store, Render(oldVersion))
	link := filepath.Join(dir, FileName)
	if err := os.Symlink(filepath.Join(store, FileName), link); err != nil {
		t.Fatal(err)
	}
	if _, err := Install(dir, newVersion, Options{}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(link)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link is now %v, %v", info.Mode(), err)
	}
	if data, _ := os.ReadFile(filepath.Join(store, FileName)); !bytes.Equal(data, Render(newVersion)) {
		t.Error("the link's target was not written")
	}
	if entries, _ := os.ReadDir(store); len(entries) != 1 {
		t.Errorf("temporary files left: %v", entries)
	}
}

func TestReplaceFileCleansUp(t *testing.T) {
	dir := t.TempDir()
	taken := filepath.Join(dir, "taken")
	if err := os.Mkdir(taken, dirMode); err != nil {
		t.Fatal(err)
	}
	if err := replaceFile(taken, nil); err == nil {
		t.Error("replaceFile() over a directory succeeded")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("temporary files left: %v", entries)
	}
}

// add records dir with an install that writes nothing.
func add(t *testing.T, r Registry, dir string) {
	t.Helper()
	if err := r.Add(dir, func() error { return nil }); err != nil {
		t.Error(err)
	}
}

// installed records a copy holding data and returns the registry and the file.
func installed(t *testing.T, data []byte) (Registry, string) {
	t.Helper()
	dir := t.TempDir()
	r := Registry{Path: filepath.Join(t.TempDir(), "state", "skills.json")}
	if data != nil {
		put(t, dir, data)
	}
	add(t, r, dir)
	return r, filepath.Join(dir, FileName)
}

func TestRefresh(t *testing.T) {
	// Another build of the same unversioned rung carries other text under the same version.
	otherBuild := stamp("---\nname: rung\n---\nolder text\n", newVersion)
	edited := append(Render(oldVersion), "note\n"...)
	tests := []struct {
		name    string
		before  []byte
		notices int
		wantErr error
		written bool
	}{
		{name: "older version", before: Render(oldVersion), notices: 1, written: true},
		{name: "same version, other text", before: otherBuild, notices: 1, written: true},
		{name: "same", before: Render(newVersion)},
		{name: "unstamped", before: []byte(foreign)},
		{name: "removed"},
		{name: "edited", before: edited, notices: 1, wantErr: ErrEdited},
		{name: "edited, same version", before: append(Render(newVersion), "note\n"...)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, path := installed(t, tt.before)
			notices, err := r.Refresh(newVersion)
			if err != nil || len(notices) != tt.notices {
				t.Fatalf("Refresh() = %v, %v", notices, err)
			}
			if tt.notices > 0 && (notices[0].Path != path || !errors.Is(notices[0].Err, tt.wantErr)) {
				t.Errorf("notice = %+v, want error %v", notices[0], tt.wantErr)
			}
			want := tt.before
			if tt.written {
				want = Render(newVersion)
			}
			if after, _ := os.ReadFile(path); !bytes.Equal(after, want) {
				t.Errorf("file holds %d bytes, want %d", len(after), len(want))
			}
			if again, err := r.Refresh(newVersion); err != nil || len(again) != 0 {
				t.Errorf("second Refresh() = %v, %v", again, err)
			}
		})
	}
}

func TestRegistryAdd(t *testing.T) {
	r := Registry{Path: filepath.Join(t.TempDir(), "skills.json")}
	if empty, err := r.Empty(); err != nil || !empty {
		t.Errorf("Empty() = %v, %v", empty, err)
	}
	for _, dir := range []string{"a", "b", "a"} {
		add(t, r, dir)
	}
	records, err := r.load()
	if want := []record{{Dir: "a"}, {Dir: "b"}}; err != nil || !slices.Equal(records, want) {
		t.Errorf("records = %v, %v", records, err)
	}
	if empty, err := r.Empty(); err != nil || empty {
		t.Errorf("Empty() = %v, %v", empty, err)
	}
}

func TestRegistryConcurrentAdds(t *testing.T) {
	const installs = 25
	r := Registry{Path: filepath.Join(t.TempDir(), "state", "skills.json"), Wait: time.Minute}
	var wg sync.WaitGroup
	for i := range installs {
		wg.Go(func() { add(t, r, strconv.Itoa(i)) })
	}
	wg.Wait()
	records, err := r.load()
	if err != nil || len(records) != installs {
		t.Errorf("%d of %d installs recorded, %v", len(records), installs, err)
	}
}

func TestRegistryAddRunsNothingItCannotRecord(t *testing.T) {
	path := filepath.Join(t.TempDir(), "skills.json")
	if err := os.WriteFile(path, []byte("not json"), fileMode); err != nil {
		t.Fatal(err)
	}
	ran := false
	err := Registry{Path: path}.Add("x", func() error { ran = true; return nil })
	if ran || err == nil || !strings.Contains(err.Error(), path+" is not valid, delete it") {
		t.Errorf("Add() ran the install = %v, %v", ran, err)
	}

	r := Registry{Path: filepath.Join(t.TempDir(), "skills.json")}
	failed := errors.New("install failed")
	if err := r.Add("x", func() error { return failed }); !errors.Is(err, failed) {
		t.Errorf("Add() error = %v", err)
	}
	if empty, err := r.Empty(); err != nil || !empty {
		t.Errorf("a failed install was recorded: %v, %v", empty, err)
	}
}

// holdLockOf makes TestHoldLock take the lock of the registry it names and keep it until the process is killed.
const holdLockOf = "RUNG_TEST_HOLD_LOCK_OF"

// TestHoldLock is not a test: it is the other rung of TestLock, run as a process of its own.
func TestHoldLock(t *testing.T) {
	path := os.Getenv(holdLockOf)
	if path == "" {
		t.Skip("run by TestLock")
	}
	t.Fatal(Registry{Path: path}.Add("holder", func() error {
		fmt.Println("locked")
		time.Sleep(time.Minute)
		return errors.New("never killed")
	}))
}

// holder starts a process that holds the lock of the registry at path, and returns once it does.
func holder(t *testing.T, path string) *os.Process {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestHoldLock$")
	cmd.Env = append(os.Environ(), holdLockOf+"="+path)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	if line, err := bufio.NewReader(out).ReadString('\n'); line != "locked\n" {
		t.Fatalf("holder said %q, %v", line, err)
	}
	return cmd.Process
}

func TestLock(t *testing.T) {
	r, path := installed(t, Render(oldVersion))
	other := holder(t, r.Path)
	noInstall := func() error { t.Error("installed without the lock"); return nil }

	if notices, err := r.Refresh(newVersion); !errors.Is(err, ErrLocked) || len(notices) != 0 {
		t.Errorf("Refresh() without waiting = %v, %v", notices, err)
	}
	r.Wait = 100 * time.Millisecond
	start := time.Now()
	err := r.Add("x", noInstall)
	if !errors.Is(err, ErrLocked) || !strings.Contains(err.Error(), r.Path+lockSuffix) {
		t.Errorf("Add() error = %v", err)
	}
	if waited := time.Since(start); waited < r.Wait {
		t.Errorf("Add() waited %v of %v", waited, r.Wait)
	}
	if data, _ := os.ReadFile(path); !bytes.Equal(data, Render(oldVersion)) {
		t.Error("a copy was rewritten without the lock")
	}

	// A holder that dies, without releasing anything itself, blocks nobody: its lock file stays and is taken over.
	if err := other.Kill(); err != nil {
		t.Fatal(err)
	}
	r.Wait = time.Minute
	add(t, r, "x")
	if _, err := os.Stat(r.Path + lockSuffix); err != nil {
		t.Errorf("lock file: %v", err)
	}
}

func TestLockTakesOverALeftoverFile(t *testing.T) {
	r := Registry{Path: filepath.Join(t.TempDir(), "skills.json")}
	lock := r.Path + lockSuffix
	if err := os.WriteFile(lock, []byte("999999999\n"), fileMode); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(lock, old, old); err != nil {
		t.Fatal(err)
	}
	add(t, r, "x")
}

func TestRefreshNeverInstalled(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	notices, err := Registry{Path: filepath.Join(dir, "skills.json")}.Refresh(newVersion)
	if _, stat := os.Stat(dir); err != nil || len(notices) != 0 || !os.IsNotExist(stat) {
		t.Errorf("Refresh() = %v, %v; directory: %v", notices, err, stat)
	}
}

func TestRegistryErrors(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("not json"), fileMode); err != nil {
		t.Fatal(err)
	}
	for name, path := range map[string]string{
		"a directory": t.TempDir(), "not json": file, "under a file": filepath.Join(file, "skills.json"),
	} {
		t.Run(name, func(t *testing.T) {
			r := Registry{Path: path}
			if err := r.Add("x", func() error { return nil }); err == nil {
				t.Error("Add() succeeded")
			}
			if _, err := r.Refresh(newVersion); err == nil {
				t.Error("Refresh() succeeded")
			}
		})
	}
	blocked := Registry{Path: filepath.Join(readOnly(t), "skills.json")}
	if err := blocked.Add("x", func() error { return nil }); err == nil {
		t.Error("Add() in a read-only directory succeeded")
	}
}

func TestRefreshFailures(t *testing.T) {
	r, path := installed(t, nil)
	if err := os.Mkdir(path, dirMode); err != nil {
		t.Fatal(err)
	}
	notices, err := r.Refresh(newVersion)
	if err != nil || len(notices) != 1 || notices[0].Err == nil {
		t.Errorf("unreadable copy: %v, %v", notices, err)
	}

	r, path = installed(t, Render(oldVersion))
	dir := filepath.Dir(path)
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	notices, err = r.Refresh(newVersion)
	if err != nil || len(notices) != 1 || !errors.Is(notices[0].Err, os.ErrPermission) {
		t.Errorf("unwritable copy: %v, %v", notices, err)
	}
	if again, err := r.Refresh(newVersion); err != nil || len(again) != 0 {
		t.Errorf("unwritable copy reported twice: %v, %v", again, err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if fixed, err := r.Refresh(newVersion); err != nil || len(fixed) != 1 || fixed[0].Err != nil {
		t.Errorf("copy made writable: %v, %v", fixed, err)
	}
}
