package audit

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

// Section heading prefixes of the markdown report. Every section starts with "## "; a consumer finds a section by
// its prefix (the full heading may say more).
const (
	HeadingCommentRounds   = "## PR comment rounds"
	HeadingUnmatched       = "## Unmatched spawns"
	HeadingMismatches      = "## Pair mismatches"
	HeadingSpawnCalls      = "## Spawn calls without"
	HeadingNoSession       = "## Blocks with no session"
	HeadingUsageMissing    = "## Spawns with usage data missing"
	HeadingExcluded        = "## Excluded by PR scoping"
	HeadingR4b             = "## Blocks routed to R4b"
	HeadingPerBlock        = "## Per block"
	HeadingTotals          = "## Totals"
	HeadingNotes           = "## Notes"
	reportTitle            = "# Selector adherence audit"
	notInTotal             = " (not in the total)"
	cloudUsageText         = "cloud — usage not in local store"
	usageMissingText       = "usage data missing"
	noneText               = "_None._"
	totalLabel             = "**Total**"
	legacyNote             = "legacy kickoff line"
	columnBlock            = "Block"
	columnBlockID          = "Block id"
	columnSession          = "Session / agent"
	columnKind             = "Kind"
	columnUsed             = "Pairs used (calls)"
	columnCalls            = "Calls"
	columnCost             = "Cost"
	columnRule             = "Rule"
	columnUnit             = "Unit"
	emptyCell              = "-"
	costUnitNote           = "Cost unit: US dollars. A call's cost is the amount its session log billed, where the log records one; other calls are priced from the price table (the rules' pricing section). The premium-request multiplier sum is a separate unit, not dollars."
	coordinatorLabelPrefix = "coordinator "
	labelIDChars           = 8
)

// Markdown renders the report: a summary, then "## " sections.
func (r *Report) Markdown() string {
	out := append([]string{reportTitle, ""}, r.summaryLines()...)
	sections := []struct {
		heading string
		lines   []string
	}{
		{HeadingUnmatched + " (no block row; selector skipped)", append(r.unmatchedLines(), r.ambiguousLines()...)},
		{HeadingMismatches, r.mismatchLines()},
		{HeadingCommentRounds, r.roundLines()},
		{HeadingSpawnCalls + " an explicit model or effort", r.spawnFindingLines()},
		{HeadingNoSession, r.noSessionLines()},
		{HeadingUsageMissing + notInTotal, r.usageMissingLines()},
		{HeadingExcluded + notInTotal, r.excludedLines()},
		{HeadingR4b + " (check the descriptor's certainty inputs)", []string{r.r4bText()}},
		{HeadingPerBlock, r.blockLines()},
		{HeadingTotals, r.totalsLines()},
	}
	for _, s := range sections {
		out = append(out, "", s.heading, "")
		out = append(out, s.lines...)
	}
	if notes := r.noteLines(); len(notes) > 0 {
		out = append(out, "", HeadingNotes, "")
		out = append(out, notes...)
	}
	return strings.Join(out, "\n") + "\n"
}

// JSON renders the report as JSON indented by two spaces, without HTML escaping.
func (r *Report) JSON() ([]byte, error) { return model.MarshalJSONUnicode(r) }

// coordinatorLabel is the session summary, unless it is empty or a raw JSON blob; then a short id-based label.
func coordinatorLabel(c Coordinator) string {
	text := strings.TrimSpace(c.Summary)
	if text != "" && !strings.HasPrefix(text, "{") && !strings.HasPrefix(text, "[") {
		return text
	}
	return coordinatorLabelPrefix + string([]rune(c.ID)[:min(labelIDChars, len([]rune(c.ID)))])
}

