package copilot

import (
	"cmp"
	"io"
	"strings"
)

// sessionMeta is what the session-state directory records about a session.
type sessionMeta struct {
	repository string
	cwd        string
	createdAt  string
	// summary is the session's title, when it records one.
	summary string
	// message is the first user message; hasMessage is false when the log holds none.
	message    string
	hasMessage bool
}

const (
	eventSessionStart = "session.start"
	eventUserMessage  = "user.message"
	yamlNull          = "null"
	yamlTilde         = "~"
	blockScalars      = "|>"
	quotes            = `'"`
)

func unquote(value string) string {
	if len(value) >= 2 && value[0] == value[len(value)-1] && strings.IndexByte(quotes, value[0]) >= 0 {
		return value[1 : len(value)-1]
	}
	return value
}

// workspaceField reads one "key: value" line of a workspace.yaml; ok is false for nested keys, comments, block
// scalars and nulls. A line parser is used because the values are not always valid YAML.
func workspaceField(line string) (key, value string, ok bool) {
	key, value, found := strings.Cut(line, ":")
	value = strings.TrimSpace(value)
	if !found || value == "" || strings.HasPrefix(key, "#") || strings.TrimLeft(key, " \t") != key {
		return "", "", false
	}
	if strings.IndexByte(blockScalars, value[0]) >= 0 || strings.EqualFold(value, yamlNull) || value == yamlTilde {
		return "", "", false
	}
	return strings.TrimSpace(key), unquote(value), true
}

// workspaceSummary is the title a workspace.yaml records: its summary, else its name.
func workspaceSummary(workspace map[string]string) string {
	return cmp.Or(workspace[keySummary], workspace[keyName])
}

// readWorkspace returns the top-level scalar keys of a session's workspace.yaml; empty when it cannot be read.
func (r *Reader) readWorkspace(sessionID string) map[string]string {
	fields := map[string]string{}
	file, err := openRegular(r.sessionPath(sessionID, workspaceFile))
	if err != nil || file == nil {
		return fields
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(file)
	if err != nil {
		return fields
	}
	for line := range strings.Lines(string(data)) {
		if key, value, ok := workspaceField(strings.TrimRight(line, "\r\n")); ok {
			fields[key] = value
		}
	}
	return fields
}

func (m *sessionMeta) absorb(event object) {
	data := obj(event, keyData)
	kind := str(event, keyType)
	if kind == eventSessionStart {
		context := obj(data, "context")
		m.repository = cmp.Or(m.repository, str(context, keyRepository))
		m.cwd = cmp.Or(m.cwd, str(context, keyCwd))
		m.createdAt = cmp.Or(m.createdAt, str(data, "startTime"))
	}
	m.createdAt = cmp.Or(m.createdAt, str(event, keyTimestamp))
	if kind == eventUserMessage {
		m.message, m.hasMessage = str(data, keyContent), true
	}
}

// logHead reads the start of a session's events.jsonl up to the first user message, so that scanning many sessions
// stays cheap. found is false when there is no readable log.
func (r *Reader) logHead(sessionID string) (head sessionMeta, found bool) {
	path := r.sessionPath(sessionID, eventsFile)
	file, err := openRegular(path)
	if err != nil || file == nil {
		return head, false
	}
	_ = file.Close()
	err = scanEvents(path, func(event object) bool {
		head.absorb(event)
		return !head.hasMessage
	})
	return head, err == nil
}

// stateSession merges a session's workspace.yaml with the head of its log; found is false when neither exists.
func (r *Reader) stateSession(sessionID string, workspace map[string]string) (sessionMeta, bool) {
	head, found := r.logHead(sessionID)
	if len(workspace) == 0 && !found {
		return sessionMeta{}, false
	}
	head.repository = cmp.Or(workspace[keyRepository], head.repository)
	head.cwd = cmp.Or(workspace[keyCwd], head.cwd)
	head.createdAt = cmp.Or(workspace[keyCreatedAt], head.createdAt)
	head.summary = workspaceSummary(workspace)
	return head, true
}
