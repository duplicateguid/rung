package render

import (
	"fmt"
	"strconv"
	"strings"
)

var (
	planHeader = []string{
		colID, colTitle, colUnit, colLocation, colPattern, "Runs as (model / effort)", colRule, colPRTarget, "Deps",
	}
	childHeader = planHeader[:len(planHeader)-1] // children have no Deps column
	specHeader  = []string{"Spec", "Value"}
	stepHeader  = []string{"#", colStep, colUnit, colModel, "Input", "Output", "Repeats"}
)

const quote = ">"

// Markdown is the work-block table followed by one quoted section per sub-coordinator.
func (p Plan) Markdown() string {
	rows := make([][]string, len(p.Blocks))
	for i, b := range p.Blocks {
		rows[i] = blockRow(b)
	}
	lines := append([]string{"**Level 1: Work Blocks**", ""}, tableBlock(planHeader, rows)...)
	if len(p.Sections) > 0 {
		lines = append(lines, "", "**Level 2: Sub-coordinator sections**")
	}
	for _, s := range p.Sections {
		lines = append(lines, "")
		for _, ln := range sectionLines(s) {
			lines = append(lines, quoted(ln))
		}
	}
	return strings.Join(lines, "\n")
}

func quoted(line string) string {
	if line == "" {
		return quote
	}
	return quote + " " + line
}

func childRow(c Child) []string {
	return []string{
		c.ID, orDash(c.Title), orDash(c.Unit), orDash(c.Location), string(c.Pattern), orDash(c.RunsAs), c.Rule,
		c.PRTarget,
	}
}

func blockRow(b Block) []string {
	deps := dash
	if joined := strings.Join(b.Deps, listSep); joined != "" {
		deps = joined
	}
	return append(childRow(Child{
		ID: b.ID, Title: b.Title, Unit: b.Unit, Location: b.Location, Pattern: b.Pattern, RunsAs: b.RunsAs,
		Rule: b.Rule, PRTarget: b.PRTarget,
	}), deps)
}

func sectionLines(s Section) []string {
	title := s.ID
	if s.Title != nil {
		title = *s.Title
	}
	spec := make([][]string, len(s.Spec))
	for i, row := range s.Spec {
		spec[i] = row[:]
	}
	lines := []string{fmt.Sprintf("#### §%s — Sub-coordinator: %s", s.ID, title), ""}
	lines = append(lines, tableBlock(specHeader, spec)...)
	lines = append(lines, "")
	// A section has steps (review_loop) or children (decompose), never both.
	if s.Steps != nil {
		return append(lines, tableBlock(stepHeader, stepRows(s.Steps))...)
	}
	rows := make([][]string, len(s.Children))
	for i, c := range s.Children {
		rows[i] = childRow(c)
	}
	return append(lines, tableBlock(childHeader, rows)...)
}

func stepRows(steps []Step) [][]string {
	rows := make([][]string, len(steps))
	for i, s := range steps {
		rows[i] = []string{strconv.Itoa(s.N), s.Step, s.Unit, s.ModelEffort, s.Input, s.Output, s.Repeats}
	}
	return rows
}
