package audit

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

const tolerance = 1e-9

func near(a, b float64) bool { return math.Abs(a-b) < tolerance }

// cleanReader has a session per block except B3, with every pair the selector allows.
func cleanReader() *fakeReader {
	f := &fakeReader{spawns: []SpawnRecord{
		fxHeuristic("s-b1", fxB1), fxHeuristic("s-b2", fxB2), fxHeuristic("s-b4", fxB4), fxHeuristic("s-b5", fxB5),
	}}
	b1 := fxCalls(2, fxSonnet, fxMedium)
	for i := range b1 {
		b1[i].CacheReadTokens, b1[i].OutputTokens = fxMillion/2, fxMillion/10
	}
	f.addUsage("s-b1", b1...)
	f.addUsage("s-b2", fxCalls(1, fxFlash, fxLow)...)
	f.addUsage("s-b4", fxCalls(1, fxSonnet, fxHigh)...)
	f.addUsage("s-b4", fxCalls(1, fxOpus, fxHigh)...)
	f.addUsage("s-b5", fxCalls(1, fxSonnet, fxMedium)...)
	f.addUsage("s-b5", fxCalls(1, fxOpus, fxLow)...)
	f.addUsage("s-b5", fxCalls(1, fxOpus, fxHigh)...)
	f.coordUsage = append(fxCalls(2, fxOpus, fxMedium), fxCalls(3, fxHaiku, fxLow)...)
	for i := 2; i < 5; i++ {
		f.coordUsage[i].Subagent = true
	}
	return f
}

func TestReportCleanRun(t *testing.T) {
	rep := fxReport(t, cleanReader(), fxDescs(t, fxPlan...))
	if rep.HasFindings() || rep.ExitCode != 0 {
		t.Fatalf("exit %d: %+v", rep.ExitCode, rep.Summary)
	}
	want := map[string]BlockStatus{fxB1: StatusOK, fxB2: StatusOK, fxB3: StatusNoSession, fxB4: StatusOK, fxB5: StatusOK}
	for id, status := range want {
		if got := blockByID(t, rep, id).Status; got != status {
			t.Errorf("%s: status %s, want %s", id, got, status)
		}
	}
	if !slices.Equal(rep.R4bBlocks, []string{fxB4}) || len(rep.UnmatchedSpawns) != 0 {
		t.Errorf("r4b %v, unmatched %v", rep.R4bBlocks, rep.UnmatchedSpawns)
	}
	b1 := blockByID(t, rep, fxB1)
	if b1.Calls != 2 || !near(b1.Cost, 2*(0.5*2.0+0.5*0.1+0.1*10.0)) {
		t.Errorf("B1 tally %+v", b1.Tally)
	}
	roles := map[string]int{
		RoleCoordinator: 2, RoleCoordinatorSubagents: 3, RoleSubCoordinators: 3, RoleBlocks: 5, RoleUnmatched: 0,
	}
	for role, calls := range roles {
		if got := roleTally(rep, role).Calls; got != calls {
			t.Errorf("role %s: %d calls, want %d", role, got, calls)
		}
	}
	if !near(roleTally(rep, RoleCoordinator).Cost, 8.0) {
		t.Errorf("coordinator cost %v", roleTally(rep, RoleCoordinator).Cost)
	}
	var sum Tally
	for _, r := range rep.Totals.ByRole {
		sum.add(r.Tally)
	}
	if sum.Calls != rep.Totals.Calls || !near(sum.Cost, rep.Totals.Cost) {
		t.Errorf("role sum %+v != total %+v", sum, rep.Totals.Tally)
	}
	for _, m := range rep.Totals.ByModelEffort {
		if m.Pair == (Pair{Family: "opus", Effort: fxHigh}) && m.Calls != 2 {
			t.Errorf("opus/high calls %d", m.Calls)
		}
	}
	for i := 1; i < len(rep.Totals.ByModelEffort); i++ {
		if rep.Totals.ByModelEffort[i].Cost > rep.Totals.ByModelEffort[i-1].Cost {
			t.Errorf("by_model_effort not sorted by cost")
		}
	}
}

