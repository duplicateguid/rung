package render

import (
	"strings"

	"github.com/duplicateguid/rung/projects/rung/internal/engine"
	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

// LadderRow is one profile of the ladder. SelectedFamily is the ladder's own family when a target mapped it.
type LadderRow struct {
	Profile        model.Profile `json:"profile"`
	Name           string        `json:"name"`
	ModelFamily    model.Family  `json:"model_family"`
	Effort         model.Effort  `json:"effort"`
	EscalatesTo    model.Next    `json:"escalates_to"`
	SelectedFamily *model.Family `json:"selected_family,omitempty"`
}

var ladderHeader = []string{"Profile", "Name", "Model family", "Effort", "Escalates to"}

// LadderRows is the ladder in ladder_order, each effort clamped to its family's limits as a selection is, then each
// family mapped by target as engine.ApplyTarget maps a selection. The zero Target maps nothing.
func LadderRows(r *rules.Rules, target rules.Target) []LadderRow {
	rows := make([]LadderRow, len(r.LadderOrder))
	for i, p := range r.LadderOrder {
		rung := r.Ladder[p]
		effort := engine.ClampEffort(rung.Effort, rung.ModelFamily, r)
		family, effort := engine.TargetPair(target, rung.ModelFamily, effort, r)
		rows[i] = LadderRow{
			Profile: p, Name: rung.Name, ModelFamily: family, Effort: effort, EscalatesTo: rung.EscalatesTo,
		}
		if family != rung.ModelFamily {
			rows[i].SelectedFamily = model.Ptr(rung.ModelFamily)
		}
	}
	return rows
}

// Ladder is the markdown table of the ladder rows.
func Ladder(rows []LadderRow) string {
	cells := make([][]string, len(rows))
	for i, r := range rows {
		cells[i] = []string{
			string(r.Profile), r.Name, string(r.ModelFamily) + fromFamily(r.SelectedFamily), string(r.Effort),
			string(r.EscalatesTo),
		}
	}
	return strings.Join(tableBlock(ladderHeader, cells), "\n")
}