func (r *Report) summaryLines() []string {
	s, t := r.Summary, r.Totals
	lines := []string{fmt.Sprintf("- Coordinator: `%s` (%s)", r.Coordinator.ID, coordinatorLabel(r.Coordinator))}
	if r.IntegrationBranch != "" {
		lines = append(lines, fmt.Sprintf("- Integration branch: `%s`", r.IntegrationBranch))
	}
	lines = append(lines,
		fmt.Sprintf("- Total: **%s** over %d calls%s", money(t.Cost), t.Calls, r.cloudSuffix()),
		fmt.Sprintf("- Price-table estimate for the same calls: %s; premium-request multiplier sum: %s "+
			"(calls with billing data: %d of %d)", money(t.TableCost), decimal1(t.Premium), t.BilledCalls, t.Calls),
		fmt.Sprintf("- Spawns with usage data missing%s: **%d**", notInTotal, len(r.Usage.Missing)))
	if len(r.Usage.Cloud) > 0 {
		lines = append(lines, fmt.Sprintf("- Cloud spawns (%s; not in the total): **%d**", cloudUsageText,
			len(r.Usage.Cloud)))
	}
	if line := r.excludedSummaryLine(); line != "" {
		lines = append(lines, line)
	}
	result := "PASS"
	if r.HasFindings() {
		result = "FAIL"
	}
	return append(lines,
		fmt.Sprintf("- Blocks: %d; unmatched spawns: **%d**; unrecorded mismatches: **%d**; justified (U0 recorded): "+
			"%d; blocks without a session: %d", s.Blocks, s.UnmatchedSpawns, s.MismatchedBlocks, s.JustifiedBlocks,
			s.BlocksWithoutSession),
		fmt.Sprintf("- Undeclared PR-comment blocks (`%s`): **%d**", FindingUndeclaredBlock, s.UndeclaredAddedBlocks),
		fmt.Sprintf("- Spawn calls missing model/effort: **%d**", s.SpawnFindings),
		fmt.Sprintf("- Usage with no recorded effort: %s", money(s.EffortNotRecordedCost)),
		fmt.Sprintf("- Result: %s (exit %d)", result, r.ExitCode),
		"- "+costUnitNote)
}

func (r *Report) cloudSuffix() string {
	if n := len(r.Usage.Cloud); n > 0 {
		return fmt.Sprintf(" (+%d %s)", n, cloudUsageText)
	}
	return ""
}

func (r *Report) excludedSummaryLine() string {
	ex := r.ExcludedByScope
	if len(ex.Spawns) == 0 {
		return ""
	}
	all := costText(r.Totals.Cost+ex.Cost, r.Totals.Calls+ex.Calls, len(r.Usage.Missing)+ex.UsageMissing,
		len(r.Usage.Cloud)+ex.UsageCloud)
	return fmt.Sprintf("- Excluded by PR scoping%s: %d spawn(s), %s over %d calls; all spawns: %s", notInTotal,
		len(ex.Spawns), costText(ex.Cost, ex.Calls, ex.UsageMissing, ex.UsageCloud), ex.Calls, all)
}

// costText is the money, or a no-data note when nothing was found; a partial total says how many spawns lack data.
func costText(cost float64, calls, missing, cloud int) string {
	if calls == 0 && missing == 0 && cloud > 0 {
		return cloudUsageText
	}
	var notes []string
	if missing > 0 && calls > 0 {
		notes = append(notes, fmt.Sprintf("+%d missing", missing))
	}
	if cloud > 0 {
		notes = append(notes, fmt.Sprintf("+%d %s", cloud, cloudUsageText))
	}
	base := money(cost)
	if missing > 0 && calls == 0 {
		base = usageMissingText
	}
	if len(notes) == 0 {
		return base
	}
	return base + " (" + strings.Join(notes, ", ") + ")"
}

// originCost is costText for one spawn's usage.
func originCost(t Tally, origin UsageOrigin) string {
	return costText(t.Cost, t.Calls, boolCount(origin == UsageMissing), boolCount(origin == UsageCloud))
}

func (r *Report) usageMissingLines() []string {
	var rows [][]string
	for _, m := range r.Usage.Missing {
		rows = append(rows, []string{orDash(m.BlockID), orDash(m.SessionID), m.Kind})
	}
	return tableOrNone([]string{columnBlock, columnSession, columnKind}, rows)
}

func (r *Report) excludedLines() []string {
	ex := r.ExcludedByScope
	if len(ex.Spawns) == 0 {
		return []string{noneText}
	}
	var rows [][]string
	for _, e := range ex.Spawns {
		rows = append(rows, []string{orDash(e.BlockID), orDash(e.SessionID), string(e.Kind), usedText(e.Used),
			strconv.Itoa(e.Calls), originCost(e.Tally, e.UsageSource)})
	}
	rows = append(rows, []string{totalLabel, "", "", "", strconv.Itoa(ex.Calls),
		costText(ex.Cost, ex.Calls, ex.UsageMissing, ex.UsageCloud)})
	return table([]string{columnBlockID, columnSession, columnKind, columnUsed, columnCalls, columnCost}, rows)
}

