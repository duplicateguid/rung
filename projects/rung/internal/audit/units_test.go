package audit

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

func TestFamilyOf(t *testing.T) {
	cases := map[string]string{
		"claude-opus-5.5": "opus", "claude-sonnet-5": "sonnet", "claude-haiku-5.5": "haiku", fxFlash: "mai",
		fxCode2: "mai", "mai-code-2-flash": "mai", "MAI-FLASH-x": "mai", fxGPT: "", "": "",
	}
	for id, want := range cases {
		got, ok := FamilyOf(id)
		if string(got) != want || ok != (want != "") {
			t.Errorf("%q: %q %v, want %q", id, got, ok, want)
		}
	}
}

func TestTableCost(t *testing.T) {
	r := fxRules(t)
	call := UsageRecord{InputTokens: fxMillion, CacheReadTokens: fxMillion / 2, OutputTokens: fxMillion / 10}
	want := map[string]float64{
		// A million-token prompt is over the Haiku 5.5 long-prompt threshold: 0.50 input, 0.05 cached, 2.50 output.
		fxHaiku: 0.25 + 0.025 + 0.25, fxSonnet: 1.0 + 0.05 + 1.0, fxOpus: 2.0 + 0.1 + 2.0, fxFlash: 0.1 + 0.01 + 0.12,
	}
	for id, cost := range want {
		call.Model = id
		if got := callCost(r.Pricing, call); !near(got.cost, cost) || !near(got.table, cost) || !got.priced {
			t.Errorf("%s: %+v, want %v", id, got, cost)
		}
	}
	capped := tableCost(rules.Rate{CachedInput: 0.2}, UsageRecord{InputTokens: 100, CacheReadTokens: 500})
	if !near(capped, 100*0.2/fxMillion) {
		t.Errorf("cache reads beyond input are capped: %v", capped)
	}
	writes := UsageRecord{CacheWrite5mTokens: fxMillion, CacheWrite1hTokens: fxMillion}
	if got := tableCost(rules.Rate{Input: 2, CacheWrite1h: 4}, writes); !near(got, 6) {
		t.Errorf("cache writes: %v, want 6 (5m at the input rate, 1h at its own)", got)
	}
	for _, id := range []string{fxCode2, fxGPT} {
		if callCost(r.Pricing, UsageRecord{Model: id, InputTokens: 1}).priced {
			t.Errorf("%s must be unpriced", id)
		}
	}
}

func TestDefaultCacheWritesAreNotInputPriced(t *testing.T) {
	pricing := fxRules(t).Pricing
	cases := []struct {
		model           string
		input, w5m, w1h float64
	}{
		{fxSonnet, 2.00, 2.50, 4.00},
		{fxOpus, 4.00, 5.00, 8.00},
		{"claude-opus-4-1-20250805", 15.00, 18.75, 30.00},
	}
	const tokens = fxMillion / 20 // under every long-prompt threshold
	for _, tc := range cases {
		five := callCost(pricing, UsageRecord{Model: tc.model, CacheWrite5mTokens: tokens}).cost * 20
		hour := callCost(pricing, UsageRecord{Model: tc.model, CacheWrite1hTokens: tokens}).cost * 20
		if !near(five, tc.w5m) || !near(hour, tc.w1h) || near(five, tc.input) || near(hour, five) {
			t.Errorf("%s: 5m %v, 1h %v; want %v and %v, not the input rate %v", tc.model, five, hour, tc.w5m,
				tc.w1h, tc.input)
		}
	}
	flash := UsageRecord{Model: fxFlash, CacheWrite5mTokens: fxMillion, CacheWrite1hTokens: fxMillion}
	if got := callCost(pricing, flash).cost; !near(got, 0.40) {
		t.Errorf("a row without cache-write rates prices writes at its input rate: %v, want 0.40", got)
	}
}

