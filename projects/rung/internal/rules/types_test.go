package rules

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

// testPricing is a price table in the shape the default config carries.
func testPricing() Pricing {
	return Pricing{
		Rates: map[string]Rate{
			"haiku": {Input: 0.10, CachedInput: 0.01, Output: 0.50},
			"sonnet": {Input: 2, CachedInput: 0.10, Output: 10, CacheWrite5m: 2.5, CacheWrite1h: 4,
				Fast: &FastRate{Input: 4, CachedInput: 0.2, Output: 20}},
			"mai-flash": {Input: 0.20, CachedInput: 0.02, Output: 1.20},
		},
		Models: []ModelPrice{
			{Match: "haiku", Rate: "haiku"},
			{Match: "sonnet", Rate: "sonnet"},
			{Match: `mai-code-1\b|mai-flash`, Rate: "mai-flash"},
		},
		Modifiers: PriceModifiers{
			StandardSpeeds: []string{"standard"}, FastSpeeds: []string{"fast"}, StandardGeos: []string{"global"},
			Geos: []GeoPrice{{Geo: "us", Multiplier: 1.1, Rates: []string{"sonnet"}}},
		},
	}
}

// loadFixture decodes testdata/rules.json (the Python selector's rules) strictly and adds a price table.
func loadFixture(t *testing.T) *Rules {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "rules.json"))
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var r Rules
	if err := dec.Decode(&r); err != nil {
		t.Fatalf("rules.json does not decode strictly: %v", err)
	}
	r.Pricing = testPricing()
	return &r
}

func TestFixtureDecodesAndValidates(t *testing.T) {
	r := loadFixture(t)
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(r.Rules) != 21 || r.Ladder[model.ProfileP3b].ModelFamily != model.FamilyOpus {
		t.Fatalf("unexpected rules: %d rules, P3b=%+v", len(r.Rules), r.Ladder[model.ProfileP3b])
	}
	catchAll := r.Rules[len(r.Rules)-1].When
	if catchAll.Kind() != PredicateAll || len(catchAll.All) != 0 {
		t.Fatalf("catch-all predicate = %+v", catchAll)
	}
	r4a, ok := r.RuleByID("R4a")
	if !ok || r4a.When.All[2].Any[0].ValueRef != ValueRefCriticalDomains {
		t.Fatalf("R4a = %+v", r4a)
	}
	if _, ok := r.RuleByID("R99"); ok {
		t.Fatal("unknown rule found")
	}
}

func TestYAMLRoundTrip(t *testing.T) {
	r := loadFixture(t)
	out, err := yaml.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(out))
	dec.KnownFields(true)
	var back Rules
	if err := dec.Decode(&back); err != nil {
		t.Fatalf("YAML does not decode strictly: %v\n%s", err, out)
	}
	if !reflect.DeepEqual(*r, back) {
		t.Fatalf("YAML round trip changed the rules\n%s", out)
	}
}

func TestJSONRoundTrip(t *testing.T) {
	r := loadFixture(t)
	out, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var back Rules
	dec := json.NewDecoder(bytes.NewReader(out))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(*r, back) {
		t.Fatal("JSON round trip changed the rules")
	}
}

func TestYAMLRejectsUnknownKeysAndValues(t *testing.T) {
	tests := map[string]string{
		"unknown key":   "loop_cap: 2\nloop_kap: 3\n",
		"unknown enum":  "effort_order: [low, extreme]\n",
		"unknown field": "rules:\n  - id: R1\n    when: {field: colour, op: eq, value: red}\n",
		"unknown op":    "rules:\n  - id: R1\n    when: {field: depth, op: lt, value: 1}\n",
		"bad value":     "rules:\n  - id: R1\n    when: {field: depth, op: eq, value: {a: 1}}\n",
		"bad list":      "rules:\n  - id: R1\n    when: {field: work_kind, op: in, value: [plan, 3]}\n",
		"profile key":   "ladder:\n  P9: {name: x, model_family: opus, effort: low, escalates_to: human}\n",
	}
	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			dec := yaml.NewDecoder(bytes.NewReader([]byte(input)))
			dec.KnownFields(true)
			var r Rules
			if err := dec.Decode(&r); err == nil {
				t.Fatalf("accepted %q", input)
			}
		})
	}
}