func TestReportUndeclaredCommentBlock(t *testing.T) {
	f := cleanReader()
	f.spawns = append(f.spawns, fxHeuristic("s-r1", fxRFix))
	f.addUsage("s-r1", fxCalls(2, fxOpus, fxMedium)...)
	rep := fxReport(t, f, fxDescs(t, fxPlan...))
	if !rep.HasFindings() || len(rep.UnmatchedSpawns) != 0 {
		t.Fatalf("exit %d, unmatched %v", rep.ExitCode, rep.UnmatchedSpawns)
	}
	if !slices.Equal(rep.CommentRounds.UndeclaredBlocks, []string{fxRFix}) {
		t.Errorf("undeclared %v", rep.CommentRounds.UndeclaredBlocks)
	}
	if got := roleTally(rep, RoleUndeclaredComments).Calls; got != 2 {
		t.Errorf("comment role calls %d", got)
	}
	want := ReportFinding{Finding: FindingUndeclaredBlock, Block: fxRFix}
	if !slices.Contains(rep.Findings, want) || rep.Summary.UndeclaredAddedBlocks != 1 {
		t.Errorf("findings %v", rep.Findings)
	}
}

func TestReportUnpricedModels(t *testing.T) {
	cases := []struct {
		name string
		edit func(*fakeReader)
		want []string
	}{
		{"coordinator calls", func(f *fakeReader) {
			sub := fxCalls(1, "mai-code-2-flash", fxLow)
			sub[0].Subagent = true
			f.coordUsage = append(f.coordUsage, append(fxCalls(1, fxCode2, fxLow), sub...)...)
		}, []string{fxCode2, "mai-code-2-flash"}},
		{"undeclared comment block", func(f *fakeReader) {
			f.spawns = append(f.spawns, fxHeuristic("s-r1", fxRFix))
			f.addUsage("s-r1", fxCalls(1, fxCode2, fxLow)...)
		}, []string{fxCode2}},
		{"block calls", func(f *fakeReader) { f.addUsage("s-b1", fxCalls(1, fxGPT, fxHigh)...) }, []string{fxGPT}},
		{"no model id", func(f *fakeReader) { f.addUsage("s-b1", fxCalls(1, "", fxHigh)...) }, []string{unknownModel}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := cleanReader()
			tc.edit(f)
			rep := fxReport(t, f, fxDescs(t, fxPlan...))
			if !slices.Equal(rep.UnpricedModels, tc.want) {
				t.Errorf("unpriced %v, want %v", rep.UnpricedModels, tc.want)
			}
			if !strings.Contains(rep.Markdown(), "unpriced model "+tc.want[0]) {
				t.Error("markdown does not name the unpriced model")
			}
		})
	}
}

func TestReportMismatchAndOverrides(t *testing.T) {
	newReader := func(records ...UsageRecord) *fakeReader {
		f := &fakeReader{spawns: []SpawnRecord{fxHeuristic("s-b1", fxB1)}}
		f.addUsage("s-b1", records...)
		return f
	}
	opusHigh := Override{ID: fxB1, Family: "opus", Effort: fxHigh, Reason: "accepted"}
	cases := []struct {
		name      string
		records   []UsageRecord
		overrides []Override
		status    BlockStatus
		findings  bool
	}{
		{"mismatch", append(fxCalls(2, fxOpus, fxHigh), fxCalls(1, fxSonnet, fxMedium)...), nil, StatusMismatch, true},
		{"recorded override", fxCalls(1, fxOpus, fxHigh), []Override{opusHigh}, StatusJustified, false},
		{"override for another effort", fxCalls(1, fxOpus, fxHigh),
			[]Override{{ID: fxB1, Family: "opus", Effort: fxLow, Reason: "x"}}, StatusMismatch, true},
		{"override for another block", fxCalls(1, fxOpus, fxHigh),
			[]Override{{ID: fxB2, Family: "opus", Reason: "x"}}, StatusMismatch, true},
		{"override covering the family", append(fxCalls(1, fxOpus, fxHigh), fxCalls(1, fxOpus, fxMedium)...),
			[]Override{{ID: fxB1, Family: "opus", Reason: "why"}}, StatusJustified, false},
		{"wrong family, no effort", fxCalls(1, fxOpus, ""), nil, StatusMismatch, true},
		{"right family, no effort", fxCalls(1, fxSonnet, ""), nil, StatusEffortNotRecorded, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rep := fxReport(t, newReader(tc.records...), fxDescs(t, fxPlan[0]),
				func(in *Input) { in.Overrides = tc.overrides })
			if got := rep.Blocks[0].Status; got != tc.status {
				t.Errorf("status %s, want %s", got, tc.status)
			}
			if rep.HasFindings() != tc.findings {
				t.Errorf("findings %v, want %v", rep.HasFindings(), tc.findings)
			}
		})
	}
	rep := fxReport(t, newReader(fxCalls(1, fxSonnet, "")...), fxDescs(t, fxPlan[0]))
	if !near(rep.Summary.EffortNotRecordedCost, 2.0) {
		t.Errorf("effort-not-recorded cost %v", rep.Summary.EffortNotRecordedCost)
	}
	rep = fxReport(t, newReader(fxCalls(2, fxOpus, fxHigh)...), fxDescs(t, fxPlan[0]))
	m := rep.Blocks[0].Mismatches
	if len(m) != 1 || m[0].Pair != (Pair{Family: "opus", Effort: fxHigh}) || m[0].RecordedOverride {
		t.Errorf("mismatches %+v", m)
	}
}

