package copilot

import (
	"cmp"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/duplicateguid/rung/projects/rung/internal/audit"
	"github.com/duplicateguid/rung/projects/rung/internal/env"
)

// ErrSessionNotFound reports a coordinator that neither the session store nor the session-state directory knows.
var ErrSessionNotFound = fmt.Errorf("coordinator session not found: %w", fs.ErrNotExist)

// EnvCoordinator is the environment variable Copilot sets to the running session's id.
const EnvCoordinator = env.CopilotSession

const (
	homeDir      = ".copilot"
	stateDirName = "session-state"
	storeName    = "session-store.db"
)

// Options locates the Copilot data. An empty path means that source is not read.
type Options struct {
	StateDir  string
	StorePath string
}

// DefaultOptions is where Copilot keeps its data under the user's home directory.
func DefaultOptions() (Options, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Options{}, fmt.Errorf("locate Copilot data: %w", err)
	}
	base := filepath.Join(home, homeDir)
	return Options{StateDir: filepath.Join(base, stateDirName), StorePath: filepath.Join(base, storeName)}, nil
}

// Reader reads Copilot sessions. It caches the usage it reads and is not safe for concurrent use.
type Reader struct {
	stateDir string
	db       *sql.DB
	sessions map[string]sessionUsage
}

var _ audit.Reader = (*Reader)(nil)

// New returns a Reader. A missing session store is not an error. Close the Reader when done.
func New(options Options) (*Reader, error) {
	db, err := openStore(options.StorePath)
	if err != nil {
		return nil, err
	}
	return &Reader{stateDir: options.StateDir, db: db, sessions: map[string]sessionUsage{}}, nil
}

// Close releases the session store.
func (r *Reader) Close() error {
	if r.db == nil {
		return nil
	}
	return r.db.Close()
}

// storeCoordinator reads the coordinator from the store; found is false when the store does not list it.
func (r *Reader) storeCoordinator(id string) (meta sessionMeta, found bool, err error) {
	rows, err := query(r.db, querySession, scanSession, id)
	if err != nil || len(rows) == 0 {
		return sessionMeta{}, false, err
	}
	cwds, err := query(r.db, queryCwd, scanString, id)
	if err != nil {
		return sessionMeta{}, false, err
	}
	summaries, err := query(r.db, querySummary, scanString, id)
	if err != nil {
		return sessionMeta{}, false, err
	}
	meta = rows[0]
	if len(cwds) > 0 {
		meta.cwd = cwds[0]
	}
	if len(summaries) > 0 {
		meta.summary = summaries[0]
	}
	workspace := r.readWorkspace(id)
	meta.summary = cmp.Or(meta.summary, workspaceSummary(workspace))
	meta.cwd = cmp.Or(meta.cwd, workspace[keyCwd])
	meta.repository = cmp.Or(meta.repository, workspace[keyRepository])
	return meta, true, nil
}

// Coordinator looks the session up in the store, else in its session-state directory, as the store may be stale.
func (r *Reader) Coordinator(id string) (audit.Coordinator, error) {
	meta, found, err := r.storeCoordinator(id)
	if err != nil {
		return audit.Coordinator{}, err
	}
	if !found {
		meta, found = r.stateSession(id, r.readWorkspace(id))
	}
	if !found {
		return audit.Coordinator{}, fmt.Errorf("%w in the session store or the session-state directory (%s): %s",
			ErrSessionNotFound, cmp.Or(r.stateDir, "none"), id)
	}
	return audit.Coordinator{
		ID:         id,
		Source:     audit.SourceCopilot,
		CreatedAt:  parseTime(meta.createdAt),
		Cwd:        meta.cwd,
		Repository: meta.repository,
		Summary:    meta.summary,
	}, nil
}
