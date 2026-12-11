package cmd

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/duplicateguid/rung/projects/rung/internal/env"
)

const (
	// mechanicalBlock is a valid descriptor the built-in rules send to P1, on the mai family.
	mechanicalBlock = `{"id":"M1","work_kind":"mechanical_edit","writes_code":true,"needs_code_understanding":false,` +
		`"verifier":"lint_build","spec_precision":"exact","novelty":"pattern_exists","risk_domains":[],` +
		`"independent_seams":1,"est_context_tokens":10000,"depth":0,"attempt":0}`
	claudeTarget  = "claude"
	copilotTarget = "copilot"
	familyMAI     = "mai"
	familyHaiku   = "haiku"
	unknownName   = "cursor"
	sessionValue  = "00000000-0000-4000-8000-000000000000"
	dashes        = "--"
	flagTargetArg = dashes + flagTarget
	unknownTarget = "unknown target"
	claudeCodeOn  = "1"
	cmdSelect     = "select"
	cmdLadder     = "ladder"
	cmdPlan       = "plan"
	cmdTable      = "table"
	// builtInTargets is the completion of --target under the built-in rules.
	builtInTargets = "claude\ncopilot\n:4\n"
)

func TestSelectTarget(t *testing.T) {
	inClaude := map[string]string{env.ClaudeCode: claudeCodeOn}
	tests := []struct {
		name     string
		env      map[string]string
		args     []string
		family   string
		target   any
		selected any
	}{
		{"no target", nil, nil, familyMAI, nil, nil},
		{"flag", nil, []string{flagTargetArg, claudeTarget}, familyHaiku, claudeTarget, familyMAI},
		{"variable", map[string]string{env.Target: claudeTarget}, nil, familyHaiku, claudeTarget, familyMAI},
		{"claude code detected", inClaude, nil, familyHaiku, claudeTarget, familyMAI},
		{"copilot detected", map[string]string{env.CopilotSession: sessionValue}, nil, familyMAI, copilotTarget, nil},
		{"flag beats detection", inClaude, []string{flagTargetArg, copilotTarget}, familyMAI, copilotTarget, nil},
		{"empty flag turns detection off", inClaude, []string{flagTargetArg, ""}, familyMAI, nil, nil},
		{"empty variable turns detection off", map[string]string{env.Target: "", env.ClaudeCode: claudeCodeOn}, nil,
			familyMAI, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sandbox(t)
			got := runApp(&app{lookupEnv: env.Map(tt.env)}, mechanicalBlock, append([]string{cmdSelect}, tt.args...)...)
			assertResult(t, got, 0)
			resp := decode[map[string]any](t, got.out)
			if resp[keyModelFamily] != tt.family || resp["target"] != tt.target || resp[keySelectedFamily] != tt.selected {
				t.Errorf("response = %v", resp)
			}
		})
	}
}

func TestUnknownTarget(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		args []string
		want string
	}{
		{"select flag", nil, []string{cmdSelect, flagTargetArg, unknownName}, flagTargetArg + `: unknown target "cursor"`},
		{"select variable", map[string]string{env.Target: unknownName}, []string{cmdSelect},
			env.Target + ": " + unknownTarget},
		{cmdLadder, nil, []string{cmdLadder, flagTargetArg, unknownName}, unknownTarget},
		{cmdTable, nil, []string{cmdTable, dashes + flagFile, "x.json", flagTargetArg, unknownName}, unknownTarget},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sandbox(t)
			got := runApp(&app{lookupEnv: env.Map(tt.env)}, mechanicalBlock, tt.args...)
			assertResult(t, got, exitFailure, tt.want)
		})
	}
}

func TestLadderTarget(t *testing.T) {
	sandbox(t)
	got := runCLI("", cmdLadder, flagTargetArg, claudeTarget)
	assertResult(t, got, 0)
	if !strings.Contains(got.out, "| P1 | Mechanical | haiku (from mai) | low | P2L |") ||
		!strings.Contains(got.out, "| P4 | Reason | opus | high | human |") {
		t.Errorf("ladder = %q", got.out)
	}
	rows := decode[[]map[string]any](t, runCLI("", cmdLadder, flagTargetArg, claudeTarget, "--json").out)
	if rows[1][keyModelFamily] != familyHaiku || rows[1][keySelectedFamily] != familyMAI ||
		rows[0][keySelectedFamily] != nil {
		t.Errorf("--json rows = %v", rows[:2])
	}
	detected := runApp(&app{lookupEnv: env.Map(map[string]string{env.ClaudeCode: claudeCodeOn})}, "", cmdLadder)
	if detected.out != got.out {
		t.Errorf("detected ladder = %q", detected.out)
	}
}

// TestTargetGoldens prints the example plan for Claude Code, whose P1 block runs on haiku.
func TestTargetGoldens(t *testing.T) {
	sandbox(t)
	blocks := filepath.Join(goldenDir, "blocks-example.json")
	tests := []struct {
		golden string
		args   []string
	}{
		{"table-example-claude.md", []string{cmdTable}},
		{"plan-example-claude.md", []string{cmdPlan}},
		{"plan-example-claude.json", []string{cmdPlan, "--format", "json"}},
	}
	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			got := runCLI("", append(tt.args, dashes+flagFile, blocks, flagTargetArg, claudeTarget)...)
			assertResult(t, got, 0)
			if want := read(t, filepath.Join(goldenDir, tt.golden)); got.out != want {
				t.Errorf("%s = %q, want %q", tt.golden, got.out, want)
			}
		})
	}
}

func TestTargetCompletion(t *testing.T) {
	sandbox(t)
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"built-in targets", []string{cmdSelect, flagTargetArg, ""}, builtInTargets},
		{"targets of --rules", []string{cmdLadder, dashes + flagRules, "", flagTargetArg, ""}, builtInTargets},
		{"rules that do not load", []string{cmdPlan, dashes + flagRules, "nope.yaml", flagTargetArg, ""}, ":4\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := runCLI("", append([]string{"__complete"}, tt.args...)...)
			assertResult(t, got, 0)
			if !strings.HasPrefix(got.out, tt.want) {
				t.Errorf("completions = %q, want %q", got.out, tt.want)
			}
		})
	}
}

// TestStyledTableNotesMappedFamilies shows a mapped family in the terminal table as the markdown does.
func TestStyledTableNotesMappedFamilies(t *testing.T) {
	sandbox(t)
	blocks := filepath.Join(goldenDir, "blocks-example.json")
	tests := []struct {
		name string
		args []string
	}{
		{cmdLadder, []string{cmdLadder, flagTargetArg, claudeTarget}},
		{cmdTable, []string{cmdTable, dashes + flagFile, blocks, flagTargetArg, claudeTarget}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := runOnTerminal(true, tt.args...)
			assertResult(t, got, 0)
			if !strings.Contains(got.out, "haiku (from mai)") || strings.HasPrefix(got.out, "|") {
				t.Errorf("styled %s = %q", tt.name, got.out)
			}
		})
	}
	plain := runOnTerminal(true, cmdLadder)
	if strings.Contains(plain.out, "(from") {
		t.Errorf("styled ladder without a target = %q", plain.out)
	}
}

func TestWithMappedFamiliesRejectsNonRows(t *testing.T) {
	tests := []struct {
		name string
		rows any
	}{
		{"not a list", map[string]string{}},
		{"not encodable", []any{func() {}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := withMappedFamilies(tt.rows); err == nil {
				t.Error("withMappedFamilies() succeeded")
			}
		})
	}
}