func TestReportExpectedNotUsed(t *testing.T) {
	f := &fakeReader{spawns: []SpawnRecord{fxHeuristic("s-b4", fxB4)}}
	f.addUsage("s-b4", fxCalls(1, fxSonnet, fxHigh)...)
	rep := fxReport(t, f, fxDescs(t, fxPlan[3]))
	if got := rep.Blocks[0].ExpectedNotUsed; !slices.Equal(got, []string{"opus/high", "sonnet/medium"}) {
		t.Errorf("expected not used %v", got)
	}
}

func TestReportPoolsSessionsAndNotesLegacy(t *testing.T) {
	a, b := fxHeuristic("s-a", fxB1), fxHeuristic("s-b", fxB1)
	b.BlockSource = BlockFromLegacy
	f := &fakeReader{spawns: []SpawnRecord{a, b}}
	f.addUsage("s-a", fxCalls(1, fxSonnet, fxMedium)...)
	f.addUsage("s-b", fxCalls(1, fxSonnet, fxMedium)...)
	rep := fxReport(t, f, fxDescs(t, fxPlan[0]))
	e := rep.Blocks[0]
	if !slices.Equal(e.Sessions, []string{"s-a", "s-b"}) || e.Calls != 2 || !e.LegacyFormat {
		t.Errorf("entry %+v", e)
	}
	if !strings.Contains(rep.Markdown(), "legacy `You own block` line") {
		t.Error("legacy note missing")
	}
}

func TestReportIntegrationBranch(t *testing.T) {
	rep := fxReport(t, cleanReader(), fxDescs(t, fxPlan...), func(in *Input) { in.IntegrationBranch = "feature/x" })
	if rep.IntegrationBranch != "feature/x" || blockByID(t, rep, fxB1).Unit != string(model.UnitChildSession) {
		t.Errorf("branch %q, unit %q", rep.IntegrationBranch, blockByID(t, rep, fxB1).Unit)
	}
	if !strings.Contains(rep.Markdown(), "- Integration branch: `feature/x`") {
		t.Error("integration branch line missing")
	}
}

func TestReportTaskAgentsCountedOnce(t *testing.T) {
	cases := []struct {
		name  string
		spawn SpawnRecord
		mark  func(*UsageRecord)
	}{
		{"copilot task by parent call", fxTask("t1", fxB3, BlockFromKickoff),
			func(u *UsageRecord) { u.ParentToolCallID = "t1" }},
		{"task matched by name", fxTask("t1", fxB3, BlockFromName),
			func(u *UsageRecord) { u.ParentToolCallID = "t1" }},
		{"claude agent by agent id", SpawnRecord{
			Kind: KindAgent, SessionID: "t1", ToolCallID: "t1", AgentID: "ag1", BlockID: fxB3,
			BlockSource: BlockFromDescription, ModelPassed: fxHaiku, EffortPassed: fxLow, Discovery: DiscoveredEvents,
		}, func(u *UsageRecord) { u.AgentID = "ag1" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sub := fxCalls(1, fxHaiku, fxLow)[0]
			sub.Subagent = true
			tc.mark(&sub)
			nested := fxCalls(1, fxHaiku, fxLow)[0]
			nested.Subagent, nested.AgentID, nested.ParentToolCallID = true, "nested", "inner"
			f := &fakeReader{spawns: []SpawnRecord{tc.spawn}}
			f.coordUsage = append(fxCalls(1, fxOpus, fxMedium), sub, nested)
			f.addUsage("t1", sub)
			rep := fxReport(t, f, fxDescs(t, fxPlan[2]))
			if rep.HasFindings() {
				t.Fatalf("findings: %+v", rep.Blocks[0])
			}
			got := []int{roleTally(rep, RoleTaskAgentBlocks).Calls, roleTally(rep, RoleCoordinatorSubagents).Calls,
				roleTally(rep, RoleCoordinator).Calls}
			if !slices.Equal(got, []int{1, 1, 1}) {
				t.Errorf("task, sub-agent, coordinator calls %v, want [1 1 1]", got)
			}
		})
	}
}

