// Package env names every environment variable rung reads, and the lookup that reads them, which tests replace.
package env

import "os"

// The environment variables rung reads.
const (
	// Target names the agent tool whose model-family mapping applies, when --target is not given. Set but empty, it
	// turns the mapping off.
	Target = "RUNG_TARGET"
	// ClaudeCode is set to 1 in a Claude Code session.
	ClaudeCode = "CLAUDECODE"
	// CopilotSession is set by GitHub Copilot to the running session's id.
	CopilotSession = "COPILOT_AGENT_SESSION_ID"
	// ClaudeConfigDir moves Claude Code's user directory, ~/.claude.
	ClaudeConfigDir = "CLAUDE_CONFIG_DIR"
	// CopilotHome moves GitHub Copilot's user directory, ~/.copilot.
	CopilotHome = "COPILOT_HOME"
	// NoSkillRefresh set to 1 stops rung from rewriting the skill copies it installed when it starts.
	NoSkillRefresh = "RUNG_NO_SKILL_REFRESH"
)

// Lookup reads one environment variable; ok is false when it is not set.
type Lookup func(name string) (value string, ok bool)

// OS is the process environment.
var OS Lookup = os.LookupEnv

// Or is lookup, or OS when lookup is nil.
func Or(lookup Lookup) Lookup {
	if lookup == nil {
		return OS
	}
	return lookup
}

// Map is an environment of fixed values, for tests.
func Map(values map[string]string) Lookup {
	return func(name string) (string, bool) {
		v, ok := values[name]
		return v, ok
	}
}
