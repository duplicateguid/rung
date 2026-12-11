package copilot

import (
	"regexp"

	"github.com/duplicateguid/rung/projects/rung/internal/audit"
	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

const (
	eventStart    = "tool.execution_start"
	eventComplete = "tool.execution_complete"
	toolArchive   = "archive_session"

	argPrompt   = "prompt"
	argEffort   = "reasoning_effort"
	argLocation = "execution_location"

	sessionGroup = `(?P<id>[0-9a-fA-F]{8}-[0-9a-fA-F-]{27})`
)

var (
	childID = regexp.MustCompile(`\bid:\s*` + sessionGroup)
	agentID = regexp.MustCompile(`\bagent_id:\s*` + sessionGroup)
)

var spawnTools = map[string]audit.SpawnKind{
	string(audit.KindCreateSession):    audit.KindCreateSession,
	string(audit.KindOpenPRSession):    audit.KindOpenPRSession,
	string(audit.KindOpenIssueSession): audit.KindOpenIssueSession,
	string(audit.KindTask):             audit.KindTask,
}

// spawnCall is a spawn tool's start event joined with its completion.
type spawnCall struct {
	kind      audit.SpawnKind
	startedAt string
	args      object
	complete  object
}

// callLog collects the spawn calls and archived children of a coordinator's log.
type callLog struct {
	order     []string
	calls     map[string]*spawnCall
	completes map[string]object
	archived  map[string]bool
}

func (l *callLog) start(event, data object) {
	callID, tool := str(data, keyToolCallID), str(data, "toolName")
	args := obj(data, keyArguments)
	kind, isSpawn := spawnTools[tool]
	switch {
	case isSpawn && callID != "":
		if l.calls[callID] == nil {
			l.order = append(l.order, callID)
		}
		l.calls[callID] = &spawnCall{kind: kind, startedAt: str(event, keyTimestamp), args: args}
	case tool == toolArchive:
		if id := firstStr(args, keyID, "session_id"); id != "" {
			l.archived[id] = true
		}
	}
}

func (l *callLog) add(event object) {
	data := obj(event, keyData)
	switch str(event, keyType) {
	case eventStart:
		l.start(event, data)
	case eventComplete:
		if callID := str(data, keyToolCallID); callID != "" {
			l.completes[callID] = data
		}
	}
}

// kickoffArgs returns the prompt, model and effort passed to a spawn call; session tools nest them under kickoff.
func (c *spawnCall) kickoffArgs() (prompt, modelID, effort string) {
	args := c.args
	if c.kind != audit.KindTask {
		args = obj(args, "kickoff")
	}
	return str(args, argPrompt), str(args, keyModel), str(args, argEffort)
}

// location is the execution location the call passed; task agents always run in-process.
func (c *spawnCall) location() model.Location {
	if c.kind != audit.KindTask && model.Location(str(c.args, argLocation)) == model.LocationCloud {
		return model.LocationCloud
	}
	return model.LocationLocal
}

// resultID is the child session id, or the agent id of a task, reported by a successful completion.
func (c *spawnCall) resultID() string {
	if success, ok := c.complete["success"].(bool); c.complete == nil || (ok && !success) {
		return ""
	}
	pattern := childID
	if c.kind == audit.KindTask {
		pattern = agentID
	}
	match := pattern.FindStringSubmatch(str(obj(c.complete, "result"), keyContent))
	if match == nil {
		return ""
	}
	return match[pattern.SubexpIndex(keyID)]
}

func (c *spawnCall) block(prompt string) (string, audit.BlockSource) {
	if id, source, ok := audit.ParseKickoff(prompt); ok {
		return id, source
	}
	if name := str(c.args, keyName); c.kind == audit.KindTask && name != "" {
		return name, audit.BlockFromName
	}
	return "", ""
}

func (c *spawnCall) record(callID, coordinatorID string) audit.SpawnRecord {
	prompt, modelID, effort := c.kickoffArgs()
	blockID, blockSource := c.block(prompt)
	record := audit.SpawnRecord{
		Source:            audit.SourceCopilot,
		Kind:              c.kind,
		ToolCallID:        callID,
		ParentSessionID:   coordinatorID,
		BlockID:           blockID,
		BlockSource:       blockSource,
		CreatedAt:         parseTime(c.startedAt),
		PromptExcerpt:     audit.Excerpt(prompt),
		ModelPassed:       modelID,
		EffortPassed:      effort,
		ExecutionLocation: c.location(),
		Discovery:         audit.DiscoveredEvents,
	}
	result := c.resultID()
	if c.kind == audit.KindTask {
		record.SessionID, record.AgentID, record.SubagentType = callID, result, str(c.args, "agent_type")
	} else {
		record.SessionID, record.Failed = result, result == ""
	}
	record.Findings = record.CallFindings()
	return record
}

// eventSpawns lists the spawn calls of the coordinator's log that name a block, in call order.
func (r *Reader) eventSpawns(coordinatorID string) ([]audit.SpawnRecord, error) {
	log := &callLog{calls: map[string]*spawnCall{}, completes: map[string]object{}, archived: map[string]bool{}}
	err := scanEvents(r.sessionPath(coordinatorID, eventsFile), func(event object) bool {
		log.add(event)
		return true
	})
	if err != nil {
		return nil, err
	}
	var spawns []audit.SpawnRecord
	for _, callID := range log.order {
		call := log.calls[callID]
		call.complete = log.completes[callID]
		record := call.record(callID, coordinatorID)
		if record.BlockID == "" {
			continue
		}
		// A task is archived under either its call id or its agent id; no empty id is ever recorded as archived.
		record.Archived = log.archived[record.SessionID] || log.archived[record.AgentID]
		spawns = append(spawns, record)
	}
	return spawns, nil
}
