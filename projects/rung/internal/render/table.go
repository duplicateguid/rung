package render

import (
	"strings"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

var tableHeader = []string{
	colID, colPattern, colUnit, colLocation, "Profile", "Model family", "Effort", "Review", "Next on failure", colRule,
}

// Table is the markdown table of the selections, one row per response.
func Table(responses []model.Response) string {
	rows := make([][]string, len(responses))
	for i, r := range responses {
		rows[i] = tableRow(r)
	}
	return strings.Join(tableBlock(tableHeader, rows), "\n")
}

func tableRow(r model.Response) []string {
	review := no
	if r.RequiresIndependentReview {
		review = yes
	}
	return []string{
		r.ID, string(r.Pattern), orDash(r.Unit), orDash(r.ExecutionLocation), orDash(r.Profile),
		orDash(r.ModelFamily) + fromFamily(r.SelectedFamily), orDash(r.Effort), review, orDash(r.NextOnFailure), r.Rule,
	}
}