func TestDefaultRatesPerModelVersion(t *testing.T) {
	pricing := fxRules(t).Pricing
	cases := []struct {
		model, key string
		input      float64
	}{
		{"claude-opus-5.5", "opus-5.5", 4},
		{"claude-opus-5", "opus-5", 5},
		{"claude-opus-5-20261001", "opus-5", 5},
		{"claude-opus-4.8", "opus-4.8", 5},
		{"claude-opus-4-7", "opus-4.7", 5},
		{"claude-opus-4-6[1m]", "opus-4.6", 5},
		{"claude-opus-4-5-20251101", "opus-4.5", 5},
		{"claude-opus-4-1-20250805", "opus-4.1", 15},
		{"claude-opus-4-20250514", "opus-4", 15},
		{"claude-opus-4", "opus-4", 15},
		{"claude-opus-4-10", "opus-5.5", 4},
		{"claude-sonnet-5.5", "sonnet-5.5", 2},
		{"claude-sonnet-5", "sonnet-5", 2},
		{"claude-sonnet-4-6", "sonnet-4.6", 3},
		{"claude-sonnet-4.5-thinking", "sonnet-4.5", 3},
		{"claude-sonnet-4-5@20250929", "sonnet-4.5", 3},
		{"claude-sonnet-4-20250514", "sonnet-4", 3},
		{"claude-haiku-5.5", "haiku-5.5", 0.10},
		{"claude-haiku-4-5-20251001", "haiku-4.5", 1},
		{"claude-fable-5-2", "fable-5.2", 8},
		{"claude-mythos-5.1", "mythos-5.1", 10},
		{"claude-fable-5", "fable-5", 10},
		{"claude-haiku-9", "haiku-5.5", 0.10},
	}
	for _, tc := range cases {
		key, rate, ok := pricing.RateFor(tc.model)
		if !ok || key != tc.key || rate.Input != tc.input {
			t.Errorf("%s: %q %v %v, want %q at %v", tc.model, key, rate.Input, ok, tc.key, tc.input)
		}
	}
	_, sonnet5, _ := pricing.RateFor("claude-sonnet-5")
	if sonnet5.CachedInput != 0.20 {
		t.Errorf("Sonnet 5 cache hits cost 0.20, got %v", sonnet5.CachedInput)
	}
}

func TestLongPromptTier(t *testing.T) {
	pricing := fxRules(t).Pricing
	const threshold = 100_000
	cases := []struct {
		name string
		call UsageRecord
		cost float64
	}{
		{"at the threshold", UsageRecord{InputTokens: threshold, OutputTokens: threshold}, 0.10*0.1 + 0.50*0.1},
		{"one token over", UsageRecord{InputTokens: threshold + 1}, (threshold + 1) * 0.50 / fxMillion},
		{"cache reads count", UsageRecord{InputTokens: threshold + 1, CacheReadTokens: threshold},
			(1*0.50 + threshold*0.05) / fxMillion},
		{"cache writes count", UsageRecord{InputTokens: threshold, CacheWrite1hTokens: 1},
			(threshold*0.50 + 1*1.00) / fxMillion},
		{"aggregated records keep the base rate", UsageRecord{InputTokens: 3 * threshold, Calls: 3},
			3 * threshold * 0.10 / fxMillion},
	}
	for _, tc := range cases {
		tc.call.Model = fxHaiku
		got := callCost(pricing, tc.call)
		if !near(got.cost, tc.cost) || got.untiered != tc.call.Aggregated() {
			t.Errorf("%s: %+v, want %v", tc.name, got, tc.cost)
		}
	}
	usd := 1.0
	billed := callCost(pricing, UsageRecord{Model: fxHaiku, Calls: 2, BilledUSD: &usd})
	if billed.untiered || billed.cost != 1 {
		t.Errorf("a billed aggregate needs no tier: %+v", billed)
	}
}

func TestAggregatedUsageIsNoted(t *testing.T) {
	f := &fakeReader{spawns: []SpawnRecord{fxChild("s1", fxB3)}}
	f.addUsage("s1", UsageRecord{Model: fxHaiku, Effort: fxLow, InputTokens: 300_000, Calls: 3})
	f.addUsage("s1", UsageRecord{Model: fxSonnet, Effort: fxLow, InputTokens: 300_000, Calls: 3})
	rep := fxReport(t, f, fxDescs(t, fxPlan[2]))
	if rep.Blocks[0].Calls != 6 || !slices.Equal(rep.UntieredModels, []string{fxHaiku}) {
		t.Errorf("calls %d, untiered %v", rep.Blocks[0].Calls, rep.UntieredModels)
	}
	if !strings.Contains(rep.Markdown(), fxHaiku+": some usage records sum several calls") {
		t.Error("the untiered note is missing")
	}
}

