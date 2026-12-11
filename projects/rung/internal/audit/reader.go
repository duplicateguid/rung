package audit

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

// Coordinator is the session whose spawns are audited.
type Coordinator struct {
	ID        string    `json:"id"`
	Source    Source    `json:"source"`
	CreatedAt time.Time `json:"created_at,omitzero"`
	// Cwd is the session's working directory, when the source records it.
	Cwd string `json:"cwd,omitempty"`
	// Repository is owner/name, when the source records it.
	Repository string `json:"repository,omitempty"`
	// Summary is the session's title or summary, when the source records one; the report is labelled with it.
	Summary string `json:"summary,omitempty"`
}

// UsageOrigin says where a session's or spawn's usage records came from.
type UsageOrigin string

// UsageOrigin values.
const (
	// UsageFromEvents: the session's own log (Copilot events.jsonl, or a Claude Code transcript).
	UsageFromEvents UsageOrigin = "events"
	// UsageFromStore: the Copilot session store, a fallback used only when the log has no usage.
	UsageFromStore UsageOrigin = "store"
	// UsageMissing: no usage found in any local source.
	UsageMissing UsageOrigin = "missing"
	// UsageCloud: no local usage because the spawn ran in the cloud.
	UsageCloud UsageOrigin = "cloud"
)

var usageOrigins = []UsageOrigin{UsageFromEvents, UsageFromStore, UsageMissing, UsageCloud}

// EnumValues lists every UsageOrigin.
func (UsageOrigin) EnumValues() []string { return model.EnumStrings(usageOrigins) }

// Valid reports whether o is a known UsageOrigin.
func (o UsageOrigin) Valid() bool { return slices.Contains(usageOrigins, o) }

// Reader is what one session source (Claude Code or GitHub Copilot) provides to the audit. The audit core never
// reads files itself; everything source-specific sits behind this interface.
//
// Join keys between spawns and usage, per source:
//
//   - Copilot child session (create_session, open_pr_session, open_issue_session): SpawnRecord.SessionID is the
//     child session id; its UsageRecords have SessionID = that child id.
//   - Copilot task agent (task): SpawnRecord.SessionID = ToolCallID = the task call id; its UsageRecords live in the
//     coordinator's log, with SessionID = the coordinator id and ParentToolCallID = the task call id.
//   - Claude Code sub-agent (Agent tool): SpawnRecord.SessionID = ToolCallID = the Agent tool_use id, and AgentID =
//     the toolUseResult agentId. Its UsageRecords come from subagents/agent-<AgentID>.jsonl under the coordinator's
//     session directory, with SessionID = the coordinator id, AgentID = the agent id, ParentToolCallID = the Agent
//     tool_use id and Subagent = true.
//   - Claude desktop child session (start_session): SpawnRecord.SessionID is the child session id from the tool
//     result; its UsageRecords have SessionID = that child id.
//
// In every case SpawnRecord.ParentSessionID is the coordinator id, so Usage needs no other argument.
type Reader interface {
	// Coordinator looks up the coordinator session by id.
	Coordinator(id string) (Coordinator, error)
	// Spawns lists the coordinator's spawns in call order. skipped lists sessions that looked like spawns (a block
	// kickoff created after the coordinator) but belong to another coordinator.
	Spawns(coord Coordinator) (spawns []SpawnRecord, skipped []string, err error)
	// Usage returns the calls a spawn made and where they came from. A spawn with no local usage reports
	// UsageMissing, or UsageCloud when it ran in the cloud; neither is an error.
	Usage(spawn SpawnRecord) ([]UsageRecord, UsageOrigin, error)
	// CoordinatorUsage returns the coordinator's own calls, its in-process agents' calls included (Subagent set).
	CoordinatorUsage(id string) ([]UsageRecord, UsageOrigin, error)
}

// PromptExcerptChars is how many characters of a kickoff prompt a SpawnRecord keeps.
const PromptExcerptChars = 2000

// Excerpt returns the first PromptExcerptChars characters (runes) of a prompt.
func Excerpt(prompt string) string {
	runes := []rune(prompt)
	if len(runes) <= PromptExcerptChars {
		return prompt
	}
	return string(runes[:PromptExcerptChars])
}

// blockLine matches a kickoff's block line: "Block: <id>" or the legacy "You own block <id>" (also "You own the
// block" and "You own one block", any case).
var blockLine = regexp.MustCompile(
	`^\s*(?P<legacy>(?i:You own (?:one |the )?block)|Block)[:\s]+(?P<id>[A-Za-z0-9][A-Za-z0-9_.\-]*)`)

// blockIDTrail is punctuation trimmed from the end of a block id ("Block: B2." names B2).
const blockIDTrail = ".-_"

const legacyGroup, idGroup = "legacy", "id"

// ParseKickoff reads the block id from the first non-empty line of a kickoff prompt. source is BlockFromKickoff
// for "Block <id>" and BlockFromLegacy for the older form; ok is false when that line names no block.
func ParseKickoff(prompt string) (blockID string, source BlockSource, ok bool) {
	for line := range strings.Lines(prompt) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		m := blockLine.FindStringSubmatch(line)
		if m == nil {
			return "", "", false
		}
		id := strings.TrimRight(m[blockLine.SubexpIndex(idGroup)], blockIDTrail)
		if m[blockLine.SubexpIndex(legacyGroup)] == "Block" {
			return id, BlockFromKickoff, true
		}
		return id, BlockFromLegacy, true
	}
	return "", "", false
}
