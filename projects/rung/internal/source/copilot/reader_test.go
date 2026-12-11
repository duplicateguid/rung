package copilot

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/duplicateguid/rung/projects/rung/internal/audit"
)

func at(minute int) time.Time { return time.Date(2026, 1, 15, 10, minute, 0, 0, time.UTC) }

func TestCoordinator(t *testing.T) {
	full := audit.Coordinator{
		ID: coordID, Source: audit.SourceCopilot, CreatedAt: at(0), Cwd: "/work/app", Repository: "example/app",
	}
	titled := func(summary string) audit.Coordinator {
		c := full
		c.Summary = summary
		return c
	}
	named := t.TempDir()
	writeFile(t, filepath.Join(named, coordID, "workspace.yaml"),
		"repository: example/app\ncwd: /work/app\ncreated_at: 2026-01-15T10:00:00Z\nname: Named session\n")
	logOnly := t.TempDir()
	writeFile(t, filepath.Join(logOnly, coordID, eventsFile),
		`{"type":"session.start","data":{"context":{"repository":"example/app","cwd":"/work/app"}},`+
			`"timestamp":"2026-01-15T10:00:00Z"}`)
	tests := []struct {
		name, state, store, id string
		want                   audit.Coordinator
		wantErr                error
	}{
		{name: "store", store: fixtureStore(t), id: coordID, want: titled("Plan the story")},
		{name: "workspace name", state: named, id: coordID, want: titled("Named session")},
		{name: "state directory", state: fixtureState(), id: coordID, want: titled("Fix: the thing")},
		{name: "events log only", state: logOnly, id: coordID, want: full},
		{name: "unknown", state: fixtureState(), store: fixtureStore(t), id: "nope", wantErr: ErrSessionNotFound},
		{name: "no sources", id: coordID, wantErr: ErrSessionNotFound},
		{name: "empty id", state: fixtureState(), wantErr: ErrSessionNotFound},
		{
			name: "old store without cwd",
			store: newStore(t, "CREATE TABLE sessions (id TEXT, repository TEXT, created_at TEXT)",
				"INSERT INTO sessions VALUES ('coord-0000', 'example/app', '2026-01-15 10:00:00')"),
			id:   coordID,
			want: audit.Coordinator{ID: coordID, Source: audit.SourceCopilot, CreatedAt: at(0), Repository: "example/app"},
		},
		{
			name:  "store with nulls filled from the workspace",
			state: fixtureState(),
			store: newStore(t, fixtureSQL(t, "schema.sql"),
				"INSERT INTO sessions (id, created_at) VALUES ('coord-0000', '2026-01-15 10:00:00')"),
			id:   coordID,
			want: titled("Fix: the thing"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := newReader(t, tt.state, tt.store).Coordinator(tt.id)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestStoreIsReadOnly(t *testing.T) {
	reader := newReader(t, "", fixtureStore(t))
	if _, err := reader.db.Exec("CREATE TABLE x (a)"); err == nil {
		t.Fatal("the store accepted a write")
	}
}

func TestStoreWaitsForLocks(t *testing.T) {
	var timeout int
	if err := newReader(t, "", fixtureStore(t)).db.QueryRow("PRAGMA busy_timeout").Scan(&timeout); err != nil {
		t.Fatal(err)
	}
	if timeout != 5000 {
		t.Errorf("busy_timeout = %d", timeout)
	}
}

func TestOpenStore(t *testing.T) {
	odd := filepath.Join(t.TempDir(), "a ? # %20")
	writeFile(t, filepath.Join(odd, "keep"), "")
	copied := filepath.Join(odd, storeName)
	data, err := os.ReadFile(fixtureStore(t))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, copied, string(data))
	for name, path := range map[string]string{
		"unset": "", "absent": filepath.Join(t.TempDir(), "absent.db"), "special characters": copied,
	} {
		t.Run(name, func(t *testing.T) {
			db, err := openStore(path)
			if err != nil {
				t.Fatal(err)
			}
			if (db != nil) != (path == copied) {
				t.Fatalf("db = %v", db)
			}
			if db == nil {
				return
			}
			defer func() { _ = db.Close() }()
			if err := db.Ping(); err != nil {
				t.Fatal(err)
			}
		})
	}
	if _, err := os.Stat(filepath.Join(odd, "absent.db")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a missing store must not be created: %v", err)
	}
}

func TestCorruptStoreIsAnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), storeName)
	writeFile(t, path, "this is not a database, but it is long enough to be read as a header of one........")
	reader := newReader(t, fixtureState(), path)
	coord := audit.Coordinator{ID: coordID}
	calls := map[string]func() error{
		"coordinator": func() error { _, err := reader.Coordinator(coordID); return err },
		"spawns":      func() error { _, _, err := reader.Spawns(coord); return err },
		"usage": func() error {
			_, _, err := reader.Usage(audit.SpawnRecord{Kind: audit.KindCreateSession, SessionID: storedOnly})
			return err
		},
		"task usage": func() error {
			_, _, err := reader.Usage(audit.SpawnRecord{Kind: audit.KindTask, ToolCallID: "t9", ParentSessionID: coordID})
			return err
		},
		"coordinator usage": func() error { _, _, err := reader.CoordinatorUsage("nope"); return err },
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			if call() == nil {
				t.Error("no error")
			}
		})
	}
}

func TestUnreadableLogIsAnError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads any file")
	}
	state := t.TempDir()
	path := filepath.Join(state, coordID, eventsFile)
	writeFile(t, path, "{}")
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	reader := newReader(t, state, "")
	if _, _, err := reader.Spawns(audit.Coordinator{ID: coordID}); err == nil {
		t.Error("spawns: no error")
	}
	if _, _, err := reader.CoordinatorUsage(coordID); err == nil {
		t.Error("usage: no error")
	}
	task := audit.SpawnRecord{Kind: audit.KindTask, ToolCallID: "t1", ParentSessionID: coordID}
	if _, _, err := reader.Usage(task); err == nil {
		t.Error("task usage: no error")
	}
}

func TestDefaultOptions(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	got, err := DefaultOptions()
	if err != nil {
		t.Fatal(err)
	}
	want := Options{
		StateDir:  filepath.Join(home, ".copilot", "session-state"),
		StorePath: filepath.Join(home, ".copilot", "session-store.db"),
	}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	t.Setenv("HOME", "")
	if _, err := DefaultOptions(); err == nil {
		t.Error("no home directory: no error")
	}
}
