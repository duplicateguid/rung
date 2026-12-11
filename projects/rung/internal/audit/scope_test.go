package audit

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func withScope(sc *ReviewScope) func(*Input) { return func(in *Input) { in.Scope = sc } }

func roundBlocks(rep *Report) map[string][]string {
	out := map[string][]string{}
	for _, r := range rep.CommentRounds.Rounds {
		for _, row := range r.Rows {
			out[r.Round] = append(out[r.Round], row.Block)
		}
	}
	return out
}

func blockIDs(rep *Report) []string {
	var ids []string
	for _, e := range rep.Blocks {
		ids = append(ids, e.ID)
	}
	return ids
}

func TestScopeGroupsRoundsByReviewTimes(t *testing.T) {
	rep := fxReport(t, scopedReader(), scopedDeclared(t), withScope(scopeFixture()))
	cr := rep.CommentRounds
	if cr.Scope != fxPRRef {
		t.Errorf("scope %q", cr.Scope)
	}
	got := roundBlocks(rep)
	want := map[string][]string{
		"1": {"R42-A-taskfiles", "R42-B-hook-config"}, "2": {"R42-E-review-fixes", "R42-closing-review"},
	}
	for round, blocks := range want {
		if !slices.Equal(got[round], blocks) {
			t.Errorf("round %s: %v, want %v", round, got[round], blocks)
		}
	}
	if !near(cr.Rounds[0].Share+cr.Rounds[1].Share, cr.Share) {
		t.Errorf("round shares do not add up")
	}
	if !slices.Equal(blockIDs(rep), []string{fxB1, "R42-A-taskfiles"}) {
		t.Errorf("blocks %v", blockIDs(rep))
	}
	if !strings.Contains(rep.Markdown(), "Scoped to `"+fxPRRef+"`.") {
		t.Error("scope line missing")
	}
}

func TestScopeKeepsAndDropsBlocks(t *testing.T) {
	other := fxTask("t9", "R99-other", BlockFromKickoff)
	other.PromptExcerpt = "Block R99-other\nfix review comments on PR #99"
	b2 := fxHeuristic("s-b2", fxB2)
	b2other := fxHeuristic("s-b2", fxB2)
	b2other.PromptExcerpt = "Block B2-mech\n\nthe fix for PR #99"
	nothingMerged := scopeFixture()
	nothingMerged.MergedTexts = nil
	cases := []struct {
		name   string
		spawns []SpawnRecord
		scope  *ReviewScope
		blocks []string
		status map[string]BlockStatus
	}{
		{"declared block with a session is kept, another PR's fix dropped", []SpawnRecord{b2, other}, scopeFixture(),
			[]string{fxB1, fxB2}, nil},
		{"nothing merged keeps every block", []SpawnRecord{b2}, nothingMerged, []string{fxB1, fxB2},
			map[string]BlockStatus{fxB1: StatusNoSession, fxB2: StatusOK}},
		{"block owned by another PR is dropped", []SpawnRecord{b2other}, scopeFixture(), []string{fxB1}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeReader{spawns: tc.spawns}
			f.addUsage("s-b2", fxCalls(1, fxFlash, fxLow)...)
			rep := fxReport(t, f, fxDescs(t, fxPlan[:2]...), withScope(tc.scope))
			if !slices.Equal(blockIDs(rep), tc.blocks) {
				t.Errorf("blocks %v, want %v", blockIDs(rep), tc.blocks)
			}
			if len(rep.UnmatchedSpawns) != 0 || len(rep.CommentRounds.Rounds) != 0 {
				t.Errorf("unmatched %v, rounds %v", rep.UnmatchedSpawns, rep.CommentRounds.Rounds)
			}
			for id, status := range tc.status {
				if got := blockByID(t, rep, id).Status; got != status {
					t.Errorf("%s: %s, want %s", id, got, status)
				}
			}
		})
	}
}

func TestScopeExcludedSpawns(t *testing.T) {
	other := fxTask("t9", "R99-other", BlockFromKickoff)
	other.PromptExcerpt = "Block R99-other\nfix review comments on PR #99"
	sub := fxCalls(1, fxSonnet, fxMedium)[0]
	sub.Subagent, sub.ParentToolCallID = true, "t9"
	x9 := fxChild("s-x9", "X9-other")
	x9.PromptExcerpt = "Block X9-other\n\nfix for PR #99"
	x8 := fxChild("s-x8", "X8-cloud")
	x8.PromptExcerpt, x8.ExecutionLocation = "Block X8-cloud\n\nfix for PR #99", "cloud"
	usd := 5.0
	billed := fxCalls(1, fxOpus, fxHigh)[0]
	billed.BilledUSD = &usd
	f := &fakeReader{spawns: []SpawnRecord{fxChild("s-b1", fxB1), other, x9, x8}, coordUsage: []UsageRecord{sub}}
	f.addUsage("s-b1", fxCalls(1, fxSonnet, fxMedium)...)
	f.addUsage("s-x9", billed)
	f.addUsage("t9", sub)
	rep := fxReport(t, f, fxDescs(t, fxPlan[0]), withScope(scopeFixture()))
	if got := roleTally(rep, RoleCoordinatorSubagents).Calls; got != 0 {
		t.Errorf("an out-of-scope task agent leaked into the coordinator totals: %d", got)
	}
	ex := rep.ExcludedByScope
	if len(ex.Spawns) != 3 || ex.Calls != 2 || ex.UsageCloud != 1 || len(rep.UnmatchedSpawns) != 0 {
		t.Fatalf("excluded %+v", ex)
	}
	md := rep.Markdown()
	summary := lineWithPrefix(md, "- Excluded by PR scoping")
	if !strings.Contains(summary, "3 spawn(s), $") || !strings.HasSuffix(strings.TrimSpace(summary), "+1 "+cloudUsageText+")") {
		t.Errorf("summary line %q", summary)
	}
	section := strings.Split(strings.Split(md, HeadingExcluded)[1], "\n## ")[0]
	if !strings.Contains(lineWithPrefix(section, "| "+totalLabel), "(+1 "+cloudUsageText+")") {
		t.Errorf("excluded total row missing the cloud note: %q", section)
	}
}

