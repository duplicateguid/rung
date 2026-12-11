package render

import (
	"strings"

	"github.com/duplicateguid/rung/projects/rung/internal/engine"
	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

// LadderRow is one profile of the ladder.
type LadderRow struct {
	Profile     model.Profile `json:"profile"`
	Name        string        `json:"name"`
	ModelFamily model.Family  `json:"model_family"`
	Effort      model.Effort  `json:"effort"`
	EscalatesTo model.Next    `json:"escalates_to"`
}

var ladderHeader = []string{"Profile", "Name", "Model family", "Effort", "Escalates to"}

// LadderRows is the ladder in ladder_order, each effort clamped to its family's limits as a selection is.
func LadderRows(r *rules.Rules) []LadderRow {
	rows := make([]LadderRow, len(r.LadderOrder))
	for i, p := range r.LadderOrder {
		rung := r.Ladder[p]
		rows[i] = LadderRow{
			Profile: p, Name: rung.Name, ModelFamily: rung.ModelFamily,
			Effort: engine.ClampEffort(rung.Effort, rung.ModelFamily, r), EscalatesTo: rung.EscalatesTo,
		}
	}
	return rows
}

// Ladder is the markdown table of the ladder rows.
func Ladder(rows []LadderRow) string {
	cells := make([][]string, len(rows))
	for i, r := range rows {
		cells[i] = []string{
			string(r.Profile), r.Name, string(r.ModelFamily), string(r.Effort), string(r.EscalatesTo),
		}
	}
	return strings.Join(tableBlock(ladderHeader, cells), "\n")
}