func TestCallModifiers(t *testing.T) {
	pricing := fxRules(t).Pricing
	const tenth = fxMillion / 10
	plain := UsageRecord{Model: fxOpus, InputTokens: tenth, OutputTokens: tenth}
	cached := UsageRecord{Model: fxOpus, InputTokens: tenth, CacheReadTokens: tenth, CacheWrite5mTokens: tenth,
		CacheWrite1hTokens: tenth}
	long := UsageRecord{Model: fxHaiku, InputTokens: 2 * fxMillion / 10}
	usd := 0.5
	with := func(u UsageRecord, speed, geo string) UsageRecord {
		u.Speed, u.InferenceGeo = speed, geo
		return u
	}
	cases := []struct {
		name     string
		call     UsageRecord
		cost     float64
		unpriced string
	}{
		{"standard and global", with(plain, "standard", "global"), 0.1*4 + 0.1*20, ""},
		{"fast", with(plain, "fast", ""), 0.1*8 + 0.1*40, ""},
		{"us", with(plain, "", "us"), (0.1*4 + 0.1*20) * 1.1, ""},
		{"fast in the us", with(plain, "fast", "us"), (0.1*8 + 0.1*40) * 1.1, ""},
		{"caching multipliers on fast rates", with(cached, "fast", ""), 0.1*0.40 + 0.1*10 + 0.1*16, ""},
		{"us on a long prompt", with(long, "", "us"), 0.2 * 0.50 * 1.1, ""},
		{"us on an aggregate", with(UsageRecord{Model: fxHaiku, InputTokens: 3 * tenth, Calls: 3}, "", "us"),
			0.3 * 0.10 * 1.1, ""},
		{"fast without a fast rate", with(long, "fast", ""), 0, `rate "haiku-5.5" has no fast-mode price`},
		{"us before 4.6", with(UsageRecord{Model: "claude-opus-4-5", InputTokens: 1}, "", "us"), 0,
			`inference geo "us" has no price for rate "opus-4.5"`},
		{"unknown speed", with(plain, "turbo", ""), 0, `speed "turbo" is not in the price table`},
		{"unknown geo", with(plain, "", "eu"), 0, `inference geo "eu" is not in the price table`},
		{"billed wins", UsageRecord{Model: fxHaiku, Speed: "fast", BilledUSD: &usd}, 0.5, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := callCost(pricing, tc.call)
			if !near(got.cost, tc.cost) || got.unpricedTerms != tc.unpriced || got.priced != (tc.unpriced == "") {
				t.Errorf("%+v, want cost %v, unpriced %q", got, tc.cost, tc.unpriced)
			}
		})
	}
}

func TestUnpricedCallsAreNoted(t *testing.T) {
	f := &fakeReader{spawns: []SpawnRecord{fxChild("s1", fxB3)}}
	f.addUsage("s1", UsageRecord{Model: fxHaiku, Effort: fxLow, InputTokens: 10, Speed: "fast"})
	f.addUsage("s1", UsageRecord{Model: fxHaiku, Effort: fxLow, InputTokens: 10, InferenceGeo: "eu"})
	f.addUsage("s1", UsageRecord{Model: fxHaiku, Effort: fxLow, InputTokens: 10, InferenceGeo: "eu"})
	rep := fxReport(t, f, fxDescs(t, fxPlan[2]))
	want := []string{
		fxHaiku + `: inference geo "eu" is not in the price table`,
		fxHaiku + `: rate "haiku-5.5" has no fast-mode price`,
	}
	if !slices.Equal(rep.UnpricedCalls, want) || len(rep.UnpricedModels) != 0 || rep.Blocks[0].Cost != 0 {
		t.Errorf("unpriced calls %v, models %v, cost %v", rep.UnpricedCalls, rep.UnpricedModels, rep.Blocks[0].Cost)
	}
	if !strings.Contains(rep.Markdown(), "- Unpriced calls ("+want[0]+"; "+want[1]+")") {
		t.Errorf("the unpriced-calls note is missing:\n%s", rep.Markdown())
	}
}

