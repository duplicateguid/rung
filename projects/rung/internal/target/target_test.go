package target

import (
	"errors"
	"strings"
	"testing"

	"github.com/duplicateguid/rung/projects/rung/internal/env"
	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

const (
	sessionID = "00000000-0000-4000-8000-000000000000"
	unknown   = "cursor"
	// resolveFormat reports a Resolve result.
	resolveFormat = "Resolve() = %+v, %v"
	caseFlag      = "flag"
	caseVariable  = "variable"
)

func builtIn(t *testing.T) *rules.Rules {
	t.Helper()
	r, err := rules.Load("")
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestResolve(t *testing.T) {
	inClaude := map[string]string{env.ClaudeCode: claudeCodeOn}
	tests := []struct {
		name string
		flag *string
		env  map[string]string
		want Resolution
	}{
		{"nothing", nil, nil, Resolution{Source: FromNone}},
		{caseFlag, model.Ptr(Copilot), inClaude, Resolution{Name: Copilot, Source: FromFlag}},
		{"empty flag turns detection off", model.Ptr(""), inClaude, Resolution{Source: FromFlag}},
		{"flag beats the variable", model.Ptr(Claude), map[string]string{env.Target: Copilot},
			Resolution{Name: Claude, Source: FromFlag}},
		{caseVariable, nil, map[string]string{env.Target: Copilot, env.ClaudeCode: claudeCodeOn},
			Resolution{Name: Copilot, Source: FromEnv}},
		{"empty variable turns detection off", nil, map[string]string{env.Target: "", env.ClaudeCode: claudeCodeOn},
			Resolution{Source: FromEnv}},
		{"claude code", nil, inClaude, Resolution{Name: Claude, Source: FromDetected}},
		{"claude code off", nil, map[string]string{env.ClaudeCode: "0"}, Resolution{Source: FromNone}},
		{"copilot", nil, map[string]string{env.CopilotSession: sessionID},
			Resolution{Name: Copilot, Source: FromDetected}},
		{"claude code before copilot", nil, map[string]string{env.ClaudeCode: claudeCodeOn, env.CopilotSession: sessionID},
			Resolution{Name: Claude, Source: FromDetected}},
		{"empty copilot session", nil, map[string]string{env.CopilotSession: ""}, Resolution{Source: FromNone}},
	}
	r := builtIn(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Resolve(tt.flag, env.Map(tt.env), r)
			if err != nil || got != tt.want {
				t.Errorf(resolveFormat+", want %+v", got, err, tt.want)
			}
		})
	}
}

func TestResolveUnknown(t *testing.T) {
	tests := []struct {
		name string
		flag *string
		env  map[string]string
		path string
	}{
		{caseFlag, model.Ptr(unknown), nil, FlagPath},
		{caseVariable, nil, map[string]string{env.Target: unknown}, env.Target},
	}
	r := builtIn(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Resolve(tt.flag, env.Map(tt.env), r)
			var invalid *model.ValidationError
			if !errors.As(err, &invalid) || invalid.Path != tt.path || !strings.Contains(err.Error(), unknown) {
				t.Errorf("Resolve() error = %v, want an unknown target at %s", err, tt.path)
			}
		})
	}
}

// TestDetectedButUndefined keeps a rules file without the detected target usable inside that tool.
func TestDetectedButUndefined(t *testing.T) {
	r := builtIn(t)
	r.Targets = nil
	got, err := Resolve(nil, env.Map(map[string]string{env.ClaudeCode: claudeCodeOn}), r)
	if err != nil || got != (Resolution{Source: FromNone}) {
		t.Errorf(resolveFormat, got, err)
	}
}

// TestResolveReadsTheProcessEnvironment covers the default lookup.
func TestResolveReadsTheProcessEnvironment(t *testing.T) {
	t.Setenv(env.Target, Copilot)
	got, err := Resolve(nil, nil, builtIn(t))
	if err != nil || got != (Resolution{Name: Copilot, Source: FromEnv}) {
		t.Errorf(resolveFormat, got, err)
	}
}