func TestReportGuessedBlockIDsNeedADeclaredBlock(t *testing.T) {
	for _, source := range []BlockSource{BlockFromName, BlockFromDescription} {
		f := &fakeReader{spawns: []SpawnRecord{fxTask("t1", "random-scout", source)}}
		rep := fxReport(t, f, fxDescs(t, fxPlan[0]))
		if rep.HasFindings() || len(rep.UnmatchedSpawns) != 0 {
			t.Errorf("%s: unrelated guessed spawn reported: %+v", source, rep.UnmatchedSpawns)
		}
	}
	f := &fakeReader{spawns: []SpawnRecord{fxTask("t1", "random-scout", BlockFromKickoff)}}
	rep := fxReport(t, f, fxDescs(t, fxPlan[0]))
	if len(rep.UnmatchedSpawns) != 1 || !strings.Contains(rep.Markdown(), "| random-scout | t1 |") {
		t.Errorf("kickoff spawn of an undeclared block must be unmatched: %+v", rep.UnmatchedSpawns)
	}
}

func TestReportSpawnFindings(t *testing.T) {
	noEffort, noModel := fxChild("s1", fxB1), fxChild("s2", fxB1)
	noEffort.EffortPassed, noModel.ModelPassed = "", ""
	newReader := func() *fakeReader {
		f := &fakeReader{spawns: []SpawnRecord{noEffort, noModel}}
		f.addUsage("s1", fxCalls(1, fxSonnet, fxMedium)...)
		f.addUsage("s2", fxCalls(1, fxSonnet, fxMedium)...)
		return f
	}
	rep := fxReport(t, newReader(), fxDescs(t, fxPlan[0]))
	var got []SpawnFinding
	for _, f := range rep.Blocks[0].SpawnFindings {
		got = append(got, f.Finding)
	}
	if !slices.Equal(got, []SpawnFinding{FindingEffortNotPassed, FindingModelNotPassed}) || rep.Summary.SpawnFindings != 2 {
		t.Errorf("findings %v (%d)", got, rep.Summary.SpawnFindings)
	}
	if !rep.HasFindings() {
		t.Error("spawn findings must fail the audit")
	}
	rep = fxReport(t, newReader(), fxDescs(t, fxPlan[0]), func(in *Input) {
		in.Overrides = []Override{{ID: fxB1, Family: "sonnet", Reason: "accepted"}}
	})
	if rep.HasFindings() || rep.Summary.SpawnFindings != 0 || !rep.Blocks[0].SpawnFindings[0].Justified {
		t.Errorf("override must justify: %+v", rep.Blocks[0].SpawnFindings)
	}
	if !strings.Contains(rep.Markdown(), "(justified by U0)") {
		t.Error("justified label missing")
	}
}

func TestReportFailedSpawns(t *testing.T) {
	failed := fxChild("", fxB1)
	failed.Failed, failed.ToolCallID = true, "c0"
	rep := fxReport(t, &fakeReader{spawns: []SpawnRecord{failed}}, fxDescs(t, fxPlan[0]))
	e := rep.Blocks[0]
	if e.Status != StatusNoSession || len(e.Sessions) != 0 || len(e.SpawnFindings) != 1 ||
		e.SpawnFindings[0].Finding != FindingSpawnFailed || !rep.HasFindings() {
		t.Errorf("failed-only block %+v", e)
	}
	f := &fakeReader{spawns: []SpawnRecord{failed, fxChild("s1", fxB1)}}
	f.addUsage("s1", fxCalls(1, fxSonnet, fxMedium)...)
	rep = fxReport(t, f, fxDescs(t, fxPlan[0]))
	if rep.HasFindings() || len(rep.Blocks[0].SpawnFindings) != 0 {
		t.Errorf("a successful retry makes the failure moot: %+v", rep.Blocks[0].SpawnFindings)
	}
}

