// Package target decides which agent tool a selection is for, so that its model-family mapping (the rules'
// targets section) applies. The first of these wins: the --target flag, the RUNG_TARGET environment variable, then
// detection of the running tool (CLAUDECODE=1 is claude, a set COPILOT_AGENT_SESSION_ID is copilot). Without any of
// them there is no target, and nothing is mapped.
package target

import (
	"github.com/duplicateguid/rung/projects/rung/internal/env"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

// The targets detection finds. They are also the audit sources' names.
const (
	Claude  = "claude"
	Copilot = "copilot"
)

// FlagPath is how an unknown --target value is reported.
const FlagPath = "--target"

// claudeCodeOn is the value Claude Code sets CLAUDECODE to.
const claudeCodeOn = "1"

// Source is where a target came from.
type Source string

// Source values.
const (
	FromFlag     Source = "flag"
	FromEnv      Source = "env"
	FromDetected Source = "detected"
	FromNone     Source = "none"
)

// Resolution is the target in effect: a target name, or "" for none, and where it came from.
type Resolution struct {
	Name   string
	Source Source
}

// Resolve picks the target. flag is the --target value, nil when the flag was not given. An explicit target, from
// the flag or RUNG_TARGET, must be one the rules define; an empty one means no target. A detected target the rules
// do not define is no target, so a rules file without it still works inside that tool. lookup is env.OS when nil.
func Resolve(flag *string, lookup env.Lookup, r *rules.Rules) (Resolution, error) {
	lookup = env.Or(lookup)
	if flag != nil {
		return explicit(*flag, FromFlag, FlagPath, r)
	}
	if name, ok := lookup(env.Target); ok {
		return explicit(name, FromEnv, env.Target, r)
	}
	if name := detect(lookup); name != "" {
		if _, ok := r.Target(name); ok {
			return Resolution{Name: name, Source: FromDetected}, nil
		}
	}
	return Resolution{Source: FromNone}, nil
}

// explicit checks a target that was asked for by name, reporting an unknown one at path.
func explicit(name string, source Source, path string, r *rules.Rules) (Resolution, error) {
	if name == "" {
		return Resolution{Source: source}, nil
	}
	if _, ok := r.Target(name); !ok {
		return Resolution{}, r.UnknownTarget(path, name)
	}
	return Resolution{Name: name, Source: source}, nil
}

// detect names the agent tool rung runs inside, or "" when it is none it knows.
func detect(lookup env.Lookup) string {
	if v, _ := lookup(env.ClaudeCode); v == claudeCodeOn {
		return Claude
	}
	if v, _ := lookup(env.CopilotSession); v != "" {
		return Copilot
	}
	return ""
}
