package claude

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"
)

// Transcript record types the reader uses. Other records (request logs among them) repeat message content, so
// they are ignored.
const (
	recordUser      = "user"
	recordAssistant = "assistant"
)

// Content block types.
const (
	blockToolUse    = "tool_use"
	blockToolResult = "tool_result"
	blockText       = "text"
)

// record is one transcript line.
type record struct {
	Type      string    `json:"type"`
	UUID      string    `json:"uuid"`
	Timestamp time.Time `json:"timestamp"`
	// Cwd and the efforts are read with rawString, so a change of their type does not lose the line.
	Cwd           json.RawMessage `json:"cwd"`
	Effort        json.RawMessage `json:"effort"`
	PerTurnEffort json.RawMessage `json:"perTurnEffort"`
	Message       message         `json:"message"`
	// ToolUseResult is an object, an array or a string, depending on the tool.
	ToolUseResult json.RawMessage `json:"toolUseResult"`
}

type message struct {
	ID    string `json:"id"`
	Model string `json:"model"`
	// Content is a string or an array of blocks.
	Content json.RawMessage `json:"content"`
	Usage   *usage          `json:"usage"`
}

type contentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
	// ID, Name and Input belong to tool_use blocks.
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
	// ToolUseID, Content and IsError belong to tool_result blocks.
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	IsError   bool            `json:"is_error"`
}

// rawString returns a JSON string's value; empty for anything else.
func rawString(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return ""
	}
	return s
}

// blocks returns the message's content blocks; none when the content is plain text.
func (m message) blocks() []contentBlock {
	var blocks []contentBlock
	if json.Unmarshal(m.Content, &blocks) != nil {
		return nil
	}
	return blocks
}

// readTranscripts reads the user and assistant records of the files, in order.
func readTranscripts(paths []string) ([]record, error) {
	var records []record
	for _, path := range paths {
		got, err := readTranscript(path)
		if err != nil {
			return nil, err
		}
		records = append(records, got...)
	}
	return records, nil
}

func readTranscript(path string) ([]record, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open transcript: %w", err)
	}
	defer func() { _ = file.Close() }()
	records, err := decodeRecords(file)
	if err != nil {
		return nil, fmt.Errorf("read transcript: %w", err)
	}
	return records, nil
}

// decodeRecords parses JSON lines of any length. A line that does not parse is skipped: a live session's last line
// can be half written.
func decodeRecords(src io.Reader) ([]record, error) {
	var records []record
	reader := bufio.NewReader(src)
	for {
		line, err := reader.ReadBytes('\n')
		var rec record
		if json.Unmarshal(line, &rec) == nil && (rec.Type == recordUser || rec.Type == recordAssistant) {
			records = append(records, rec)
		}
		if errors.Is(err, io.EOF) {
			return records, nil
		}
		if err != nil {
			return nil, err
		}
	}
}