func TestReportPrefixMatchingAndAmbiguity(t *testing.T) {
	f := &fakeReader{spawns: []SpawnRecord{
		fxHeuristic("s-c1", "C1"), fxHeuristic("s-d", "D"), fxHeuristic("s-z", "Z9"), {BlockID: ""},
	}}
	rep := fxReport(t, f, fxDescs(t, fxBlock("C1-scaffold-core", nil), fxBlock("D-a", nil), fxBlock("D-b", nil)))
	if got := blockByID(t, rep, "C1-scaffold-core").Sessions; !slices.Equal(got, []string{"s-c1"}) {
		t.Errorf("C1 sessions %v", got)
	}
	if blockByID(t, rep, "D-a").Status != StatusNoSession {
		t.Error("D-a must have no session")
	}
	var unmatched []string
	for _, u := range rep.UnmatchedSpawns {
		unmatched = append(unmatched, u.Spawn.BlockID)
	}
	if !slices.Equal(unmatched, []string{"D", "Z9"}) {
		t.Errorf("unmatched %v", unmatched)
	}
	if got := rep.AmbiguousBlockIDs["D"]; !slices.Equal(got, []string{"D-a", "D-b"}) {
		t.Errorf("ambiguous %v", rep.AmbiguousBlockIDs)
	}
	if !strings.Contains(rep.Markdown(), "Ambiguous spawn id `D` not matched; candidates: `D-a`, `D-b`") {
		t.Error("ambiguity line missing")
	}
}

func TestReportUsageMissingAndCloud(t *testing.T) {
	cloud := fxChild("s-cloud", fxB1)
	cloud.ExecutionLocation = model.LocationCloud
	opusCloud := cloud
	opusCloud.ModelPassed, opusCloud.EffortPassed = fxOpus, fxHigh
	cases := []struct {
		name      string
		spawn     SpawnRecord
		overrides []Override
		status    BlockStatus
		findings  bool
		row       string
	}{
		{"local without usage", fxChild("s-local", fxB1), nil, StatusOK, false, usageMissingText},
		{"cloud with expected pair", cloud, nil, StatusCloud, false, cloudUsageText},
		{"cloud with unexpected pair", opusCloud, nil, StatusMismatch, true, cloudUsageText},
		{"cloud with recorded override", opusCloud,
			[]Override{{ID: fxB1, Family: "opus", Effort: fxHigh, Reason: "r"}}, StatusJustified, false, cloudUsageText},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rep := fxReport(t, &fakeReader{spawns: []SpawnRecord{tc.spawn}}, fxDescs(t, fxPlan[0]),
				func(in *Input) { in.Overrides = tc.overrides })
			e := rep.Blocks[0]
			if e.Status != tc.status || rep.HasFindings() != tc.findings || e.Calls != 0 {
				t.Fatalf("status %s findings %v calls %d", e.Status, rep.HasFindings(), e.Calls)
			}
			md := rep.Markdown()
			row := lineWithPrefix(md, "| "+fxB1+" | R")
			if !strings.Contains(row, tc.row) || strings.Contains(row, "$0.00") {
				t.Errorf("per-block row %q", row)
			}
			if tc.status == StatusMismatch && !strings.Contains(lineWithPrefix(md, "| B1-std | opus/high"), cloudUsageText) {
				t.Error("passed-only mismatch must not show a cost")
			}
		})
	}
	rep := fxReport(t, &fakeReader{spawns: []SpawnRecord{cloud}}, fxDescs(t, fxPlan[0]))
	md := rep.Markdown()
	if !strings.Contains(lineWithPrefix(md, "- Total:"), "(+1 "+cloudUsageText+")") ||
		!strings.Contains(md, "_Not in these totals: 1 spawn(s), "+cloudUsageText+"._") {
		t.Error("cloud notes missing")
	}
	if len(rep.Usage.Cloud) != 1 || len(rep.Usage.Missing) != 1 || rep.Usage.Missing[0].Kind != RoleCoordinator {
		t.Errorf("usage summary %+v", rep.Usage)
	}
	rep = fxReport(t, &fakeReader{spawns: []SpawnRecord{fxChild("s-local", fxB1)}}, fxDescs(t, fxPlan[0]))
	if !strings.Contains(rep.Markdown(), "Spawns with usage data missing (not in the total): **2**") {
		t.Error("missing count must include the coordinator and the child")
	}
}

