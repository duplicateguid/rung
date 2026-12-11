package claude

import (
	"cmp"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"github.com/duplicateguid/rung/projects/rung/internal/audit"
)

// ErrSessionNotFound reports a session id with no transcript under the projects directory.
var ErrSessionNotFound = fmt.Errorf("claude session not found: %w", fs.ErrNotExist)

// desktopIDPrefix starts the id the desktop app gives a session, as opposed to the id naming its transcript.
const desktopIDPrefix = "local_"

const (
	claudeDirName     = ".claude"
	projectsDirName   = "projects"
	desktopAppDirName = "Claude"
	sessionsDirName   = "claude-code-sessions"
	subagentsDirName  = "subagents"
	workflowsDirName  = "workflows"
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

// Coordinator looks up a session by its transcript id or its desktop id. The returned ID is the one given: a desktop
// session can have more than one transcript, and only its desktop id leads to all of them.
func (r *Reader) Coordinator(id string) (audit.Coordinator, error) {
	_, records, err := r.session(id)
	if err != nil {
		return audit.Coordinator{}, err
	}
	meta, _, err := r.desktopSession(id)
	if err != nil {
		return audit.Coordinator{}, err
	}
	coord := audit.Coordinator{ID: id, Source: audit.SourceClaude, Summary: summary(meta, records)}
	var cwdAt time.Time
	// Records of several files are not in time order, so take the earliest of each.
	for _, rec := range records {
		if earlier(rec.Timestamp, coord.CreatedAt) {
			coord.CreatedAt = rec.Timestamp
		}
		if cwd := rawString(rec.Cwd); cwd != "" && (coord.Cwd == "" || earlier(rec.Timestamp, cwdAt)) {
			coord.Cwd, cwdAt = cwd, rec.Timestamp
		}
	}
	return coord, nil
}

// summary is the session's title: the desktop app's for a desktop id, else the last one its transcript records,
// preferring a given title to a generated one.
func summary(meta desktopSession, records []record) string {
	var custom, generated string
	for _, rec := range records {
		switch rec.Type {
		case recordCustomTitle:
			custom = cmp.Or(rawString(rec.CustomTitle), custom)
		case recordAITitle:
			generated = cmp.Or(rawString(rec.AITitle), generated)
		}
	}
	return cmp.Or(meta.Title, custom, generated)
}

// earlier reports whether t is a recorded time before current, or current is not recorded.
func earlier(t, current time.Time) bool {
	return !t.IsZero() && (current.IsZero() || t.Before(current))
}

// transcriptIDs resolves an id to the transcript ids it stands for: those the desktop metadata names for a desktop
// id, else the id itself.
func (r *Reader) transcriptIDs(id string) ([]string, error) {
	meta, _, err := r.desktopSession(id)
	if err != nil {
		return nil, err
	}
	if ids := meta.cliSessionIDs(); len(ids) > 0 {
		return ids, nil
	}
	return []string{id}, nil
}

// session resolves an id and reads its transcripts. It also returns the transcript ids, for their sub-agents.
func (r *Reader) session(id string) ([]string, []record, error) {
	ids, err := r.transcriptIDs(id)
	if err != nil {
		return nil, nil, err
	}
	var paths []string
	for _, sessionID := range ids {
		found, err := r.transcripts(sessionID)
		if err != nil {
			return nil, nil, err
		}
		paths = append(paths, found...)
	}
	if len(paths) == 0 {
		return nil, nil, fmt.Errorf("%w: %q", ErrSessionNotFound, id)
	}
	records, err := readTranscripts(paths)
	return ids, records, err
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