func (r *Report) ambiguousLines() []string {
	ids := make([]string, 0, len(r.AmbiguousBlockIDs))
	for id := range r.AmbiguousBlockIDs {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var lines []string
	for _, id := range ids {
		quoted := make([]string, 0, len(r.AmbiguousBlockIDs[id]))
		for _, c := range r.AmbiguousBlockIDs[id] {
			quoted = append(quoted, "`"+c+"`")
		}
		lines = append(lines, fmt.Sprintf("- Ambiguous spawn id `%s` not matched; candidates: %s", id,
			strings.Join(quoted, ", ")))
	}
	return lines
}

func (r *Report) unmatchedLines() []string {
	var rows [][]string
	for _, u := range r.UnmatchedSpawns {
		note := ""
		if u.Spawn.LegacyFormat() {
			note = legacyNote
		}
		rows = append(rows, []string{u.Spawn.BlockID, u.Spawn.SessionID, usedText(u.Used),
			originCost(u.Tally, u.UsageSource), note})
	}
	return tableOrNone([]string{columnBlockID, "Session", columnUsed, columnCost, "Note"}, rows)
}

func (r *Report) mismatchLines() []string {
	var rows [][]string
	for _, e := range r.Blocks {
		for _, m := range e.Mismatches {
			note := "NO U0 RECORDED"
			if m.RecordedOverride {
				note = "U0 recorded"
			}
			cost := money(m.Cost)
			if m.PassedOnly {
				cost = cloudUsageText
			}
			rows = append(rows, []string{e.ID, pairLabel(m.Family, m.Effort), expectedText(e), e.Rule, cost, note})
		}
	}
	return tableOrNone([]string{columnBlock, "Used", "Expected", columnRule, columnCost, "Status"}, rows)
}

func (r *Report) spawnFindingLines() []string {
	var rows [][]string
	add := func(block string, findings []SpawnFindingEntry) {
		for _, f := range findings {
			label := string(f.Finding)
			if f.Justified {
				label += " (justified by U0)"
			}
			rows = append(rows, []string{block, label, orDash(cmp.Or(f.SessionID, f.ToolCallID))})
		}
	}
	for _, e := range r.Blocks {
		add(e.ID, e.SpawnFindings)
	}
	for _, u := range r.UnmatchedSpawns {
		add(u.Spawn.BlockID, u.SpawnFindings)
	}
	return tableOrNone([]string{columnBlock, "Finding", columnSession}, rows)
}

func (r *Report) noSessionLines() []string {
	var rows [][]string
	for _, e := range r.Blocks {
		if e.Status == StatusNoSession {
			rows = append(rows, []string{e.ID, orDash(e.Unit), e.Rule})
		}
	}
	return tableOrNone([]string{columnBlock, columnUnit, columnRule}, rows)
}

func (r *Report) r4bText() string {
	if len(r.R4bBlocks) == 0 {
		return "none"
	}
	return strings.Join(r.R4bBlocks, ", ")
}

func (r *Report) blockLines() []string {
	var rows [][]string
	for _, e := range r.Blocks {
		status := string(e.Status)
		if e.Status == StatusCloud {
			status = cloudUsageText
		}
		rows = append(rows, []string{e.ID, e.Rule, orDash(e.Unit), expectedText(e), usedText(e.Used),
			strconv.Itoa(e.Calls), costText(e.Cost, e.Calls, len(e.UsageMissing), len(e.UsageCloud)), status})
	}
	return table([]string{columnBlock, columnRule, columnUnit, "Expected pairs", "Used (calls)", columnCalls,
		columnCost, "Status"}, rows)
}

func (r *Report) roundLines() []string {
	cr := r.CommentRounds
	if len(cr.Rounds) == 0 {
		return []string{noneText}
	}
	var rows [][]string
	for _, round := range cr.Rounds {
		for _, row := range round.Rows {
			rows = append(rows, []string{round.Round, row.Block, row.Unit, row.Passed, usedText(row.Actual),
				strconv.Itoa(row.Calls), costText(row.Cost, row.Calls, row.UsageMissing, row.UsageCloud),
				cmp.Or(row.Rule, FindingUndeclaredBlock)})
		}
		rows = append(rows, []string{fmt.Sprintf("**Round %s subtotal**", round.Round), "", "", "", "",
			strconv.Itoa(round.Calls), costText(round.Cost, round.Calls, round.UsageMissing, round.UsageCloud),
			percent(round.Share) + " of total"})
	}
	rows = append(rows, []string{totalLabel, "", "", "", "", strconv.Itoa(cr.Calls),
		costText(cr.Cost, cr.Calls, cr.UsageMissing, cr.UsageCloud), percent(cr.Share) + " of total"})
	scope := "Unscoped (no pull request)."
	if cr.Scope != "" {
		scope = fmt.Sprintf("Scoped to `%s`.", cr.Scope)
	}
	header := []string{"Round", columnBlock, columnUnit, "Passed pair", "Actual pair (calls)", columnCalls,
		columnCost, columnRule}
	return append([]string{scope, ""}, table(header, rows)...)
}

func (r *Report) totalsLines() []string {
	header := []string{columnCalls, columnCost, "Price-table estimate", "Premium requests"}
	nums := func(t Tally) []string {
		return []string{strconv.Itoa(t.Calls), money(t.Cost), money(t.TableCost), decimal1(t.Premium)}
	}
	var modelRows, roleRows [][]string
	for _, m := range r.Totals.ByModelEffort {
		modelRows = append(modelRows, append([]string{pairLabel(m.Family, m.Effort)}, nums(m.Tally)...))
	}
	for _, role := range r.Totals.ByRole {
		roleRows = append(roleRows, append([]string{strings.ReplaceAll(role.Role, "_", " ")}, nums(role.Tally)...))
	}
	out := append([]string{"### By model and effort", ""}, table(append([]string{"Model / effort"}, header...),
		modelRows)...)
	out = append(out, "", "### By role", "")
	out = append(out, table(append([]string{"Role"}, header...), roleRows)...)
	if n := len(r.Usage.Cloud); n > 0 {
		out = append(out, "", fmt.Sprintf("_Not in these totals: %d spawn(s), %s._", n, cloudUsageText))
	}
	return out
}

func (r *Report) noteLines() []string {
	var notes []string
	if n := len(r.SkippedOtherCoordinator); n > 0 {
		notes = append(notes, fmt.Sprintf("- %d Block session(s) skipped: their log does not mention this "+
			"coordinator.", n))
	}
	if len(r.UnpricedModels) > 0 {
		parts := make([]string, 0, len(r.UnpricedModels))
		for _, m := range r.UnpricedModels {
			parts = append(parts, "unpriced model "+m)
		}
		notes = append(notes, "- "+strings.Join(parts, "; ")+": no billing data in the log and no price-table "+
			"rate, so these calls add $0 to the cost.")
	}
	if len(r.UntieredModels) > 0 {
		notes = append(notes, "- "+strings.Join(r.UntieredModels, ", ")+": some usage records sum several calls, "+
			"so their long-prompt rate could not be applied per call; they are priced at the base rate.")
	}
	if len(r.UnpricedCalls) > 0 {
		notes = append(notes, "- Unpriced calls ("+strings.Join(r.UnpricedCalls, "; ")+"): no billing data in "+
			"the log and no price-table price for their speed or inference geo, so these calls add $0 to the cost.")
	}
	if slices.ContainsFunc(r.Blocks, func(e BlockEntry) bool { return e.LegacyFormat }) {
		notes = append(notes, "- Some sessions matched on the legacy `You own block` line rather than `Block <id>`.")
	}
	return notes
}

func expectedText(e BlockEntry) string {
	labels := make([]string, 0, len(e.Expect))
	for _, p := range e.Expect {
		labels = append(labels, pairLabel(p.Family, p.Effort))
	}
	return orDash(strings.Join(labels, ", "))
}

func usedText(used []UsageEntry) string {
	parts := make([]string, 0, len(used))
	for _, u := range used {
		parts = append(parts, fmt.Sprintf("%s (%d)", pairLabel(u.Family, u.Effort), u.Calls))
	}
	return orDash(strings.Join(parts, ", "))
}

func orDash(s string) string { return cmp.Or(s, emptyCell) }

// cell escapes a table cell: pipes are escaped and newlines become spaces.
func cell(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "|", `\|`), "\n", " ")
}