func lineWithPrefix(text, prefix string) string {
	for line := range strings.Lines(text) {
		if strings.HasPrefix(line, prefix) {
			return line
		}
	}
	return ""
}

func TestReportBilledAndTablePricing(t *testing.T) {
	billed := func(modelID string, usd float64) UsageRecord {
		u := fxCalls(1, modelID, fxMedium)[0]
		u.BilledUSD, u.Premium = &usd, 1
		return u
	}
	cases := []struct {
		name     string
		records  []UsageRecord
		cost     float64
		billed   int
		unpriced []string
	}{
		{"billed dollars win", []UsageRecord{billed(fxSonnet, 3), billed(fxSonnet, 1)}, 4, 2, []string{}},
		{"table rate otherwise", fxCalls(3, fxSonnet, fxMedium), 6, 0, []string{}},
		{"mai flash priced", fxCalls(1, fxFlash, fxLow), 0.2, 0, []string{}},
		{"mai code 2 unpriced", fxCalls(1, fxCode2, fxLow), 0, 0, []string{fxCode2}},
		{"mixed mai", append(fxCalls(1, fxFlash, fxLow), fxCalls(1, fxCode2, fxLow)...), 0.2, 0, []string{fxCode2}},
		{"billed mai code 2", []UsageRecord{billed(fxCode2, 0.3)}, 0.3, 1, []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeReader{spawns: []SpawnRecord{fxChild("s1", fxB1)}}
			f.addUsage("s1", tc.records...)
			rep := fxReport(t, f, fxDescs(t, fxPlan[0]))
			e := rep.Blocks[0]
			if !near(e.Cost, tc.cost) || rep.Totals.BilledCalls != tc.billed || !slices.Equal(rep.UnpricedModels, tc.unpriced) {
				t.Errorf("cost %v billed %d unpriced %v", e.Cost, rep.Totals.BilledCalls, rep.UnpricedModels)
			}
		})
	}
}

// scopedReader is shaped like a pull request with task-agent fix rounds and a closing review.
func scopedReader() *fakeReader {
	times := []struct{ block, at string }{
		{"R42-A-taskfiles", "2026-10-19T20:12:12Z"}, {"R42-B-hook-config", "2026-10-19T20:13:00Z"},
		{"R42-E-review-fixes", "2026-10-19T21:05:00Z"}, {"R42-closing-review", "2026-10-19T21:30:00Z"},
	}
	f := &fakeReader{coordUsage: fxCalls(1, fxOpus, fxMedium)}
	for i, tm := range times {
		call := "t" + string(rune('0'+i))
		s := fxTask(call, tm.block, BlockFromKickoff)
		s.CreatedAt, s.ModelPassed, s.EffortPassed = fxAt(tm.at), fxSonnet, fxMedium
		s.PromptExcerpt = "Block " + tm.block + "\nYou are fixing review comments on PR https://example.test/o/r/pull/42"
		model, effort := fxSonnet, fxMedium
		if strings.Contains(tm.block, "closing") {
			model, effort = fxOpus, fxHigh
			s.ModelPassed, s.EffortPassed = fxOpus, fxHigh
			s.PromptExcerpt = "Read-only closing review of PR " + fxPRRef
		}
		if strings.Contains(tm.block, "-B-") {
			s.EffortPassed = ""
		}
		f.spawns = append(f.spawns, s)
		call1 := fxCalls(1, model, effort)[0]
		call1.ParentToolCallID, call1.Subagent = call, true
		f.addUsage(call, call1)
		f.coordUsage = append(f.coordUsage, call1)
	}
	b1 := fxHeuristic("s-b1", fxB1)
	b1.CreatedAt = fxAt("2026-10-19T18:00:00Z")
	f.spawns = append(f.spawns, b1)
	f.addUsage("s-b1", fxCalls(1, fxSonnet, fxMedium)...)
	return f
}

func scopeFixture() *ReviewScope {
	return &ReviewScope{
		Ref: fxPRRef, Number: fxPRNum,
		ReviewTimes: []time.Time{fxAt("2026-10-19T20:10:00Z"), fxAt("2026-10-19T21:00:00Z")},
		MergedTexts: []string{"feat: B1-std  b1"},
	}
}

func scopedDeclared(t *testing.T) []model.Descriptor {
	return fxDescs(t, fxPlan[0], fxBlock("R42-A-taskfiles", nil))
}

