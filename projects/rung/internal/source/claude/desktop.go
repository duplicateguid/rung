package claude

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// desktopSession is the part of the desktop app's session metadata the reader uses.
type desktopSession struct {
	CLISessionID              string `json:"cliSessionId"`
	LastAssistantCLISessionID string `json:"lastAssistantCliSessionId"`
	Model                     string `json:"model"`
	IsArchived                bool   `json:"isArchived"`
	Title                     string `json:"title"`
}

// cliSessionIDs lists the transcript ids the metadata names, without duplicates.
func (d desktopSession) cliSessionIDs() []string {
	var ids []string
	if d.CLISessionID != "" {
		ids = append(ids, d.CLISessionID)
	}
	if last := d.LastAssistantCLISessionID; last != "" && last != d.CLISessionID {
		ids = append(ids, last)
	}
	return ids
}

// desktopSession reads the metadata of a desktop session id. ok is false for any other id, and when there is no
// metadata for it.
func (r *Reader) desktopSession(id string) (desktopSession, bool, error) {
	var meta desktopSession
	if r.opts.SessionsDir == "" || !strings.HasPrefix(id, desktopIDPrefix) || !sessionIDPattern.MatchString(id) {
		return meta, false, nil
	}
	paths, err := filepath.Glob(filepath.Join(r.opts.SessionsDir, anyEntry, anyEntry, id+".json"))
	if err != nil {
		return meta, false, fmt.Errorf("search desktop sessions: %w", err)
	}
	if len(paths) == 0 {
		return meta, false, nil
	}
	ok, err := readJSON(paths[0], &meta)
	return meta, ok, err
}

// readJSON decodes a JSON file into dst. A missing file is not an error: ok is false.
func readJSON(path string, dst any) (bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s: %w", filepath.Base(path), err)
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return false, fmt.Errorf("decode %s: %w", filepath.Base(path), err)
	}
	return true, nil
}