func TestExpectations(t *testing.T) {
	r := fxRules(t)
	pairs := func(over map[string]any) []Pair {
		exp, err := expect(fxDescs(t, fxBlock("x", over))[0], r, "", model.RootPath)
		if err != nil {
			t.Fatal(err)
		}
		return exp.allowed()
	}
	p := func(family, effort string) Pair { return Pair{Family: family, Effort: effort} }
	cases := []struct {
		name string
		over map[string]any
		want []Pair
	}{
		{"single", nil, []Pair{p("sonnet", fxMedium)}},
		{"mechanical", fxPlan[1], []Pair{p("mai", fxLow)}},
		{"explore", fxPlan[2], []Pair{p("haiku", fxLow)}},
		{"review policy", fxPlan[3], []Pair{p("opus", fxHigh), p("sonnet", fxHigh), p("sonnet", fxMedium)}},
		{"review loop", fxPlan[4], []Pair{p("opus", fxHigh), p("opus", fxLow), p("sonnet", fxMedium)}},
		{"independent review", map[string]any{"work_kind": "docs", "writes_code": false, "verifier": "human_read",
			"novelty": "pattern_exists"}, []Pair{p("opus", fxMedium), p("sonnet", fxMedium)}},
		{"refine spec expects no spawn", map[string]any{"spec_precision": "ambiguous"}, []Pair{}},
	}
	for _, tc := range cases {
		if got := pairs(tc.over); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
	exp, err := expect(fxDescs(t, fxBlock("u0", map[string]any{"user_override": map[string]any{"profile": "P4"}}))[0],
		r, "", model.RootPath)
	if err != nil || !exp.hasOverride || exp.pairs[p("opus", fxHigh)] == "" {
		t.Errorf("override: %+v %v", exp, err)
	}
}

func TestSelectionErrorsAreInvalidInput(t *testing.T) {
	r := fxRules(t)
	r.Rules = nil
	_, err := BuildReport(Input{Reader: &fakeReader{}, Blocks: fxDescs(t, fxPlan[0]), Rules: r})
	var invalid *model.ValidationError
	if !errors.As(err, &invalid) || invalid.Path != "$[0]" {
		t.Errorf("error %v", err)
	}
	if _, err := reviewPair(fxDescs(t, fxPlan[0])[0], r, ""); err == nil {
		t.Error("review selection must fail without rules")
	}
}

func TestBuildReportErrors(t *testing.T) {
	cases := []struct {
		name   string
		reader *fakeReader
	}{
		{"spawns", &fakeReader{spawnsErr: errFixture}},
		{"coordinator usage", &fakeReader{coordErr: errFixture}},
		{"block usage", &fakeReader{spawns: []SpawnRecord{fxChild("s1", fxB1)}, usageErr: errFixture}},
		{"unmatched usage", &fakeReader{spawns: []SpawnRecord{fxChild("s1", "Z9")}, usageErr: errFixture}},
	}
	for _, tc := range cases {
		_, err := BuildReport(Input{Reader: tc.reader, Blocks: fxDescs(t, fxPlan[0]), Rules: fxRules(t)})
		if !errors.Is(err, errFixture) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	other := fxChild("s9", "X9")
	other.PromptExcerpt = "Block X9\nPR #99"
	scoped := &fakeReader{spawns: []SpawnRecord{other}, usageErr: errFixture}
	_, err := BuildReport(Input{Reader: scoped, Blocks: fxDescs(t, fxPlan[0]), Rules: fxRules(t), Scope: scopeFixture()})
	if !errors.Is(err, errFixture) {
		t.Errorf("excluded usage: %v", err)
	}
	b := newBuilder(Input{Reader: &fakeReader{usageErr: errFixture}, Rules: fxRules(t)})
	if _, err := b.commentRounds(spawnPlan{spawns: []SpawnRecord{fxChild("s", fxRFix)}}, 0); !errors.Is(err, errFixture) {
		t.Errorf("comment usage: %v", err)
	}
	if _, err := BuildReport(Input{}); !errors.Is(err, errNoInput) {
		t.Errorf("empty input: %v", err)
	}
}

func TestUsageIsReadOncePerSpawn(t *testing.T) {
	f := &fakeReader{spawns: []SpawnRecord{fxChild("s1", fxRFix)}}
	f.addUsage("s1", fxCalls(1, fxSonnet, fxMedium)...)
	fxReport(t, f, fxDescs(t, fxPlan[0]))
	if f.usageCalled != 1 {
		t.Errorf("usage read %d times", f.usageCalled)
	}
}

func TestParseBlocks(t *testing.T) {
	plan := fxBlock("PLAN", map[string]any{"work_kind": "plan", "writes_code": false})
	bad := map[string]string{
		"not an array":     `{"id": "x"}`,
		"no id":            `[{"work_kind": "docs"}]`,
		"duplicate":        mustJSON(t, []map[string]any{fxBlock("A", nil), fxBlock("A", nil)}),
		"mistyped":         mustJSON(t, []map[string]any{fxBlock("A", map[string]any{"depth": "x"})}),
		"plan writes code": mustJSON(t, []map[string]any{fxBlock("P", map[string]any{"work_kind": "plan"})}),
		"invalid JSON":     `[`,
		"plan decomposition": mustJSON(t, []map[string]any{fxBlock("P", map[string]any{"work_kind": "plan",
			"writes_code": false, "user_override": map[string]any{"pattern": "decompose"}})}),
	}
	for name, data := range bad {
		var invalid *model.ValidationError
		if _, err := ParseBlocks([]byte(data)); !errors.As(err, &invalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	annotated := fxBlock("A", map[string]any{"resolved_model": fxSonnet, "pr": 5, "profile": "P2L"})
	descs, err := ParseBlocks([]byte(mustJSON(t, []map[string]any{annotated, plan})))
	if err != nil || len(descs) != 2 {
		t.Errorf("annotated blocks: %v", err)
	}
	if _, err := ParseBlocks([]byte(mustJSON(t, []map[string]any{fxBlock("A", nil), fxBlock("A", nil)}))); err == nil ||
		!strings.Contains(err.Error(), "duplicate block ids: A") {
		t.Errorf("duplicate message: %v", err)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestParseOverrides(t *testing.T) {
	data := `[{"id": "B1", "model_family": "opus", "reason": "r"}, {"id": "B1", "model_family": "opus"},
		"text", {"id": 5, "model_family": "opus", "reason": "r"}, {"id": "B2", "model_family": "mai", "effort": "low",
		"reason": "r"}]`
	got, err := ParseOverrides([]byte(data))
	want := []Override{{ID: "B1", Family: "opus", Reason: "r"}, {ID: "B2", Family: "mai", Effort: fxLow, Reason: "r"}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("%v %v", got, err)
	}
	for _, bad := range []string{`{"not": "an array"}`, `null`, `[`} {
		if _, err := ParseOverrides([]byte(bad)); err == nil {
			t.Errorf("%s must be rejected", bad)
		}
	}
}

func TestLoadFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	blocks := write("blocks.json", mustJSON(t, fxPlan))
	if descs, err := LoadBlocks(blocks); err != nil || len(descs) != len(fxPlan) {
		t.Errorf("blocks: %v", err)
	}
	overrides := write("overrides.json", `[{"id": "B1", "model_family": "opus", "reason": "r"}]`)
	if got, err := LoadOverrides(overrides); err != nil || len(got) != 1 {
		t.Errorf("overrides: %v %v", got, err)
	}
	if got, err := LoadOverrides(""); err != nil || got != nil {
		t.Errorf("no overrides file: %v %v", got, err)
	}
	missing := filepath.Join(dir, "missing.json")
	for _, load := range []func(string) error{
		func(p string) error { _, err := LoadBlocks(p); return err },
		func(p string) error { _, err := LoadOverrides(p); return err },
	} {
		if err := load(missing); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("missing file: %v", err)
		}
		var invalid *model.ValidationError
		if err := load(write("bad.json", `{}`)); !errors.As(err, &invalid) || !strings.Contains(err.Error(), "bad.json") {
			t.Errorf("bad file: %v", err)
		}
	}
}

func TestMarkdownStructure(t *testing.T) {
	f := cleanReader()
	odd := fxHeuristic("s-z", "Z9|odd")
	odd.BlockSource = BlockFromLegacy
	f.spawns = append(f.spawns, fxHeuristic("s-r1", "R1-fixes"), odd)
	f.skipped = []string{"other-child"}
	rep := fxReport(t, f, fxDescs(t, fxPlan...))
	md := rep.Markdown()
	if !strings.HasPrefix(md, reportTitle+"\n\n- Coordinator: `"+fxCoord+"` (coordinator coord-00)") {
		t.Errorf("summary start: %q", md[:120])
	}
	headings := []string{HeadingUnmatched, HeadingMismatches, HeadingCommentRounds, HeadingSpawnCalls, HeadingNoSession,
		HeadingUsageMissing, HeadingExcluded, HeadingR4b, HeadingPerBlock, HeadingTotals, HeadingNotes,
		"### By model and effort", "### By role", "Result: FAIL", `Z9\|odd`, legacyNote, "1 Block session(s) skipped"}
	for _, h := range headings {
		if !strings.Contains(md, h) {
			t.Errorf("markdown lacks %q", h)
		}
	}
	r4b := strings.Split(strings.Split(md, HeadingR4b)[1], "\n## ")[0]
	if !strings.Contains(r4b, fxB4) {
		t.Errorf("R4b section %q", r4b)
	}
	if strings.Index(md, "\n## ") < strings.Index(md, "- Result:") {
		t.Error("the summary must precede every section")
	}
	one := &fakeReader{spawns: []SpawnRecord{fxChild("s1", fxB1)}, coordUsage: fxCalls(1, fxOpus, fxMedium)}
	one.addUsage("s1", fxCalls(1, fxSonnet, fxMedium)...)
	clean := fxReport(t, one, fxDescs(t, fxPlan[0]))
	if md := clean.Markdown(); !strings.Contains(md, "Result: PASS") || strings.Contains(md, HeadingNotes) {
		t.Error("a clean report passes and has no notes")
	}
}

func TestReportJSON(t *testing.T) {
	newRep := func() *Report { return fxReport(t, cleanReader(), fxDescs(t, fxPlan...)) }
	a, err := newRep().JSON()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := newRep().JSON()
	if string(a) != string(b) {
		t.Error("JSON output is not deterministic")
	}
	var decoded map[string]any
	if err := json.Unmarshal(a, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"summary", "blocks", "unmatched_spawns", "pr_comment_rounds", "totals", "exit_code",
		"excluded_by_pr_scope", "usage", "unpriced_models"} {
		if _, ok := decoded[key]; !ok {
			t.Errorf("JSON lacks %q", key)
		}
	}
}

func TestCoordinatorLabel(t *testing.T) {
	id := "0a1b2c3d-0000-4000-8000-000000000000"
	cases := map[string]string{
		`{"agent":"coordinator"}`: "coordinator 0a1b2c3d", "": "coordinator 0a1b2c3d", "[x]": "coordinator 0a1b2c3d",
		" Fleet plan ": "Fleet plan",
	}
	for summary, want := range cases {
		if got := coordinatorLabel(Coordinator{ID: id, Summary: summary}); got != want {
			t.Errorf("%q: %q, want %q", summary, got, want)
		}
	}
	if got := coordinatorLabel(Coordinator{ID: "abc"}); got != "coordinator abc" {
		t.Errorf("short id: %q", got)
	}
}

func TestCostText(t *testing.T) {
	cases := []struct {
		cost                  float64
		calls, missing, cloud int
		want                  string
	}{
		{4.1, 2, 0, 1, "$4.10 (+1 " + cloudUsageText + ")"},
		{4.1, 2, 2, 1, "$4.10 (+2 missing, +1 " + cloudUsageText + ")"},
		{4.1, 2, 2, 0, "$4.10 (+2 missing)"},
		{0, 0, 0, 2, cloudUsageText},
		{0, 0, 1, 1, usageMissingText + " (+1 " + cloudUsageText + ")"},
		{0, 0, 0, 0, "$0.00"},
	}
	for _, tc := range cases {
		if got := costText(tc.cost, tc.calls, tc.missing, tc.cloud); got != tc.want {
			t.Errorf("%+v: %q", tc, got)
		}
	}
}

func TestNumberFormats(t *testing.T) {
	cases := map[string]string{
		money(1234567.891): "$1,234,567.89", money(0): "$0.00", money(-12.5): "-$12.50", money(999.999): "$1,000.00",
		decimal1(1234.56): "1,234.6", decimal1(-3): "-3.0", percent(0.1234): "12.3%", cell("a|b\nc"): `a\|b c`,
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}