func TestReportUnscopedCommentRound(t *testing.T) {
	rep := fxReport(t, scopedReader(), scopedDeclared(t))
	cr := rep.CommentRounds
	if len(cr.Rounds) != 1 || cr.Rounds[0].Round != roundUnscoped || cr.Scope != "" {
		t.Fatalf("rounds %+v", cr.Rounds)
	}
	rows := map[string]CommentRow{}
	for _, r := range cr.Rounds[0].Rows {
		rows[r.Block] = r
	}
	if len(rows) != 4 || !rows["R42-A-taskfiles"].Declared || rows["R42-A-taskfiles"].Rule == "" {
		t.Errorf("rows %+v", rows)
	}
	want := []string{"R42-B-hook-config", "R42-E-review-fixes", "R42-closing-review"}
	if !slices.Equal(cr.UndeclaredBlocks, want) || rep.Summary.UndeclaredAddedBlocks != 3 || !rep.HasFindings() {
		t.Errorf("undeclared %v", cr.UndeclaredBlocks)
	}
	closing := rows["R42-closing-review"]
	if closing.Unit != roundUnitTask || closing.Passed != "opus/high" || closing.Calls != 1 {
		t.Errorf("closing row %+v", closing)
	}
	if rows["R42-B-hook-config"].Passed != "sonnet/unrecorded" {
		t.Errorf("B passed %q", rows["R42-B-hook-config"].Passed)
	}
	if cr.Share >= 1 || cr.Share <= 0 {
		t.Errorf("share %v", cr.Share)
	}
	md := rep.Markdown()
	for _, want := range []string{HeadingCommentRounds, "Round unscoped subtotal", totalLabel, FindingUndeclaredBlock,
		"Unscoped (no pull request)."} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q", want)
		}
	}
}

func TestReportGuessedChildSessionsAreNeverDropped(t *testing.T) {
	for _, id := range []string{"add-search", "D"} {
		child := fxChild("s-desk", id)
		child.Kind, child.BlockSource = KindStartSession, BlockFromDescription
		f := &fakeReader{spawns: []SpawnRecord{child}}
		f.addUsage("s-desk", fxCalls(1, fxOpus, fxHigh)...)
		rep := fxReport(t, f, fxDescs(t, fxBlock("D-a", nil), fxBlock("D-b", nil)))
		if !rep.HasFindings() || len(rep.UnmatchedSpawns) != 1 || roleTally(rep, RoleUnmatched).Calls != 1 {
			t.Errorf("%s: a desktop child with a guessed id must stay an unmatched, costed spawn: %+v", id,
				rep.UnmatchedSpawns)
		}
	}
}

func TestReportChildSessionCountedOnce(t *testing.T) {
	first, second := fxChild("s1", fxB1), fxChild("s1", fxB1)
	second.ToolCallID, second.EffortPassed = "call-again", ""
	f := &fakeReader{spawns: []SpawnRecord{first, second}}
	f.addUsage("s1", fxCalls(2, fxSonnet, fxMedium)...)
	rep := fxReport(t, f, fxDescs(t, fxPlan[0]))
	e := rep.Blocks[0]
	if e.Calls != 2 || rep.Totals.Calls != 2 || len(e.Spawns) != 2 {
		t.Errorf("calls %d, total %d, spawns %d", e.Calls, rep.Totals.Calls, len(e.Spawns))
	}
	if len(e.SpawnFindings) != 1 || e.SpawnFindings[0].ToolCallID != "call-again" {
		t.Errorf("the second call's findings must stay: %+v", e.SpawnFindings)
	}
	cloud := fxChild("s2", fxRFix)
	cloud.ExecutionLocation = model.LocationCloud
	again := cloud
	again.ToolCallID = "call-cloud-again"
	missing, missingAgain := fxChild("s3", fxRFix), fxChild("s3", fxRFix)
	missingAgain.ToolCallID = "call-missing-again"
	f = &fakeReader{spawns: []SpawnRecord{cloud, again, missing, missingAgain}, coordUsage: fxCalls(1, fxOpus, fxLow)}
	rep = fxReport(t, f, fxDescs(t, fxPlan[0]))
	cr := rep.CommentRounds
	if len(rep.Usage.Cloud) != 1 || len(rep.Usage.Missing) != 1 || cr.UsageCloud != 1 || cr.UsageMissing != 1 {
		t.Errorf("usage %+v, rounds missing %d cloud %d", rep.Usage, cr.UsageMissing, cr.UsageCloud)
	}
}
