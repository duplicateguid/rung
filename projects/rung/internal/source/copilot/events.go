package copilot

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Names of the session-state files and of the JSON fields read from events.
const (
	eventsFile    = "events.jsonl"
	workspaceFile = "workspace.yaml"

	keyType       = "type"
	keyData       = "data"
	keyID         = "id"
	keyTimestamp  = "timestamp"
	keyArguments  = "arguments"
	keyContent    = "content"
	keyName       = "name"
	keySummary    = "summary"
	keyRepository = "repository"
	keyCwd        = "cwd"
	keyCreatedAt  = "created_at"
	keyModel      = "model"
	keyToolCallID = "toolCallId"
)

// openRegular opens a regular file; a nil file and nil error mean there is none at that path.
func openRegular(path string) (*os.File, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !info.Mode().IsRegular()) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return os.Open(path)
}

// scanEvents calls fn for each event (a JSON object with a data object) of an events.jsonl until fn returns false.
// Lines that are not such an object are skipped, and a missing log has no events.
func scanEvents(path string, fn func(event object) bool) error {
	file, err := openRegular(path)
	if err != nil || file == nil {
		return err
	}
	defer func() { _ = file.Close() }()
	reader := bufio.NewReader(file)
	for {
		line, readErr := reader.ReadBytes('\n')
		var event object
		if json.Unmarshal(line, &event) == nil && obj(event, keyData) != nil && !fn(event) {
			return nil
		}
		if errors.Is(readErr, io.EOF) {
			return nil
		}
		if readErr != nil {
			return fmt.Errorf("read %s: %w", path, readErr)
		}
	}
}

// sessionPath is a file of one session's state directory; empty when there is no state directory or no id.
func (r *Reader) sessionPath(sessionID, file string) string {
	if r.stateDir == "" || sessionID == "" {
		return ""
	}
	return filepath.Join(r.stateDir, sessionID, file)
}

var timeLayouts = []string{
	time.RFC3339Nano,
	"2006-01-02 15:04:05.999999999Z07:00",
	"2006-01-02T15:04:05.999999999",
	"2006-01-02 15:04:05.999999999",
	time.DateOnly,
}

// parseTime reads a log or store timestamp, taking one without a zone as UTC; zero when it is not a timestamp.
func parseTime(text string) time.Time {
	for _, layout := range timeLayouts {
		if t, err := time.Parse(layout, text); err == nil {
			return t
		}
	}
	return time.Time{}
}