func table(header []string, rows [][]string) []string {
	lines := []string{"| " + strings.Join(header, " | ") + " |",
		"|" + strings.Repeat(" --- |", len(header))}
	for _, row := range rows {
		cells := make([]string, 0, len(row))
		for _, c := range row {
			cells = append(cells, cell(c))
		}
		lines = append(lines, "| "+strings.Join(cells, " | ")+" |")
	}
	return lines
}

func tableOrNone(header []string, rows [][]string) []string {
	if len(rows) == 0 {
		return []string{noneText}
	}
	return table(header, rows)
}

// money renders dollars with thousands separators and two decimals: $1,234.50.
func money(v float64) string {
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	return sign + "$" + grouped(strconv.FormatFloat(v, 'f', 2, 64))
}

// decimal1 renders a number with thousands separators and one decimal.
func decimal1(v float64) string {
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	return sign + grouped(strconv.FormatFloat(v, 'f', 1, 64))
}

// grouped inserts thousands separators into the integer part of a non-negative decimal.
func grouped(s string) string {
	whole, frac, _ := strings.Cut(s, ".")
	var b strings.Builder
	for i, d := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	return b.String() + "." + frac
}

func percent(share float64) string {
	return strconv.FormatFloat(share*100, 'f', 1, 64) + "%"
}