func TestScopeSplitsRepeatedSpawnsByRound(t *testing.T) {
	var spawns []SpawnRecord
	for _, at := range []string{"2026-10-19T20:12:00Z", "2026-10-19T21:05:00Z"} {
		s := fxTask("t-"+at, "R-auth", BlockFromKickoff)
		s.CreatedAt, s.PromptExcerpt = fxAt(at), "Block R-auth\nfix"
		spawns = append(spawns, s)
	}
	rep := fxReport(t, &fakeReader{spawns: spawns}, fxDescs(t, fxPlan[0]), withScope(scopeFixture()))
	got := roundBlocks(rep)
	if !slices.Equal(got["1"], []string{"R-auth"}) || !slices.Equal(got["2"], []string{"R-auth"}) {
		t.Errorf("rounds %v", got)
	}
	if !slices.Equal(rep.CommentRounds.UndeclaredBlocks, []string{"R-auth"}) {
		t.Errorf("undeclared %v", rep.CommentRounds.UndeclaredBlocks)
	}
	section := strings.Split(strings.Split(rep.Markdown(), HeadingCommentRounds)[1], "\n## ")[0]
	if !strings.Contains(section, usageMissingText) || strings.Contains(section, "$0.00") {
		t.Errorf("rounds without usage must say so: %q", section)
	}
}

func TestCommentBlockClassification(t *testing.T) {
	cases := []struct {
		id, prompt string
		want       bool
	}{
		{"X1", "please address the open threads", true},
		{"X1", "Resolve the PR comments", true},
		{"X1", "read-only (no PR comments)", false},
		{"X1", "there are not review comments, but address these two threads", true},
		{"R2-review-fixes", "", true},
		{"R-auth", "", true},
		{"R_docs", "", true},
		{"r1-closing-review", "", true},
		{"Rx-auth", "", false},
		{"C1 review fixes", "", true},
		{fxB1, "", false},
		{"X1", strings.Repeat("\u212a", 10) + " PR comments", true},
		{"X1", strings.Repeat("\u212a", 10) + " not PR comments", false},
	}
	for _, tc := range cases {
		spawns := []SpawnRecord{{PromptExcerpt: tc.prompt}}
		if got := isCommentBlock(tc.id, spawns); got != tc.want {
			t.Errorf("%s %q: %v, want %v", tc.id, tc.prompt, got, tc.want)
		}
	}
}

func TestResolveBlockID(t *testing.T) {
	declared := map[string]bool{"C1-scaffold-core": true, "C2-docs": true, "D1": true, "D-a": true, "D-b": true}
	cases := []struct {
		in, want  string
		ambiguous []string
	}{
		{"C1-scaffold-core", "C1-scaffold-core", nil},
		{"C1", "C1-scaffold-core", nil},
		{"D1-docs-site", "D1", nil},
		{"D", "", []string{"D-a", "D-b"}},
		{"Z9", "", nil},
	}
	for _, tc := range cases {
		got, amb := resolveBlockID(tc.in, declared)
		if got != tc.want || !slices.Equal(amb, tc.ambiguous) {
			t.Errorf("%s: %q %v, want %q %v", tc.in, got, amb, tc.want, tc.ambiguous)
		}
	}
}

func TestRoundOfAndOrder(t *testing.T) {
	sc := scopeFixture()
	cases := []struct {
		at   time.Time
		want string
	}{
		{time.Time{}, roundUnscoped},
		{fxAt("2026-10-19T20:00:00Z"), "0"},
		{fxAt("2026-10-19T20:10:00Z"), "1"},
		{fxAt("2026-10-19T22:00:00Z"), "2"},
	}
	for _, tc := range cases {
		if got := sc.roundOf(SpawnRecord{CreatedAt: tc.at}); got != tc.want {
			t.Errorf("%v: %s, want %s", tc.at, got, tc.want)
		}
	}
	var none *ReviewScope
	if none.roundOf(SpawnRecord{CreatedAt: fxAt("2026-10-19T20:00:00Z")}) != roundUnscoped {
		t.Error("no scope means one unscoped round")
	}
	labels := []string{roundUnscoped, "10", "2", "x"}
	slices.SortFunc(labels, compareRounds)
	if !slices.Equal(labels, []string{"2", "10", roundUnscoped, "x"}) {
		t.Errorf("order %v", labels)
	}
}

func TestScopeKeepsUndeclaredBlocksNamedByMergedPRs(t *testing.T) {
	extra := fxChild("s-x7", "X7-extra")
	sc := scopeFixture()
	sc.MergedTexts = append(sc.MergedTexts, "feat: X7-extra")
	rep := fxReport(t, &fakeReader{spawns: []SpawnRecord{extra}}, fxDescs(t, fxPlan[0]), withScope(sc))
	if len(rep.UnmatchedSpawns) != 1 || len(rep.ExcludedByScope.Spawns) != 0 {
		t.Errorf("unmatched %v, excluded %v", rep.UnmatchedSpawns, rep.ExcludedByScope.Spawns)
	}
}
