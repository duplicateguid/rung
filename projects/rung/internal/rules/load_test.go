package rules

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

// pageRate is a row of Anthropic's model pricing table, in its column order: base input, 5-minute cache writes,
// 1-hour cache writes, cache hits and output.
func pageRate(input, write5m, write1h, hits, output float64) Rate {
	return Rate{Input: input, CacheWrite5m: write5m, CacheWrite1h: write1h, CachedInput: hits, Output: output}
}

// Prompt caching multipliers from the page, relative to the base input rate. They apply on top of fast-mode rates.
const (
	pageWrite5m = 1.25
	pageWrite1h = 2
)

// pageFast is a row of the page's fast-mode table (input and output) with the page's caching multipliers applied
// to the fast input rate; hits is the model's own cache-hit multiplier.
func pageFast(input, output, hits float64) *FastRate {
	return &FastRate{
		Input: input, Output: output, CachedInput: input * hits,
		CacheWrite5m: input * pageWrite5m, CacheWrite1h: input * pageWrite1h,
	}
}

// pricingPage transcribes https://platform.claude.com/docs/en/about-claude/pricing (fetched 2026-12-11) apart
// from default.yaml, so a typo in either fails TestDefaultMatchesFixture. The Python audit had only family rows
// (haiku, sonnet, opus at the 5.5 rates, without cache-write rates); these replace them.
func pricingPage() map[string]Rate {
	haiku55 := pageRate(0.10, 0.125, 0.20, 0.01, 0.50)
	haiku55.LongPrompt = &RateTier{
		AboveInputTokens: 100_000, Input: 0.50, CacheWrite5m: 0.625, CacheWrite1h: 1, CachedInput: 0.05, Output: 2.50,
	}
	opus45 := pageRate(5, 6.25, 10, 0.50, 25)
	opus4 := pageRate(15, 18.75, 30, 1.50, 75)
	sonnet4 := pageRate(3, 3.75, 6, 0.30, 15)
	fable52 := pageRate(8, 10, 16, 0.20, 40)
	fable52.Fast = pageFast(16, 80, 0.025)
	opus55 := pageRate(4, 5, 8, 0.20, 20)
	opus55.Fast = pageFast(8, 40, 0.05)
	opus5 := pageRate(5, 6.25, 10, 0.50, 25)
	opus5.Fast = pageFast(10, 50, 0.1)
	return map[string]Rate{
		"fable-5.2": fable52, "mythos-5.2": fable52,
		"fable-5.1": pageRate(10, 12.50, 20, 0.25, 50), "mythos-5.1": pageRate(10, 12.50, 20, 0.25, 50),
		"fable-5": pageRate(10, 12.50, 20, 1, 50), "mythos-5": pageRate(10, 12.50, 20, 1, 50),
		"opus-5.5": opus55, "opus-5": opus5,
		"opus-4.8": opus45, "opus-4.7": opus45, "opus-4.6": opus45, "opus-4.5": opus45,
		"opus-4.1": opus4, "opus-4": opus4,
		"sonnet-5.5": pageRate(2, 2.50, 4, 0.10, 10), "sonnet-5": pageRate(2, 2.50, 4, 0.20, 10),
		"sonnet-4.6": sonnet4, "sonnet-4.5": sonnet4, "sonnet-4": sonnet4,
		"haiku-5.5": haiku55, "haiku-4.5": pageRate(1, 1.25, 2, 0.10, 5),
	}
}

// mai-flash is the one non-Claude row; it has no cache-write rates.
var maiFlash = Rate{Input: 0.20, CachedInput: 0.02, Output: 1.20}

// noModifiersYAML ends a pricing section with modifiers that list no value.
const noModifiersYAML = "  modifiers: {standard_speeds: [], fast_speeds: [], standard_geos: [], geos: []}\n"

