package claude

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/duplicateguid/rung/projects/rung/internal/audit"
)

// ErrSessionNotFound reports a session id with no transcript under the projects directory.
var ErrSessionNotFound = errors.New("claude session not found")

// desktopIDPrefix starts the id the desktop app gives a session, as opposed to the id naming its transcript.
const desktopIDPrefix = "local_"

const (
	claudeDirName     = ".claude"
	projectsDirName   = "projects"
	desktopAppDirName = "Claude"
	sessionsDirName   = "claude-code-sessions"
	subagentsDirName  = "subagents"
	agentFilePrefix   = "agent-"
	transcriptExt     = ".jsonl"
	metaExt           = ".meta.json"
	anyEntry          = "*"
)

// sessionIDPattern rejects ids that would change the meaning of a path or glob pattern.
var sessionIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// Options locates the files the reader uses.
type Options struct {
	// ProjectsDir holds the transcripts, normally ~/.claude/projects.
	ProjectsDir string
	// SessionsDir holds the desktop app's session metadata, normally <user config dir>/Claude/claude-code-sessions.
	// Empty when there is no desktop app: child sessions then have no usage.
	SessionsDir string
}

// DefaultOptions returns the standard locations for the current user.
func DefaultOptions() (Options, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Options{}, fmt.Errorf("locate home directory: %w", err)
	}
	opts := Options{ProjectsDir: filepath.Join(home, claudeDirName, projectsDirName)}
	if config, err := os.UserConfigDir(); err == nil {
		opts.SessionsDir = filepath.Join(config, desktopAppDirName, sessionsDirName)
	}
	return opts, nil
}

// Reader reads Claude Code sessions. It implements audit.Reader.
type Reader struct {
	opts Options
}

var _ audit.Reader = (*Reader)(nil)

// New returns a reader over the given locations.
func New(opts Options) *Reader { return &Reader{opts: opts} }

// Coordinator looks up a session by its transcript id or its desktop id. The returned ID is the transcript id.
func (r *Reader) Coordinator(id string) (audit.Coordinator, error) {
	sessionID, records, err := r.session(id)
	if err != nil {
		return audit.Coordinator{}, err
	}
	coord := audit.Coordinator{ID: sessionID, Source: audit.SourceClaude}
	for _, rec := range records {
		if coord.CreatedAt.IsZero() {
			coord.CreatedAt = rec.Timestamp
		}
		if coord.Cwd == "" {
			coord.Cwd = rec.Cwd
		}
		if !coord.CreatedAt.IsZero() && coord.Cwd != "" {
			break
		}
	}
	return coord, nil
}

// session resolves an id and reads its transcript.
func (r *Reader) session(id string) (string, []record, error) {
	sessionID := id
	meta, ok, err := r.desktopSession(id)
	if err != nil {
		return "", nil, err
	}
	if ok && meta.CLISessionID != "" {
		sessionID = meta.CLISessionID
	}
	paths, err := r.transcripts(sessionID)
	if err != nil {
		return "", nil, err
	}
	if len(paths) == 0 {
		return "", nil, fmt.Errorf("%w: %q", ErrSessionNotFound, id)
	}
	records, err := readTranscripts(paths)
	return sessionID, records, err
}

// transcripts lists the transcript files of a session; a session moved between projects can have more than one.
func (r *Reader) transcripts(sessionID string) ([]string, error) {
	return r.projectFiles(sessionID, sessionID+transcriptExt)
}

// projectFiles globs <projects>/*/<elem...> after checking the session id.
func (r *Reader) projectFiles(sessionID string, elem ...string) ([]string, error) {
	if !sessionIDPattern.MatchString(sessionID) {
		return nil, fmt.Errorf("%w: invalid id %q", ErrSessionNotFound, sessionID)
	}
	parts := append([]string{r.opts.ProjectsDir, anyEntry}, elem...)
	paths, err := filepath.Glob(filepath.Join(parts...))
	if err != nil {
		return nil, fmt.Errorf("search projects directory: %w", err)
	}
	slices.Sort(paths)
	return paths, nil
}
