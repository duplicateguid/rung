package claude

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/duplicateguid/rung/projects/rung/internal/audit"
	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

// syntheticModel marks a message Claude Code wrote itself; no model call was made.
const syntheticModel = "<synthetic>"

// usage is the API usage of one message.
type usage struct {
	InputTokens         int64 `json:"input_tokens"`
	OutputTokens        int64 `json:"output_tokens"`
	CacheReadTokens     int64 `json:"cache_read_input_tokens"`
	CacheCreationTokens int64 `json:"cache_creation_input_tokens"`
	CacheCreation       *struct {
		Ephemeral5m int64 `json:"ephemeral_5m_input_tokens"`
		Ephemeral1h int64 `json:"ephemeral_1h_input_tokens"`
	} `json:"cache_creation"`
	OutputDetails struct {
		ThinkingTokens int64 `json:"thinking_tokens"`
	} `json:"output_tokens_details"`
	// Speed and InferenceGeo are read with rawString, so a change of their type does not lose the line.
	Speed        json.RawMessage `json:"speed"`
	InferenceGeo json.RawMessage `json:"inference_geo"`
}

// cacheWrites splits the cache writes by lifetime. Without the split they are counted as 5-minute writes, the API's
// default lifetime.
func (u usage) cacheWrites() (fiveMinute, oneHour int64) {
	if u.CacheCreation == nil {
		return u.CacheCreationTokens, 0
	}
	fiveMinute, oneHour = u.CacheCreation.Ephemeral5m, u.CacheCreation.Ephemeral1h
	if fiveMinute+oneHour == 0 {
		return u.CacheCreationTokens, 0
	}
	return fiveMinute, oneHour
}

// Usage returns the model calls of one spawn: a sub-agent's transcript, or a child session's transcript with its
// own sub-agents.
func (r *Reader) Usage(spawn audit.SpawnRecord) ([]audit.UsageRecord, audit.UsageOrigin, error) {
	var records []audit.UsageRecord
	var err error
	switch spawn.Kind {
	case audit.KindAgent:
		records, err = r.agentUsage(spawn)
	case audit.KindStartSession:
		records, err = r.childUsage(spawn.SessionID)
	case audit.KindCreateSession, audit.KindOpenPRSession, audit.KindOpenIssueSession, audit.KindTask,
		audit.KindSession:
		err = fmt.Errorf("not a Claude Code spawn kind: %q", spawn.Kind)
	}
	switch {
	case err != nil:
		return nil, "", err
	case len(records) > 0:
		return records, audit.UsageFromEvents, nil
	case spawn.ExecutionLocation == model.LocationCloud:
		return nil, audit.UsageCloud, nil
	}
	return nil, audit.UsageMissing, nil
}

// CoordinatorUsage returns the coordinator's own calls followed by its sub-agents' calls.
func (r *Reader) CoordinatorUsage(id string) ([]audit.UsageRecord, audit.UsageOrigin, error) {
	ids, records, err := r.session(id)
	if err != nil {
		return nil, "", err
	}
	out, err := r.sessionUsage(ids, id, records)
	if err != nil {
		return nil, "", err
	}
	if len(out) == 0 {
		return nil, audit.UsageMissing, nil
	}
	return out, audit.UsageFromEvents, nil
}

func (r *Reader) agentUsage(spawn audit.SpawnRecord) ([]audit.UsageRecord, error) {
	if spawn.AgentID == "" {
		return nil, nil
	}
	if !sessionIDPattern.MatchString(spawn.AgentID) {
		return nil, fmt.Errorf("invalid agent id %q", spawn.AgentID)
	}
	ids, err := r.transcriptIDs(spawn.ParentSessionID)
	if err != nil {
		return nil, err
	}
	paths, err := r.subagentFiles(ids, spawn.AgentID, transcriptExt)
	if err != nil {
		return nil, err
	}
	records, err := readTranscripts(paths)
	if err != nil {
		return nil, err
	}
	return usageRecords(records, audit.UsageRecord{
		SessionID: spawn.ParentSessionID, AgentID: spawn.AgentID, ParentToolCallID: spawn.ToolCallID, Subagent: true,
	}, map[string]bool{}), nil
}

// childUsage reads every transcript the desktop metadata names for the child. A child with no metadata or no
// transcript has no usage.
func (r *Reader) childUsage(childID string) ([]audit.UsageRecord, error) {
	ids, records, err := r.session(childID)
	if errors.Is(err, ErrSessionNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return r.sessionUsage(ids, childID, records)
}

// sessionUsage reads the calls of a session's transcripts and of their sub-agents, reporting them under reportAs.
// Each message counts once across all of them.
func (r *Reader) sessionUsage(ids []string, reportAs string, records []record) ([]audit.UsageRecord, error) {
	seen := map[string]bool{}
	out := usageRecords(records, audit.UsageRecord{SessionID: reportAs}, seen)
	metas, err := r.agentMetas(ids)
	if err != nil {
		return nil, err
	}
	calls := map[string]string{}
	for call, meta := range metas {
		calls[meta.agentID] = call
	}
	paths, err := r.subagentFiles(ids, anyEntry, transcriptExt)
	if err != nil {
		return nil, err
	}
	for _, path := range paths {
		got, err := readTranscript(path)
		if err != nil {
			return nil, err
		}
		id := agentID(path, transcriptExt)
		out = append(out, usageRecords(got, audit.UsageRecord{
			SessionID: reportAs, AgentID: id, ParentToolCallID: calls[id], Subagent: true,
		}, seen)...)
	}
	return out, nil
}

// usageRecords turns assistant records into one UsageRecord per message, filled in from the template. Claude Code
// writes a line per content block, each repeating the message's usage, and a forked or resumed transcript repeats
// earlier messages; seen carries the message ids already counted.
func usageRecords(records []record, template audit.UsageRecord, seen map[string]bool) []audit.UsageRecord {
	var out []audit.UsageRecord
	position := map[string]int{}
	for _, rec := range records {
		u := rec.Message.Usage
		if rec.Type != recordAssistant || u == nil || rec.Message.Model == syntheticModel {
			continue
		}
		key := rec.Message.ID
		if key == "" {
			key = rec.UUID
		}
		call := usageRecord(rec, *u, template)
		// A message with no id cannot be matched with any other, so it always counts.
		if key != "" {
			if i, ok := position[key]; ok {
				// A later line of the same message has its final counts; the call started at the first.
				call.Timestamp = out[i].Timestamp
				out[i] = call
				continue
			}
			if seen[key] {
				continue
			}
			seen[key], position[key] = true, len(out)
		}
		out = append(out, call)
	}
	return out
}

func usageRecord(rec record, u usage, call audit.UsageRecord) audit.UsageRecord {
	call.Source = audit.SourceClaude
	call.Timestamp = rec.Timestamp
	call.Model = rec.Message.Model
	call.Effort = effortOf(rec)
	call.InputTokens = u.InputTokens + u.CacheReadTokens
	call.CacheReadTokens = u.CacheReadTokens
	call.CacheWrite5mTokens, call.CacheWrite1hTokens = u.cacheWrites()
	call.OutputTokens = u.OutputTokens
	call.ThinkingTokens = u.OutputDetails.ThinkingTokens
	call.Speed, call.InferenceGeo = rawString(u.Speed), rawString(u.InferenceGeo)
	return call
}

// effortOf reads the effort a call ran at; empty when the transcript does not record it.
func effortOf(rec record) string {
	if effort := rawString(rec.Effort); effort != "" {
		return effort
	}
	return rawString(rec.PerTurnEffort)
}