func writeRules(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func mustLoad(t *testing.T, path string) *Rules {
	t.Helper()
	r, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestDefaultMatchesFixture(t *testing.T) {
	got := mustLoad(t, "")
	want := loadFixture(t)
	want.Pricing = got.Pricing
	// The Python selector has no targets; the built-in rules map mai to haiku for Claude Code only.
	want.Targets = map[string]Target{
		"claude":  {Families: map[model.Family]model.Family{model.FamilyMAI: model.FamilyHaiku}},
		"copilot": {Families: map[model.Family]model.Family{}},
	}
	gotValue, wantValue := reflect.ValueOf(*got), reflect.ValueOf(*want)
	for i := range gotValue.NumField() {
		name := gotValue.Type().Field(i).Name
		if !reflect.DeepEqual(gotValue.Field(i).Interface(), wantValue.Field(i).Interface()) {
			t.Errorf("%s:\n got %+v\nwant %+v", name, gotValue.Field(i), wantValue.Field(i))
		}
	}
	rates := pricingPage()
	rates["mai-flash"] = maiFlash
	if !reflect.DeepEqual(got.Pricing.Rates, rates) {
		for key, rate := range got.Pricing.Rates {
			if !reflect.DeepEqual(rate, rates[key]) {
				t.Errorf("rate %s: %+v, want %+v", key, rate, rates[key])
			}
		}
		t.Errorf("rate keys %v, want %d keys", got.Pricing.RateKeys(), len(rates))
	}
	if !reflect.DeepEqual(got.Pricing.Modifiers, pageModifiers()) {
		t.Errorf("modifiers %+v, want %+v", got.Pricing.Modifiers, pageModifiers())
	}
}

// pageModifiers transcribes the page's data residency pricing: US-only inference costs 1.1x on Claude 4.6 and later
// models; global, the default, is standard. "standard" is the speed Claude usage records carry by default.
func pageModifiers() PriceModifiers {
	return PriceModifiers{
		StandardSpeeds: []string{"standard"}, FastSpeeds: []string{"fast"}, StandardGeos: []string{"global"},
		Geos: []GeoPrice{{Geo: "us", Multiplier: 1.1, Rates: []string{
			"fable-5.2", "mythos-5.2", "fable-5.1", "mythos-5.1", "fable-5", "mythos-5", "opus-5.5", "opus-5",
			"opus-4.8", "opus-4.7", "opus-4.6", "sonnet-5.5", "sonnet-5", "sonnet-4.6", "haiku-5.5",
		}}},
	}
}

func TestDefaultCacheWriteRates(t *testing.T) {
	for key, rate := range mustLoad(t, "").Pricing.Rates {
		if _, claude := pricingPage()[key]; !claude {
			if rate.CacheWrite5m != 0 || rate.CacheWrite1h != 0 || rate.LongPrompt != nil {
				t.Errorf("non-Claude row %s must have no cache-write rates or tier: %+v", key, rate)
			}
			continue
		}
		if rate.CacheWrite5m <= rate.Input || rate.CacheWrite1h <= rate.CacheWrite5m {
			t.Errorf("%s: cache writes must cost more than input, 1-hour more than 5-minute: %+v", key, rate)
		}
	}
}

func TestDefaultPricingMatches(t *testing.T) {
	tests := []struct {
		model string
		want  string
	}{
		{"claude-haiku-5.5", "haiku-5.5"},
		{"claude-sonnet-5.5", "sonnet-5.5"},
		{"Claude-Opus-5.5", "opus-5.5"},
		{"claude-opus-4-1-20250805", "opus-4.1"},
		{"claude-opus-4-10", "opus-5.5"},
		{"claude-opus-4-1x", "opus-4.1"},
		{"claude-opus-4.1.2", "opus-5.5"},
		{"mai-code-1", "mai-flash"},
		{"mai-code-1-flash", "mai-flash"},
		{"mai-flash", "mai-flash"},
		{"mai-code-2", ""},
		{"mai-code-10", ""},
		{"unknown-model", ""},
	}
	pricing := mustLoad(t, "").Pricing
	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			key, _, ok := pricing.RateFor(tt.model)
			if key != tt.want || ok != (tt.want != "") {
				t.Errorf("RateFor = %q, %v, want %q", key, ok, tt.want)
			}
		})
	}
}

func TestRateForPrompt(t *testing.T) {
	tier := &RateTier{AboveInputTokens: 10, Input: 5, CachedInput: 0.5, Output: 25, CacheWrite5m: 6, CacheWrite1h: 7}
	rate := Rate{Input: 1, CachedInput: 0.1, Output: 5, LongPrompt: tier}
	if got := rate.ForPrompt(10); got != (Rate{Input: 1, CachedInput: 0.1, Output: 5}) {
		t.Errorf("at the threshold: %+v", got)
	}
	want := Rate{Input: 5, CachedInput: 0.5, Output: 25, CacheWrite5m: 6, CacheWrite1h: 7}
	if got := rate.ForPrompt(11); got != want {
		t.Errorf("over the threshold: %+v", got)
	}
	if got := (Rate{Input: 1}).ForPrompt(1 << 40); got != (Rate{Input: 1}) {
		t.Errorf("no tier: %+v", got)
	}
}

