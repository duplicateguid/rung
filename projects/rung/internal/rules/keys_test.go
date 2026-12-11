package rules

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// fixtureDoc is testdata/rules.json decoded generically.
func fixtureDoc(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "rules.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func section(doc map[string]any, keys ...string) map[string]any {
	for _, k := range keys {
		doc = doc[k].(map[string]any)
	}
	return doc
}

func TestDecodeRejectsMissingAndUnknownKeys(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(doc map[string]any)
		want   string
	}{
		{"loop_cap", func(d map[string]any) { delete(d, "loop_cap") }, "rules: missing required key 'loop_cap'"},
		{"version", func(d map[string]any) { delete(d, "version") }, "rules: missing required key 'version'"},
		{"needs_code_understanding", func(d map[string]any) { delete(section(d, "defaults"), "needs_code_understanding") },
			"rules.defaults: missing required key 'needs_code_understanding'"},
		{"cloud_enabled", func(d map[string]any) { delete(section(d, "execution"), "cloud_enabled") },
			"rules.execution: missing required key 'cloud_enabled'"},
		{"closing_review", func(d map[string]any) { delete(section(d, "patterns", "review_loop"), "closing_review") },
			"rules.patterns.review_loop: missing required key 'closing_review'"},
		{"max_cycles", func(d map[string]any) { delete(section(d, "patterns", "review_loop"), "max_cycles") },
			"rules.patterns.review_loop: missing required key 'max_cycles'"},
		{"fresh_context", func(d map[string]any) {
			delete(section(d, "patterns", "review_loop", "review"), "fresh_context")
		}, "rules.patterns.review_loop.review: missing required key 'fresh_context'"},
		{"why", func(d map[string]any) { delete(section(d, "escalation"), "exhausted_why") },
			"rules.escalation: missing required key 'exhausted_why'"},
		{"persona", func(d map[string]any) { delete(section(d, "patterns", "decompose"), "persona") },
			"rules.patterns.decompose: missing required key 'persona'"},
		{"ladder entry", func(d map[string]any) { delete(section(d, "ladder", "P3"), "escalates_to") },
			"rules.ladder.P3: missing required key 'escalates_to'"},
		{"family", func(d map[string]any) { delete(section(d, "families", "opus"), "max_effort") },
			"rules.families.opus: missing required key 'max_effort'"},
		{"rule why", func(d map[string]any) { delete(d["rules"].([]any)[2].(map[string]any), "why") },
			"rules.rules[2]: missing required key 'why'"},
		{"section replaced partially", func(d map[string]any) {
			d["unit_rules"] = map[string]any{"pr_target_placeholder": "main"}
		}, "rules.unit_rules: missing required key 'child_session_work_kinds'"},
		{"section null", func(d map[string]any) { d["escalation"] = nil },
			"rules.escalation: must not be null"},
		{"unknown top", func(d map[string]any) { d["colour"] = "red" }, "rules: unexpected field 'colour'"},
		{"unknown nested", func(d map[string]any) { section(d, "override")["reject_combined"] = "x" },
			"rules.override: unexpected field 'reject_combined'"},
		{"unknown in predicate", func(d map[string]any) {
			d["rules"].([]any)[0].(map[string]any)["when"].(map[string]any)["none"] = []any{}
		}, "rules.rules[0].when: unexpected field 'none'"},
		{"unknown in pricing", func(d map[string]any) {
			d["pricing"] = map[string]any{"rates": map[string]any{}, "models": []any{}, "modifiers": noModifiers(),
				"currency": "EUR"}
		}, "rules.pricing: unexpected field 'currency'"},
		{"pricing rate", func(d map[string]any) {
			d["pricing"] = map[string]any{"rates": map[string]any{"x": map[string]any{"input": 1}}, "models": []any{},
				"modifiers": noModifiers()}
		}, "rules.pricing.rates.x: missing required key 'cached_input'"},
		{"pricing without modifiers", func(d map[string]any) {
			d["pricing"] = map[string]any{"rates": map[string]any{}, "models": []any{}}
		}, "rules.pricing: missing required key 'modifiers'"},
		{"modifier list null", func(d map[string]any) {
			mods := noModifiers()
			mods["fast_speeds"] = nil
			d["pricing"] = map[string]any{"rates": map[string]any{}, "models": []any{}, "modifiers": mods}
		}, "rules.pricing.modifiers.fast_speeds: must not be null"},
		{"geo without rates", func(d map[string]any) {
			mods := noModifiers()
			mods["geos"] = []any{map[string]any{"geo": "us", "multiplier": 1.1}}
			d["pricing"] = map[string]any{"rates": map[string]any{}, "models": []any{}, "modifiers": mods}
		}, "rules.pricing.modifiers.geos[0]: missing required key 'rates'"},
		{"fast rate unknown key", func(d map[string]any) {
			rate := map[string]any{"input": 1, "cached_input": 0.1, "output": 5,
				"fast": map[string]any{"input": 2, "cached_input": 0.2, "output": 10, "batch": 1}}
			d["pricing"] = map[string]any{"rates": map[string]any{"x": rate}, "models": []any{},
				"modifiers": noModifiers()}
		}, "rules.pricing.rates.x.fast: unexpected field 'batch'"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := fixtureDoc(t)
			tt.mutate(doc)
			data, err := json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			var fromJSON Rules
			if err := json.Unmarshal(data, &fromJSON); err == nil || !strings.HasPrefix(err.Error(), tt.want) {
				t.Errorf("JSON error = %v, want prefix %q", err, tt.want)
			}
			out, err := yaml.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			var fromYAML Rules
			if err := yaml.Unmarshal(out, &fromYAML); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("YAML error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestCheckKeysShapes(t *testing.T) {
	if err := CheckKeys([]any{}); err == nil || err.Error() != "rules: expected a mapping, got []interface {}" {
		t.Fatalf("CheckKeys(list) = %v", err)
	}
	doc := fixtureDoc(t)
	doc["families"] = map[any]any{"opus": map[string]any{"min_effort": "low"}}
	if err := CheckKeys(doc); err == nil || !strings.HasPrefix(err.Error(), "rules.families.opus: missing required key") {
		t.Fatalf("CheckKeys(map[any]any) = %v", err)
	}
	doc = fixtureDoc(t)
	doc["ladder_order"] = "P0"
	doc["ladder"] = []any{}
	if err := CheckKeys(doc); err != nil {
		t.Fatalf("type errors are left to decoding, got %v", err)
	}
}

func TestDecodeErrors(t *testing.T) {
	var r Rules
	if err := r.UnmarshalJSON([]byte(`{`)); err == nil {
		t.Fatal("malformed JSON accepted")
	}
	dec := yaml.NewDecoder(bytes.NewReader([]byte("a: [")))
	if err := dec.Decode(&r); err == nil {
		t.Fatal("malformed YAML accepted")
	}
	if err := r.UnmarshalYAML(&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: "x"}); err == nil {
		t.Fatal("bad node accepted")
	}
}

func TestValueJSONSchema(t *testing.T) {
	s := Value{}.JSONSchema()
	if len(s.OneOf) != 4 || s.OneOf[1].Items.Type != schemaString || s.OneOf[3].Type != schemaBoolean {
		t.Fatalf("schema = %+v", s)
	}
}

// noModifiers is a modifiers section that lists no speed or geography value.
func noModifiers() map[string]any {
	return map[string]any{"standard_speeds": []any{}, "fast_speeds": []any{}, "standard_geos": []any{}, "geos": []any{}}
}
