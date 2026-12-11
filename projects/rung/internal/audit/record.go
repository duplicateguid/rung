// Package audit compares what a coordinator actually spawned with what the selector expected. This file defines the
// records both session sources (Claude Code and GitHub Copilot) produce, so comparison, pricing and reporting are
// shared.
package audit

import (
	"slices"
	"time"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

// Source is the agent tool whose session logs a record came from.
type Source string

// Source values.
const (
	SourceClaude  Source = "claude"
	SourceCopilot Source = "copilot"
)

var sources = []Source{SourceClaude, SourceCopilot}

// EnumValues lists every Source.
func (Source) EnumValues() []string { return model.EnumStrings(sources) }

// Valid reports whether s is a known Source.
func (s Source) Valid() bool { return slices.Contains(sources, s) }

// SpawnKind is the tool call that started a spawn.
type SpawnKind string

// SpawnKind values.
const (
	// KindCreateSession, KindOpenPRSession and KindOpenIssueSession start a Copilot child session.
	KindCreateSession    SpawnKind = "create_session"
	KindOpenPRSession    SpawnKind = "open_pr_session"
	KindOpenIssueSession SpawnKind = "open_issue_session"
	// KindTask is a Copilot in-process task agent.
	KindTask SpawnKind = "task"
	// KindAgent is a Claude Code Agent tool sub-agent (in-process).
	KindAgent SpawnKind = "agent"
	// KindStartSession is a Claude desktop child session started with start_session.
	KindStartSession SpawnKind = "start_session"
	// KindSession is a child session found heuristically, without a spawn call.
	KindSession SpawnKind = "session"
)

var spawnKinds = []SpawnKind{
	KindCreateSession, KindOpenPRSession, KindOpenIssueSession, KindTask, KindAgent, KindStartSession, KindSession,
}

// EnumValues lists every SpawnKind.
func (SpawnKind) EnumValues() []string { return model.EnumStrings(spawnKinds) }

// Valid reports whether k is a known SpawnKind.
func (k SpawnKind) Valid() bool { return slices.Contains(spawnKinds, k) }

// Unit is the execution unit the spawn created: in-process agents are task agents, everything else is a child
// session.
func (k SpawnKind) Unit() model.Unit {
	switch k {
	case KindTask, KindAgent:
		return model.UnitTaskAgent
	case KindCreateSession, KindOpenPRSession, KindOpenIssueSession, KindStartSession, KindSession:
		return model.UnitChildSession
	}
	return model.UnitChildSession
}

// BlockSource is where a spawn's block id was read from.
type BlockSource string

// BlockSource values.
const (
	// BlockFromKickoff is a "Block: <id>" first line of the kickoff prompt.
	BlockFromKickoff BlockSource = "kickoff"
	// BlockFromLegacy is the older "You own block <id>" first line.
	BlockFromLegacy BlockSource = "legacy"
	// BlockFromName is a task agent's name argument.
	BlockFromName BlockSource = "name"
	// BlockFromDescription is the id prefix of a Claude Agent call's description.
	BlockFromDescription BlockSource = "description"
)

var blockSources = []BlockSource{BlockFromKickoff, BlockFromLegacy, BlockFromName, BlockFromDescription}

// EnumValues lists every BlockSource.
func (BlockSource) EnumValues() []string { return model.EnumStrings(blockSources) }

// Valid reports whether b is a known BlockSource.
func (b BlockSource) Valid() bool { return slices.Contains(blockSources, b) }

// Discovery is how a spawn was found.
type Discovery string

// Discovery values.
const (
	// DiscoveredEvents: from the coordinator's own spawn calls (events.jsonl or the Claude transcript).
	DiscoveredEvents Discovery = "events"
	// DiscoveredHeuristic: a session whose kickoff names a block, created after the coordinator.
	DiscoveredHeuristic Discovery = "heuristic"
)

var discoveries = []Discovery{DiscoveredEvents, DiscoveredHeuristic}

// EnumValues lists every Discovery.
func (Discovery) EnumValues() []string { return model.EnumStrings(discoveries) }

// Valid reports whether d is a known Discovery.
func (d Discovery) Valid() bool { return slices.Contains(discoveries, d) }

// SpawnFinding is a problem with how a spawn call was made.
type SpawnFinding string

// SpawnFinding values.
const (
	FindingModelNotPassed  SpawnFinding = "model_not_passed"
	FindingEffortNotPassed SpawnFinding = "effort_not_passed"
)

// SpawnRecord is one spawn made by a coordinator, normalised across sources.
type SpawnRecord struct {
	Source Source    `json:"source"`
	Kind   SpawnKind `json:"kind"`
	// SessionID identifies the spawned work: the child session id, or the tool call id for an in-process agent.
	// Empty when a child session failed to start.
	SessionID  string `json:"session_id,omitempty"`
	ToolCallID string `json:"tool_call_id,omitempty"`
	// ParentSessionID is the coordinator session that made the call.
	ParentSessionID string `json:"parent_session_id,omitempty"`
	// AgentID is a Claude sub-agent's id (its subagents/agent-<id>.jsonl transcript).
	AgentID      string      `json:"agent_id,omitempty"`
	SubagentType string      `json:"subagent_type,omitempty"`
	BlockID      string      `json:"block_id,omitempty"`
	BlockSource  BlockSource `json:"block_source,omitempty"`
	CreatedAt    time.Time   `json:"created_at,omitzero"`
	// PromptExcerpt is the start of the kickoff prompt.
	PromptExcerpt string `json:"prompt_excerpt,omitempty"`
	// ModelPassed and EffortPassed are what the spawn call passed, verbatim; empty when the call left them to the
	// default. EffortPassed stays a string because a source may record values outside model.Effort.
	ModelPassed  string `json:"model_passed,omitempty"`
	EffortPassed string `json:"effort_passed,omitempty"`
	// ResolvedModel is the model the tool reported actually running, when the source records it.
	ResolvedModel     string         `json:"resolved_model,omitempty"`
	ExecutionLocation model.Location `json:"execution_location,omitempty"`
	Archived          bool           `json:"archived"`
	// Failed is set when a child session's start call did not return a session id.
	Failed    bool           `json:"failed"`
	Discovery Discovery      `json:"discovery"`
	Findings  []SpawnFinding `json:"findings,omitempty"`
}

// LegacyFormat reports whether the kickoff used the older block line.
func (s SpawnRecord) LegacyFormat() bool { return s.BlockSource == BlockFromLegacy }

// Unit is the execution unit the spawn created.
func (s SpawnRecord) Unit() model.Unit { return s.Kind.Unit() }

// CallFindings lists what the spawn call left to the default: no model, no effort. A heuristically discovered
// spawn has no call to judge, so it has no findings.
func (s SpawnRecord) CallFindings() []SpawnFinding {
	if s.Discovery == DiscoveredHeuristic {
		return nil
	}
	var out []SpawnFinding
	if s.ModelPassed == "" {
		out = append(out, FindingModelNotPassed)
	}
	if s.EffortPassed == "" {
		out = append(out, FindingEffortNotPassed)
	}
	return out
}

// UsageRecord is one model call, normalised across sources.
type UsageRecord struct {
	Source    Source    `json:"source"`
	SessionID string    `json:"session_id,omitempty"`
	Timestamp time.Time `json:"timestamp,omitzero"`
	Model     string    `json:"model,omitempty"`
	// Effort is the reasoning effort the call ran at, verbatim; empty when the source did not record it. An
	// unrecorded effort is its own outcome (VerdictEffortNotRecorded), never a mismatch by itself.
	Effort string `json:"effort,omitempty"`
	// ParentToolCallID links the call to the spawn call of the in-process agent that made it.
	ParentToolCallID string `json:"parent_tool_call_id,omitempty"`
	// AgentID is the Claude sub-agent that made the call.
	AgentID string `json:"agent_id,omitempty"`
	// Subagent is set for calls made by an in-process agent rather than the session itself.
	Subagent bool `json:"subagent"`
	// Token counts. InputTokens includes cache reads; cache writes are counted separately (Claude Code reports them
	// split by cache lifetime). ThinkingTokens is a part of OutputTokens when the source reports it.
	InputTokens        int64 `json:"input_tokens"`
	CacheReadTokens    int64 `json:"cache_read_tokens"`
	CacheWrite5mTokens int64 `json:"cache_write_5m_tokens"`
	CacheWrite1hTokens int64 `json:"cache_write_1h_tokens"`
	OutputTokens       int64 `json:"output_tokens"`
	ThinkingTokens     int64 `json:"thinking_tokens"`
	// BilledUSD is the amount the source billed for the call; nil when it records no billing data.
	BilledUSD *float64 `json:"billed_usd,omitempty"`
	// Premium is the premium-request multiplier (Copilot); a separate unit, not dollars.
	Premium float64 `json:"premium"`
	// Calls is the number of model calls the record sums; 0 and 1 both mean one call. An aggregated record (more
	// than one call) has no per-call prompt length, so a long-prompt price tier cannot be applied to it.
	Calls int `json:"calls,omitempty"`
	// Speed is the call's speed setting, verbatim (Claude: "standard" or "fast"); empty when the source did not
	// record one, which prices the call at standard speed.
	Speed string `json:"speed,omitempty"`
	// InferenceGeo is where the call was served, verbatim (Claude: "global" or a region); empty when the source did
	// not record one, which prices the call without a regional multiplier.
	InferenceGeo string `json:"inference_geo,omitempty"`
}

// CallCount is the number of model calls the record stands for.
func (u UsageRecord) CallCount() int { return max(1, u.Calls) }

// Aggregated reports whether the record sums several calls.
func (u UsageRecord) Aggregated() bool { return u.Calls > 1 }

// PromptTokens is the call's prompt length: every input token, cache reads and cache writes included.
func (u UsageRecord) PromptTokens() int64 {
	return u.InputTokens + u.CacheWrite5mTokens + u.CacheWrite1hTokens
}

// EffortRecorded reports whether the source recorded the call's effort.
func (u UsageRecord) EffortRecorded() bool { return u.Effort != "" }

// Billed reports whether the call carries a billed amount.
func (u UsageRecord) Billed() bool { return u.BilledUSD != nil }

// Verdict is the outcome of checking a used (family, effort) pair against the selector's expectation.
type Verdict string

// Verdict values.
const (
	// VerdictOK: the pair is one the selector allows for the block.
	VerdictOK Verdict = "ok"
	// VerdictEffortNotRecorded: the family is allowed but the source did not record the effort, so the pair cannot
	// be checked. Reported apart from mismatches.
	VerdictEffortNotRecorded Verdict = "effort_not_recorded"
	// VerdictMismatch: the family, or the recorded effort, is not one the selector allows.
	VerdictMismatch Verdict = "mismatch"
)

var verdicts = []Verdict{VerdictOK, VerdictEffortNotRecorded, VerdictMismatch}

// EnumValues lists every Verdict.
func (Verdict) EnumValues() []string { return model.EnumStrings(verdicts) }

// Valid reports whether v is a known Verdict.
func (v Verdict) Valid() bool { return slices.Contains(verdicts, v) }

// Pair is a (model family, effort) combination. Family is a model.Family where the model id maps to one, else the
// model id itself; Effort is empty when unrecorded.
type Pair struct {
	Family string `json:"model_family"`
	Effort string `json:"effort,omitempty"`
}

// Classify checks a used pair against the expected pairs: ok when it is one of them; effort_not_recorded when the
// effort is missing but the family appears among them; mismatch otherwise.
func Classify(used Pair, expected []Pair) Verdict {
	if used.Effort == "" {
		if slices.ContainsFunc(expected, func(p Pair) bool { return p.Family == used.Family }) {
			return VerdictEffortNotRecorded
		}
		return VerdictMismatch
	}
	if slices.Contains(expected, used) {
		return VerdictOK
	}
	return VerdictMismatch
}