func TestForCall(t *testing.T) {
	pricing := testPricing()
	sonnet, haiku := pricing.Rates["sonnet"], pricing.Rates["haiku"]
	tiered := haiku
	tiered.LongPrompt = &RateTier{AboveInputTokens: 1, Input: 9, CachedInput: 9, Output: 9}
	tiered.Fast = &FastRate{Input: 3, CachedInput: 0.3, Output: 15, CacheWrite5m: 4, CacheWrite1h: 6}
	fastSonnet := Rate{Input: 4, CachedInput: 0.2, Output: 20}
	tests := []struct {
		name, key  string
		rate       Rate
		speed, geo string
		want       CallRate
		err        string
	}{
		{name: "unrecorded", key: "sonnet", rate: sonnet, want: CallRate{Rate: sonnet, Multiplier: 1}},
		{name: "standard global", key: "sonnet", rate: sonnet, speed: "standard", geo: "global",
			want: CallRate{Rate: sonnet, Multiplier: 1}},
		{name: "fast", key: "sonnet", rate: sonnet, speed: "fast", want: CallRate{Rate: fastSonnet, Multiplier: 1}},
		{name: "fast in the US", key: "sonnet", rate: sonnet, speed: "fast", geo: "us",
			want: CallRate{Rate: fastSonnet, Multiplier: 1.1}},
		{name: "fast drops the tier", key: "haiku", rate: tiered, speed: "fast",
			want: CallRate{Rate: Rate{Input: 3, CachedInput: 0.3, Output: 15, CacheWrite5m: 4, CacheWrite1h: 6},
				Multiplier: 1}},
		{name: "no fast rate", key: "haiku", rate: haiku, speed: "fast", err: `rate "haiku" has no fast-mode price`},
		{name: "unknown speed", key: "sonnet", rate: sonnet, speed: "turbo",
			err: `speed "turbo" is not in the price table`},
		{name: "unknown geo", key: "sonnet", rate: sonnet, geo: "eu",
			err: `inference geo "eu" is not in the price table`},
		{name: "geo not on the rate", key: "haiku", rate: haiku, geo: "us",
			err: `inference geo "us" has no price for rate "haiku"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := pricing.ForCall(tt.key, tt.rate, tt.speed, tt.geo)
			if tt.err != "" {
				if err == nil || err.Error() != tt.err || got != (CallRate{}) {
					t.Fatalf("ForCall = %+v, %v, want error %q", got, err, tt.err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("ForCall = %+v, %v, want %+v", got, err, tt.want)
			}
		})
	}
}

func TestLoadLongPromptTier(t *testing.T) {
	section := func(tier string) string {
		return "pricing:\n  rates:\n    x: {input: 1, cached_input: 0.1, output: 5" + tier + "}\n" +
			"  models: [{match: x, rate: x}]\n" + noModifiersYAML
	}
	r := mustLoad(t, writeRules(t, section("")))
	if r.Pricing.Rates["x"].LongPrompt != nil {
		t.Error("an omitted tier must stay nil, not become zeros")
	}
	r = mustLoad(t, writeRules(t, section(", long_prompt: {above_input_tokens: 9, input: 2, cached_input: 0.2, output: 9}")))
	if got := r.Pricing.Rates["x"].LongPrompt; got == nil || *got != (RateTier{AboveInputTokens: 9, Input: 2,
		CachedInput: 0.2, Output: 9}) {
		t.Errorf("tier %+v", got)
	}
	rejects := map[string]string{
		", long_prompt: null": "rules.pricing.rates.x.long_prompt: must not be null",
		", long_prompt: {}":   "rules.pricing.rates.x.long_prompt: missing required key 'above_input_tokens'",
		", long_prompt: {above_input_tokens: 9, input: 2, cached_input: 0.2, output: 9, extra: 1}": "unexpected field 'extra'",
		", long_prompt: {above_input_tokens: 0, input: 2, cached_input: 0.2, output: 9}":           "must be at least 1",
		", long_prompt: {above_input_tokens: 9, input: , cached_input: 0.2, output: 9}":            "input: must not be null",
	}
	for tier, want := range rejects {
		if _, err := Load(writeRules(t, section(tier))); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", tier, err, want)
		}
	}
}

func TestLoadOverrides(t *testing.T) {
	tests := []struct {
		name    string
		content string
		change  func(r *Rules)
	}{
		{"empty file", "", func(*Rules) {}},
		{"comments only", "# nothing\n", func(*Rules) {}},
		{"null document", "---\nnull\n", func(*Rules) {}},
		{"empty mapping", "{}\n", func(*Rules) {}},
		{"scalar section", "loop_cap: 5\n", func(r *Rules) { r.LoopCap = 5 }},
		{"unquoted version keeps its text", "version: 1.0\n", func(r *Rules) { r.Version = "1.0" }},
		{"list section is replaced", "critical_domains: [billing]\n",
			func(r *Rules) { r.CriticalDomains = []model.RiskDomain{model.RiskDomain("billing")} }},
		{"map section is not deep-merged",
			"pricing:\n  rates: {x: {input: 1, cached_input: 1, output: 1}}\n  models: []\n" + noModifiersYAML,
			func(r *Rules) {
				r.Pricing = Pricing{Rates: map[string]Rate{"x": {Input: 1, CachedInput: 1, Output: 1}},
					Models: []ModelPrice{}, Modifiers: PriceModifiers{StandardSpeeds: []string{},
						FastSpeeds: []string{}, StandardGeos: []string{}, Geos: []GeoPrice{}}}
			}},
		{"aliases within the file",
			"review_when_code_profiles: &p [P4]\nexecution: {cloud_enabled: true, cloud_profiles: *p, " +
				"cloud_patterns: [single], cloud_excluded_work_kinds: []}\n",
			func(r *Rules) {
				r.ReviewWhenCodeProfiles = []model.Profile{model.ProfileP4}
				r.Execution.CloudProfiles = []model.Profile{model.ProfileP4}
				r.Execution.CloudExcludedWorkKinds = []model.WorkKind{}
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := mustLoad(t, "")
			tt.change(want)
			if got := mustLoad(t, writeRules(t, tt.content)); !reflect.DeepEqual(got, want) {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestLoadRejects(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{"partial section", "unit_rules: {pr_target_placeholder: main}\n",
			"rules.unit_rules: missing required key 'child_session_work_kinds'"},
		{"null section", "escalation:\n", "rules.escalation: must not be null"},
		{"null list", "critical_domains:\n", "rules.critical_domains: must not be null"},
		{"null int", "loop_cap: ~\n", "rules.loop_cap: must not be null"},
		{"null bool", "execution: {cloud_enabled: , cloud_profiles: [], cloud_patterns: [], " +
			"cloud_excluded_work_kinds: []}\n", "rules.execution.cloud_enabled: must not be null"},
		{"null optional section", "pricing: null\n", "rules.pricing: must not be null"},
		{"unknown section", "colour: red\n", "rules: unexpected field 'colour'"},
		{"unknown nested key", "execution: {cloud_enabled: true, cloud_profiles: [], cloud_patterns: [], " +
			"cloud_excluded_work_kinds: [], region: eu}\n", "rules.execution: unexpected field 'region'"},
		{"unknown enum value", "critical_domains: [weather]\n", "weather"},
		{"wrong type", "loop_cap: many\n", "line 1: cannot unmarshal"},
		{"invalid merged rules", "loop_cap: -1\n", "rules.loop_cap: -1 must not be negative"},
		{"emptied ladder", "ladder: {}\n", "rules.ladder: must not be empty"},
		{"not a mapping", "- a\n", "cannot unmarshal !!seq"},
		{"syntax error", "a: [\n", "rules: yaml:"},
		{"duplicate section", "loop_cap: 1\nloop_cap: 2\n", "already defined"},
		{"second document", "loop_cap: 1\n---\nloop_cap: 2\n", "expected a single YAML document"},
		{"broken second document", "loop_cap: 1\n---\na: [\n", "expected a single YAML document"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeRules(t, tt.content)
			_, err := Load(path)
			if err == nil || !strings.Contains(err.Error(), tt.want) || !strings.HasPrefix(err.Error(), path) {
				t.Fatalf("error = %v, want path and %q", err, tt.want)
			}
			var invalid *model.ValidationError
			if !errors.As(err, &invalid) {
				t.Errorf("error %v is not a ValidationError", err)
			}
		})
	}
}

func TestLoadMissingFile(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "absent.yaml"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("error = %v, want fs.ErrNotExist", err)
	}
}

func TestDefaultYAMLIsACopy(t *testing.T) {
	data := DefaultYAML()
	data[0] = '!'
	if DefaultYAML()[0] == '!' {
		t.Fatal("DefaultYAML exposes the embedded bytes")
	}
	if !reflect.DeepEqual(mustLoad(t, writeRules(t, string(DefaultYAML()))), mustLoad(t, "")) {
		t.Fatal("writing out the defaults changes the rules")
	}
}
