package render

import (
	"strings"
	"testing"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

const claudeName = "claude"

func TestLadderRowsUnderATarget(t *testing.T) {
	r, err := rules.Load("")
	if err != nil {
		t.Fatal(err)
	}
	claude, _ := r.Target(claudeName)
	tests := []struct {
		name     string
		target   rules.Target
		p1       string
		selected *model.Family
	}{
		{"no target", rules.Target{}, "| P1 | Mechanical | mai | low | P2L |", nil},
		{claudeName, claude, "| P1 | Mechanical | haiku (from mai) | low | P2L |", model.Ptr(model.FamilyMAI)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows := LadderRows(r, tt.target)
			if p1 := rows[1]; (p1.SelectedFamily == nil) != (tt.selected == nil) ||
				(tt.selected != nil && *p1.SelectedFamily != *tt.selected) {
				t.Errorf("P1 row = %+v", p1)
			}
			if rows[0].SelectedFamily != nil {
				t.Errorf("P0 keeps haiku: %+v", rows[0])
			}
			if got := Ladder(rows); !strings.Contains(got, tt.p1) {
				t.Errorf("ladder lacks %q:\n%s", tt.p1, got)
			}
		})
	}
}

func TestMappedFamilyCells(t *testing.T) {
	resp := model.Response{
		ID: "M1", Pattern: model.PatternSingle, Profile: model.Ptr(model.ProfileP1),
		ModelFamily: model.Ptr(model.FamilyHaiku), Effort: model.Ptr(model.EffortLow), Rule: "R5",
		Target: model.Ptr(claudeName), SelectedFamily: model.Ptr(model.FamilyMAI),
	}
	if got := Table([]model.Response{resp}); !strings.Contains(got, "| P1 | haiku (from mai) | low |") {
		t.Errorf("table = %q", got)
	}
	if got := blockModel(resp); got == nil || *got != "haiku / low (from mai)" {
		t.Errorf("blockModel = %v", got)
	}
	if got := blockModel(model.Response{}); got != nil {
		t.Errorf("blockModel without a model = %q", *got)
	}
}
