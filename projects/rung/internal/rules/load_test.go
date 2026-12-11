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

// defaultPricing is the Python audit's price table; it has no cache-write rates.
func defaultPricing() Pricing {
	return Pricing{
		Rates: map[string]Rate{
			"haiku":     {Input: 0.10, CachedInput: 0.01, Output: 0.50},
			"sonnet":    {Input: 2, CachedInput: 0.10, Output: 10},
			"opus":      {Input: 4, CachedInput: 0.20, Output: 20},
			"mai-flash": {Input: 0.20, CachedInput: 0.02, Output: 1.20},
		},
		Models: []ModelPrice{
			{Match: "haiku", Rate: "haiku"},
			{Match: "sonnet", Rate: "sonnet"},
			{Match: "opus", Rate: "opus"},
			{Match: `mai-code-1\b|mai-flash`, Rate: "mai-flash"},
		},
	}
}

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

// claudeCacheWrites are the cache-write rates the default table adds to the Python audit's Claude rows: the
// 5-minute and 1-hour rates from Anthropic's pricing page. Without them cache writes cost the input rate.
var claudeCacheWrites = map[string][2]float64{
	"haiku":  {0.125, 0.20},
	"sonnet": {2.50, 4.00},
	"opus":   {5.00, 8.00},
}

// withCacheWrites is defaultPricing plus claudeCacheWrites.
func withCacheWrites() Pricing {
	p := defaultPricing()
	for key, writes := range claudeCacheWrites {
		rate := p.Rates[key]
		rate.CacheWrite5m, rate.CacheWrite1h = writes[0], writes[1]
		p.Rates[key] = rate
	}
	return p
}

func TestDefaultMatchesFixture(t *testing.T) {
	got := mustLoad(t, "")
	want := loadFixture(t)
	want.Pricing = withCacheWrites()
	gotValue, wantValue := reflect.ValueOf(*got), reflect.ValueOf(*want)
	for i := range gotValue.NumField() {
		name := gotValue.Type().Field(i).Name
		if !reflect.DeepEqual(gotValue.Field(i).Interface(), wantValue.Field(i).Interface()) {
			t.Errorf("%s:\n got %+v\nwant %+v", name, gotValue.Field(i), wantValue.Field(i))
		}
	}
}

func TestDefaultCacheWriteRates(t *testing.T) {
	rates := mustLoad(t, "").Pricing.Rates
	python := defaultPricing().Rates
	for key, rate := range rates {
		t.Run(key, func(t *testing.T) {
			writes, claude := claudeCacheWrites[key]
			if !claude {
				if rate.CacheWrite5m != 0 || rate.CacheWrite1h != 0 {
					t.Errorf("non-Claude row %s must have no cache-write rates: %+v", key, rate)
				}
				return
			}
			if rate.CacheWrite5m != writes[0] || rate.CacheWrite1h != writes[1] {
				t.Errorf("cache writes %v/%v, want %v", rate.CacheWrite5m, rate.CacheWrite1h, writes)
			}
			if rate.CacheWrite5m == rate.Input || rate.CacheWrite1h == rate.Input || rate.CacheWrite5m == rate.CacheWrite1h {
				t.Errorf("cache writes must differ from the input rate and from each other: %+v", rate)
			}
			base := python[key]
			if rate.Input != base.Input || rate.CachedInput != base.CachedInput || rate.Output != base.Output {
				t.Errorf("input, cached and output rates changed: %+v, want %+v", rate, base)
			}
		})
	}
}

func TestDefaultPricingMatches(t *testing.T) {
	tests := []struct {
		model string
		want  string
	}{
		{"claude-haiku-5.5", "haiku"},
		{"claude-sonnet-5.5", "sonnet"},
		{"Claude-Opus-5.5", "opus"},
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
		{"map section is not deep-merged", "pricing:\n  rates: {x: {input: 1, cached_input: 1, output: 1}}\n  models: []\n",
			func(r *Rules) {
				r.Pricing = Pricing{Rates: map[string]Rate{"x": {Input: 1, CachedInput: 1, Output: 1}},
					Models: []ModelPrice{}}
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
