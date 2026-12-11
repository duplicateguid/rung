package claude

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/duplicateguid/rung/projects/rung/internal/audit"
	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

// Spawn tool names. Task is the former name of the Agent tool.
const (
	toolAgent        = "Agent"
	toolTask         = "Task"
	toolStartSession = "mcp__ccd_session__start_session"
)

// isolationRemote is the Agent isolation mode that runs the agent in the cloud.
const isolationRemote = "remote"

// childSessionID finds the new session's id in a start_session result.
var childSessionID = regexp.MustCompile(`session_id: (` + desktopIDPrefix + `[A-Za-z0-9-]+)`)

// spawnInput holds the arguments of both spawn tools.
type spawnInput struct {
	SubagentType string `json:"subagent_type"`
	Model        string `json:"model"`
	Effort       string `json:"effort"`
	Description  string `json:"description"`
	Title        string `json:"title"`
	Prompt       string `json:"prompt"`
	Isolation    string `json:"isolation"`
}

// agentResult is the toolUseResult of an Agent call.
type agentResult struct {
	AgentID       string `json:"agentId"`
	ResolvedModel string `json:"resolvedModel"`
}

// toolOutcome is what came back for a tool call.
type toolOutcome struct {
	block contentBlock
	raw   json.RawMessage
}

// Spawns lists the coordinator's Agent and start_session calls in call order. Claude Code spawns are only read from
// the coordinator's own calls, so nothing is ever skipped.
func (r *Reader) Spawns(coord audit.Coordinator) ([]audit.SpawnRecord, []string, error) {
	ids, records, err := r.session(coord.ID)
	if err != nil {
		return nil, nil, err
	}
	agents, err := r.agentMetas(ids)
	if err != nil {
		return nil, nil, err
	}
	outcomes := toolOutcomes(records)
	var spawns []audit.SpawnRecord
	for _, c := range spawnCalls(records) {
		spawn, input := newSpawn(coord.ID, c.rec, c.block)
		outcome, answered := outcomes[spawn.ToolCallID]
		if c.block.Name == toolStartSession {
			if err := r.completeChild(&spawn, input, outcome, answered); err != nil {
				return nil, nil, err
			}
		} else {
			completeAgent(&spawn, input, outcome, agents[spawn.ToolCallID])
		}
		spawns = append(spawns, spawn)
	}
	return spawns, nil, nil
}

// spawnCall is a spawn tool_use block and the record holding it.
type spawnCall struct {
	rec   record
	block contentBlock
}

// spawnCalls lists the spawn calls in order, once each: a resumed transcript can repeat them.
func spawnCalls(records []record) []spawnCall {
	var calls []spawnCall
	seen := map[string]bool{}
	for _, rec := range records {
		if rec.Type != recordAssistant {
			continue
		}
		for _, block := range rec.Message.blocks() {
			if block.Type == blockToolUse && isSpawnTool(block.Name) && !seen[block.ID] {
				seen[block.ID] = true
				calls = append(calls, spawnCall{rec: rec, block: block})
			}
		}
	}
	return calls
}

func isSpawnTool(name string) bool {
	return name == toolAgent || name == toolTask || name == toolStartSession
}

func toolOutcomes(records []record) map[string]toolOutcome {
	outcomes := map[string]toolOutcome{}
	for _, rec := range records {
		if rec.Type != recordUser {
			continue
		}
		for _, block := range rec.Message.blocks() {
			if block.Type == blockToolResult {
				outcomes[block.ToolUseID] = toolOutcome{block: block, raw: rec.ToolUseResult}
			}
		}
	}
	return outcomes
}

// newSpawn fills what the call itself says.
func newSpawn(sessionID string, rec record, call contentBlock) (audit.SpawnRecord, spawnInput) {
	var input spawnInput
	// A mistyped argument leaves that field empty, which the audit reports as not passed.
	_ = json.Unmarshal(call.Input, &input)
	return audit.SpawnRecord{
		Source:            audit.SourceClaude,
		ToolCallID:        call.ID,
		ParentSessionID:   sessionID,
		SubagentType:      input.SubagentType,
		CreatedAt:         rec.Timestamp,
		PromptExcerpt:     audit.Excerpt(input.Prompt),
		ModelPassed:       input.Model,
		EffortPassed:      input.Effort,
		ExecutionLocation: model.LocationLocal,
		Discovery:         audit.DiscoveredEvents,
	}, input
}

// completeAgent adds what the result and the sub-agent's metadata say about an Agent call. An unanswered call is
// one still running.
func completeAgent(spawn *audit.SpawnRecord, input spawnInput, outcome toolOutcome, meta agentMeta) {
	spawn.Kind = audit.KindAgent
	spawn.SessionID = spawn.ToolCallID
	spawn.BlockID, spawn.BlockSource = blockID(input.Prompt, input.Description)
	if input.Isolation == isolationRemote {
		spawn.ExecutionLocation = model.LocationCloud
	}
	var result agentResult
	// A failed call's result is a plain string, which leaves result empty.
	_ = json.Unmarshal(outcome.raw, &result)
	spawn.AgentID, spawn.ResolvedModel = result.AgentID, result.ResolvedModel
	if spawn.AgentID == "" {
		spawn.AgentID = meta.agentID
	}
	if spawn.SubagentType == "" {
		spawn.SubagentType = meta.AgentType
	}
	// Failed means no agent started. One that ran and then errored is not failed: its calls still cost.
	spawn.Failed = outcome.block.IsError && spawn.AgentID == ""
}

// completeChild adds the child session a start_session call created.
func (r *Reader) completeChild(spawn *audit.SpawnRecord, input spawnInput, outcome toolOutcome, answered bool) error {
	spawn.Kind = audit.KindStartSession
	spawn.BlockID, spawn.BlockSource = blockID(input.Prompt, input.Title)
	if answered && !outcome.block.IsError {
		if m := childSessionID.FindStringSubmatch(resultText(outcome.block.Content)); m != nil {
			spawn.SessionID = m[1]
		}
	}
	if spawn.SessionID == "" {
		spawn.Failed = true
		return nil
	}
	meta, _, err := r.desktopSession(spawn.SessionID)
	if err != nil {
		return err
	}
	spawn.ResolvedModel, spawn.Archived = meta.Model, meta.IsArchived
	return nil
}

// resultText joins the text of a tool result, which is a string or an array of text blocks.
func resultText(content json.RawMessage) string {
	var text string
	if json.Unmarshal(content, &text) == nil {
		return text
	}
	var out strings.Builder
	for _, block := range (message{Content: content}).blocks() {
		if block.Type == blockText {
			out.WriteString(block.Text)
		}
	}
	return out.String()
}
