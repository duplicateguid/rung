package rules

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

const (
	targetClaude  = "claude"
	targetCopilot = "copilot"
	targetCursor  = "cursor"
	targetX       = "x"
	badName       = "Claude"
	digitName     = "1x"
	familyGPT     = "gpt"
)

func TestDefaultTargets(t *testing.T) {
	r := mustLoad(t, "")
	if got := r.TargetNames(); !slices.Equal(got, []string{targetClaude, targetCopilot}) {
		t.Fatalf("TargetNames() = %v", got)
	}
	claude, ok := r.Target(targetClaude)
	if !ok {
		t.Fatal("no claude target")
	}
	copilot, _ := r.Target(targetCopilot)
	tests := []struct {
		name   string
		target Target
		from   model.Family
		want   model.Family
	}{
		{"claude maps mai", claude, model.FamilyMAI, model.FamilyHaiku},
		{"claude keeps sonnet", claude, model.FamilySonnet, model.FamilySonnet},
		{"copilot keeps mai", copilot, model.FamilyMAI, model.FamilyMAI},
		{"zero target keeps opus", Target{}, model.FamilyOpus, model.FamilyOpus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.target.Family(tt.from); got != tt.want {
				t.Errorf("Family(%s) = %s, want %s", tt.from, got, tt.want)
			}
		})
	}
	if _, ok := r.Target(targetCursor); ok {
		t.Error("an undefined target was found")
	}
}

func TestValidateTargets(t *testing.T) {
	tests := []struct {
		name    string
		targets map[string]Target
		want    string
	}{
		{"no targets", nil, ""},
		{"empty mapping", map[string]Target{"a-1": {}}, ""},
		{"upper case name", map[string]Target{badName: {}}, `rules.targets.Claude: target name "Claude" must match`},
		{"leading digit", map[string]Target{digitName: {}}, `rules.targets.1x: target name "1x" must match`},
		{"unknown source family", map[string]Target{targetX: {Families: map[model.Family]model.Family{
			familyGPT: model.FamilyHaiku,
		}}}, "rules.targets.x.families.gpt:"},
		{"family without limits", map[string]Target{targetX: {Families: map[model.Family]model.Family{
			model.FamilyMAI: familyGPT,
		}}}, `rules.targets.x.families.mai: "gpt" is not a key of rules.families`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := mustLoad(t, "")
			r.Targets = tt.targets
			err := r.Validate()
			if tt.want == "" {
				if err != nil {
					t.Fatalf("Validate() = %v", err)
				}
				return
			}
			var invalid *model.ValidationError
			if !errors.As(err, &invalid) || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Validate() = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestLoadTargetsSection(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    []string
		err     string
	}{
		{"replaces the section", "targets:\n  cursor:\n    families: {mai: sonnet}\n", []string{targetCursor}, ""},
		{"empty section", "targets: {}\n", []string{}, ""},
		{"unknown key", "targets:\n  cursor:\n    families: {}\n    model: x\n", nil,
			"rules.targets.cursor: unexpected field 'model'"},
		{"missing families", "targets:\n  cursor: {}\n", nil, "rules.targets.cursor: missing required key 'families'"},
		{"unknown family", "targets:\n  cursor:\n    families: {mai: gpt}\n", nil, `"gpt"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := Load(writeRules(t, tt.content))
			if tt.err != "" {
				if err == nil || !strings.Contains(err.Error(), tt.err) {
					t.Fatalf("Load() = %v, want %q", err, tt.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := r.TargetNames(); !slices.Equal(got, tt.want) {
				t.Errorf("TargetNames() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestUnknownTarget(t *testing.T) {
	r := mustLoad(t, "")
	tests := []struct {
		name    string
		targets map[string]Target
		want    string
	}{
		{"lists the targets", r.Targets, `--target: unknown target "x"; targets: claude, copilot`},
		{"none defined", nil, `--target: unknown target "x"; targets: none defined`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r.Targets = tt.targets
			if got := r.UnknownTarget("--target", targetX).Error(); got != tt.want {
				t.Errorf("UnknownTarget() = %q, want %q", got, tt.want)
			}
		})
	}
}
