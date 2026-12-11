package engine

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

const (
	vecMechanical    = "T2"
	vecMechanicalMax = "T28"
	vecReviewLoop    = "T7"
	targetClaude     = "claude"
	// targetNarrow maps every family to haiku, which it limits to low..medium, so that clamping shows.
	targetNarrow = "narrow"
)

// targetRules is the built-in rules plus the narrow target.
func targetRules(t *testing.T) *rules.Rules {
	t.Helper()
	r, err := rules.Load("")
	if err != nil {
		t.Fatal(err)
	}
	r.Families[model.FamilyHaiku] = rules.FamilyLimits{MinEffort: model.EffortLow, MaxEffort: model.EffortMedium}
	r.Targets[targetNarrow] = rules.Target{Families: map[model.Family]model.Family{
		model.FamilyMAI: model.FamilyHaiku, model.FamilySonnet: model.FamilyHaiku, model.FamilyOpus: model.FamilyHaiku,
	}}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	return r
}

func applyTarget(t *testing.T, vector, target string, r *rules.Rules) (selected, mapped model.Response) {
	t.Helper()
	selected = mustSelect(t, descriptorOf(t, vector), r)
	mapped, err := ApplyTarget(selected, target, r)
	if err != nil {
		t.Fatal(err)
	}
	return selected, mapped
}

func TestApplyTargetBlock(t *testing.T) {
	r := targetRules(t)
	tests := []struct {
		name     string
		vector   string
		target   string
		family   model.Family
		effort   model.Effort
		selected *model.Family
		note     string
	}{
		{"claude maps mai to haiku", vecMechanical, targetClaude, model.FamilyHaiku, model.EffortLow,
			model.Ptr(model.FamilyMAI), " Target claude runs mai-low as haiku-low."},
		{"claude keeps sonnet", vecImplement, targetClaude, model.FamilySonnet, model.EffortMedium, nil, ""},
		{"mapped effort is clamped", vecMechanicalMax, targetNarrow, model.FamilyHaiku, model.EffortMedium,
			model.Ptr(model.FamilyMAI), " Target narrow runs mai-max as haiku-medium."},
		{"an unmapped family keeps its effort", vecExplore, targetNarrow, model.FamilyHaiku, model.EffortLow, nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			selected, got := applyTarget(t, tt.vector, tt.target, r)
			if *got.ModelFamily != tt.family || *got.Effort != tt.effort {
				t.Errorf("pair = %s-%s, want %s-%s", *got.ModelFamily, *got.Effort, tt.family, tt.effort)
			}
			if !reflect.DeepEqual(got.SelectedFamily, tt.selected) {
				t.Errorf("selected_family = %v, want %v", got.SelectedFamily, tt.selected)
			}
			if got.Target == nil || *got.Target != tt.target {
				t.Errorf("target = %v, want %s", got.Target, tt.target)
			}
			if got.Rationale != selected.Rationale+tt.note {
				t.Errorf("rationale = %q, want the selection's plus %q", got.Rationale, tt.note)
			}
			if got.Profile != selected.Profile || got.NextOnFailure != selected.NextOnFailure || got.Rule != selected.Rule {
				t.Error("the target changed the profile, the escalation or the rule")
			}
		})
	}
}

func TestApplyTargetRoles(t *testing.T) {
	r := targetRules(t)
	selected, loop := applyTarget(t, vecReviewLoop, targetNarrow, r)
	if c := loop.Coordinator; c.ModelFamily != model.FamilyHaiku || c.Effort != model.EffortMedium {
		t.Errorf("coordinator = %+v", c)
	}
	for _, step := range loop.Steps {
		if step.ModelFamily != model.FamilyHaiku || step.Effort == model.EffortHigh {
			t.Errorf("step %s = %s-%s", step.Step, step.ModelFamily, step.Effort)
		}
	}
	if selected.Coordinator.ModelFamily != model.FamilySonnet || selected.Steps[1].ModelFamily != model.FamilyOpus {
		t.Error("mapping changed the selection it was given")
	}
	if loop.SelectedFamily != nil || loop.ModelFamily != nil {
		t.Errorf("a review loop has no family of its own: %v %v", loop.SelectedFamily, loop.ModelFamily)
	}
	selected, policy := applyTarget(t, vecOrdinaryCertain, targetNarrow, r)
	rp := policy.ReviewPolicy
	if rp.Reviewer.ModelFamily != model.FamilyHaiku || rp.Fix.ModelFamily != model.FamilyHaiku ||
		rp.Reviewer.Agent != selected.ReviewPolicy.Reviewer.Agent {
		t.Errorf("review policy = %+v", rp)
	}
	if selected.ReviewPolicy.Reviewer.ModelFamily != model.FamilyOpus {
		t.Error("mapping changed the selection's review policy")
	}
}

func TestApplyTargetNone(t *testing.T) {
	r := targetRules(t)
	selected, got := applyTarget(t, vecMechanical, "", r)
	if !reflect.DeepEqual(got, selected) || got.Target != nil {
		t.Errorf("no target changed the response: %+v", got)
	}
	_, human := applyTarget(t, vecHuman, targetClaude, r)
	if human.Target == nil || human.ModelFamily != nil || human.SelectedFamily != nil {
		t.Errorf("a selection without a model: %+v", human)
	}
}

func TestApplyTargetUnknown(t *testing.T) {
	r := targetRules(t)
	_, err := ApplyTarget(mustSelect(t, descriptorOf(t, vecMechanical), r), "cursor", r)
	var invalid *model.ValidationError
	if !errors.As(err, &invalid) || invalid.Path != targetPath || !strings.Contains(err.Error(), "claude, copilot") {
		t.Errorf("ApplyTarget error = %v", err)
	}
}
