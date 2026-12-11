package copilot

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

const (
	fixtureDir  = "../../../testdata/copilot"
	coordID     = "coord-0000"
	child1      = "11111111-1111-1111-1111-111111111111"
	child2      = "22222222-2222-2222-2222-222222222222"
	agent3      = "33333333-3333-3333-3333-333333333333"
	storedOnly  = "stored-only"
	sonnetModel = "claude-sonnet-5.5"
	haikuModel  = "claude-haiku-5.5"
	opusModel   = "claude-opus-5.5"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func newStore(t *testing.T, statements ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), storeName)
	db, err := sql.Open(driverName, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func fixtureSQL(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(fixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func fixtureStore(t *testing.T) string {
	t.Helper()
	return newStore(t, fixtureSQL(t, "schema.sql"), fixtureSQL(t, "seed.sql"))
}

func newReader(t *testing.T, stateDir, storePath string) *Reader {
	t.Helper()
	reader, err := New(Options{StateDir: stateDir, StorePath: storePath})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	})
	return reader
}

func fixtureState() string { return filepath.Join(fixtureDir, "state") }
