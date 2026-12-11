// Package render prints selection results as the markdown table and the hierarchical plan (markdown or JSON). It
// is a port of the Python selector's renderer; the output matches it byte for byte, without the trailing newline.
//
// One difference: a descriptor with an explicit empty title renders like one with no title (null in JSON, a dash in
// markdown), where the Python selector renders an empty string.
package render

import (
	"strings"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

const (
	dash       = "-"
	noneTarget = "none"
	yes        = "yes"
	no         = "no"
	listSep    = ", "
)

// Column headers used by more than one table.
const (
	colID       = "ID"
	colTitle    = "Title"
	colStep     = "Step"
	colUnit     = "Unit"
	colLocation = "Location"
	colPattern  = "Pattern"
	colRule     = "Rule"
	colPRTarget = "PR target"
	colModel    = "Model / effort"
)

// cellEscaper keeps a value inside one table cell. "\r\n" precedes "\r" and "\n" so a CRLF becomes one space.
var cellEscaper = strings.NewReplacer(`\`, `\\`, "|", `\|`, "\r\n", " ", "\r", " ", "\n", " ")

func tableLine(cells []string) string {
	escaped := make([]string, len(cells))
	for i, c := range cells {
		escaped[i] = cellEscaper.Replace(c)
	}
	return "| " + strings.Join(escaped, " | ") + " |"
}

func tableBlock(header []string, rows [][]string) []string {
	lines := make([]string, 0, len(rows)+2)
	lines = append(lines, tableLine(header), "|"+strings.Repeat("---|", len(header)))
	for _, row := range rows {
		lines = append(lines, tableLine(row))
	}
	return lines
}

// orDash is the cell for an optional value: a dash when unset.
func orDash[T ~string](v *T) string {
	if v == nil {
		return dash
	}
	return string(*v)
}

// modelEffort is "family / effort", or nil when the selection names no model.
func modelEffort(family *model.Family, effort *model.Effort) *string {
	if family == nil {
		return nil
	}
	return model.Ptr(string(*family) + " / " + orDash(effort))
}

// fromFamily marks a family that a target mapped: " (from mai)", or "" when the response keeps the rules' family.
func fromFamily(selected *model.Family) string {
	if selected == nil {
		return ""
	}
	return " (from " + string(*selected) + ")"
}

func prTarget(r model.Response) string {
	if r.PRTarget == nil || *r.PRTarget == "" {
		return noneTarget
	}
	return *r.PRTarget
}
