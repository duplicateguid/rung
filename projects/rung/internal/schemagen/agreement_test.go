package schemagen

import (
	"encoding/json"
	"testing"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
	"go.yaml.in/yaml/v3"
)

// mutation edits a decoded JSON document in place.
type mutation func(doc map[string]any)

func object(v any, keys ...string) map[string]any {
	m := v.(map[string]any)
	for _, k := range keys {
		m = m[k].(map[string]any)
	}
	return m
}

func set(value any, key string, path ...string) mutation {
	return func(doc map[string]any) { object(doc, path...)[key] = value }
}

func drop(key string, path ...string) mutation {
	return func(doc map[string]any) { delete(object(doc, path...), key) }
}

func firstRule(doc map[string]any) map[string]any { return object(doc["rules"].([]any)[0]) }

func setWhen(when map[string]any) mutation {
	return func(doc map[string]any) { firstRule(doc)["when"] = when }
}

const (
	keyVersion  = "version"
	keyBogus    = "bogus"
	keyLadder   = "ladder"
	keyFamilies = "families"
)

// setTarget sets the targets section to one target with the given family mapping.
func setTarget(name string, families map[string]any) mutation {
	return set(map[string]any{name: map[string]any{keyFamilies: families}}, keyTargets)
}

// loadRules runs a document through the rules decoder and validator.
func loadRules(t *testing.T, doc map[string]any) error {
	t.Helper()
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var r rules.Rules
	if err := json.Unmarshal(data, &r); err != nil {
		return err
	}
	return r.Validate()
}

func rulesDocument(t *testing.T) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(readFile(t, rulesPath), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

// TestConfigSchemaAgreesWithLoader checks that the schema and the loader give the same verdict on a full config.
func TestConfigSchemaAgreesWithLoader(t *testing.T) {
	leaf := map[string]any{"field": "writes_code", "op": "eq", "value": true}
	tests := []struct {
		name   string
		mutate mutation
		valid  bool
	}{
		{"unchanged", func(map[string]any) {}, true},
		{"pricing omitted", drop("pricing"), true},
		{"unknown top-level key", set(1, keyBogus), false},
		{"unknown nested key", set(1, keyBogus, "escalation"), false},
		{"missing nested key", drop("cloud_enabled", "execution"), false},
		{"missing deep key", drop("closing_review", "patterns", "review_loop"), false},
		{"unknown profile", set("P9", "coordinator_profile", "patterns", "decompose"), false},
		{"unknown ladder key", set(object(rulesDocument(t), keyLadder, "P0"), "P9", keyLadder), false},
		{"unknown family key", set(map[string]any{"min_effort": "low", "max_effort": "max"}, "gpt", keyFamilies), false},
		{"unknown novelty key", set("P0", "odd", "patterns", "review_loop", "implement", "by_novelty"), false},
		{"bad next", set("nowhere", "escalates_to", keyLadder, "P0"), false},
		{"human next", set("human", "escalates_to", keyLadder, "P0"), true},
		{"negative loop_cap", set(-1, "loop_cap"), false},
		{"mistyped loop_cap", set("2", "loop_cap"), false},
		{"override pattern", set("human", "pattern", "defaults", "user_override"), false},
		{"override single", set("single", "pattern", "defaults", "user_override"), true},
		{"leaf predicate", setWhen(leaf), true},
		{"empty all", setWhen(map[string]any{"all": []any{}}), true},
		{"any of leaves", setWhen(map[string]any{"any": []any{leaf}}), true},
		{"empty predicate", setWhen(map[string]any{}), false},
		{"all with a leaf", setWhen(map[string]any{"all": []any{}, "field": "depth", "op": "eq", "value": 0}), false},
		{"all with any", setWhen(map[string]any{"all": []any{}, "any": []any{}}), false},
		{"field without op", setWhen(map[string]any{"field": "depth"}), false},
		{"object operand", setWhen(map[string]any{"field": "depth", "op": "eq", "value": map[string]any{}}), false},
		{"fractional operand", setWhen(map[string]any{"field": "depth", "op": "eq", "value": 1.5}), false},
		{"mixed list operand", setWhen(map[string]any{"field": "novelty", "op": "in", "value": []any{1}}), false},
		{"unknown value_ref", setWhen(map[string]any{
			"field": "risk_domains", "op": "intersects", "value_ref": keyBogus,
		}), false},
		{"targets", setTarget("claude", map[string]any{"mai": "haiku"}), true},
		{"target mapping nothing", setTarget("a-1", map[string]any{}), true},
		{"target name", setTarget("Claude", map[string]any{}), false},
		{"target name digit", setTarget("1x", map[string]any{}), false},
		{"target mapped to an unknown family", setTarget("x", map[string]any{"mai": "gpt"}), false},
		{"target mapping an unknown family", setTarget("x", map[string]any{"gpt": "haiku"}), false},
		{"target without families", set(map[string]any{"x": map[string]any{}}, keyTargets), false},
		{"target unknown key", set(map[string]any{"x": map[string]any{keyFamilies: map[string]any{}, keyBogus: 1}},
			keyTargets), false},
	}
	s := compile(t, Config)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := rulesDocument(t)
			tt.mutate(doc)
			if err := validate(t, s, doc); (err == nil) != tt.valid {
				t.Errorf("schema: valid = %v, want %v: %v", err == nil, tt.valid, err)
			}
			if err := loadRules(t, doc); (err == nil) != tt.valid {
				t.Errorf("loader: valid = %v, want %v: %v", err == nil, tt.valid, err)
			}
		})
	}
}

// A user file holds only the sections it replaces, each complete.
func TestConfigSchemaPartialFile(t *testing.T) {
	full := rulesDocument(t)
	tests := []struct {
		name  string
		doc   map[string]any
		valid bool
	}{
		{"empty file", map[string]any{}, true},
		{"one scalar section", map[string]any{keyVersion: "1"}, true},
		{"one whole section", map[string]any{keyLadder: full[keyLadder]}, true},
		{"targets section", defaultSections(t, keyTargets), true},
		{"incomplete section", map[string]any{"execution": map[string]any{"cloud_enabled": false}}, false},
		{"unknown section", map[string]any{keyBogus: 1}, false},
	}
	s := compile(t, Config)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := validate(t, s, tt.doc); (err == nil) != tt.valid {
				t.Errorf("valid = %v, want %v: %v", err == nil, tt.valid, err)
			}
		})
	}
}

func TestRequestSchemaAgreesWithDecoder(t *testing.T) {
	tests := []struct {
		name   string
		mutate mutation
		valid  bool
	}{
		{"unchanged", func(map[string]any) {}, true},
		{"optional omitted", drop("prior_failure"), true},
		{"unknown key", set(1, keyBogus), false},
		{"missing required", drop("verifier"), false},
		{"bad enum", set("odd", "verifier"), false},
		{"seams below minimum", set(0, "independent_seams"), false},
		{"depth above maximum", set(2, "depth"), false},
		{"repeated risk domain", set([]any{"auth", "auth"}, "risk_domains"), false},
		{"null optional", set(nil, "local_only"), false},
		{"override single", set(map[string]any{"pattern": "single"}, "user_override"), true},
		{"override pattern", set(map[string]any{"pattern": "human"}, "user_override"), false},
		{"override unknown key", set(map[string]any{keyBogus: 1}, "user_override"), false},
	}
	s := compile(t, Request)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := vectors(t)[0].Descriptor
			tt.mutate(doc)
			if err := validate(t, s, doc); (err == nil) != tt.valid {
				t.Errorf("schema: valid = %v, want %v: %v", err == nil, tt.valid, err)
			}
			data, err := json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := model.DecodeDescriptors(data); (err == nil) != tt.valid {
				t.Errorf("decoder: valid = %v, want %v: %v", err == nil, tt.valid, err)
			}
		})
	}
}

// defaultDocument is the embedded default rules file, decoded generically.
func defaultDocument(t *testing.T) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := yaml.Unmarshal(rules.DefaultYAML(), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestDefaultRulesValidateAgainstConfigSchema(t *testing.T) {
	if err := validate(t, compile(t, Config), defaultDocument(t)); err != nil {
		t.Fatalf("the embedded default rules do not satisfy the config schema: %v", err)
	}
}

// TestConfigSchemaAgreesOnPriceTiers checks the long-prompt tier of a rate row in the schema and the loader.
func TestConfigSchemaAgreesOnPriceTiers(t *testing.T) {
	tier := []string{"pricing", "rates", "haiku-5.5", "long_prompt"}
	row := tier[:3]
	tests := []struct {
		name   string
		mutate mutation
		valid  bool
	}{
		{"default tier", func(map[string]any) {}, true},
		{"tier omitted", drop("long_prompt", row...), true},
		{"tier empty", set(map[string]any{}, "long_prompt", row...), false},
		{"tier null", set(nil, "long_prompt", row...), false},
		{"tier unknown key", set(1, keyBogus, tier...), false},
		{"tier without threshold", drop("above_input_tokens", tier...), false},
		{"zero threshold", set(0, "above_input_tokens", tier...), false},
		{"fractional threshold", set(1.5, "above_input_tokens", tier...), false},
		{"negative tier rate", set(-1, "output", tier...), false},
		{"tier cache writes omitted", func(doc map[string]any) {
			delete(object(doc, tier...), "cache_write_5m")
			delete(object(doc, tier...), "cache_write_1h")
		}, true},
	}
	s := compile(t, Config)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := defaultDocument(t)
			tt.mutate(doc)
			if err := validate(t, s, doc); (err == nil) != tt.valid {
				t.Errorf("schema: valid = %v, want %v: %v", err == nil, tt.valid, err)
			}
			if err := loadRules(t, doc); (err == nil) != tt.valid {
				t.Errorf("loader: valid = %v, want %v: %v", err == nil, tt.valid, err)
			}
		})
	}
}

// TestConfigSchemaAgreesOnPriceModifiers checks fast-mode rates and the speed and geo modifiers in the schema and
// the loader.
func TestConfigSchemaAgreesOnPriceModifiers(t *testing.T) {
	fast := []string{"pricing", "rates", "opus-5.5", "fast"}
	row := fast[:3]
	modifiers := []string{"pricing", "modifiers"}
	geo := func(key string, value any) mutation {
		return func(doc map[string]any) {
			object(object(doc, modifiers...)["geos"].([]any)[0])[key] = value
		}
	}
	tests := []struct {
		name   string
		mutate mutation
		valid  bool
	}{
		{"default modifiers", func(map[string]any) {}, true},
		{"fast rate omitted", drop("fast", row...), true},
		{"fast rate null", set(nil, "fast", row...), false},
		{"fast rate unknown key", set(1, keyBogus, fast...), false},
		{"fast rate without output", drop("output", fast...), false},
		{"negative fast rate", set(-1, "cached_input", fast...), false},
		{"modifiers omitted", drop("modifiers", "pricing"), false},
		{"modifiers unknown key", set(1, keyBogus, modifiers...), false},
		{"geos omitted", drop("geos", modifiers...), false},
		{"speed list null", set(nil, "fast_speeds", modifiers...), false},
		{"geo multiplier zero", geo("multiplier", 0), false},
		{"geo multiplier negative", geo("multiplier", -1.1), false},
		{"geo without rates", func(doc map[string]any) {
			delete(object(object(doc, modifiers...)["geos"].([]any)[0]), "rates")
		}, false},
		{"geo unknown key", geo(keyBogus, 1), false},
	}
	s := compile(t, Config)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := defaultDocument(t)
			tt.mutate(doc)
			if err := validate(t, s, doc); (err == nil) != tt.valid {
				t.Errorf("schema: valid = %v, want %v: %v", err == nil, tt.valid, err)
			}
			if err := loadRules(t, doc); (err == nil) != tt.valid {
				t.Errorf("loader: valid = %v, want %v: %v", err == nil, tt.valid, err)
			}
		})
	}
}

// defaultSections is the named sections of the embedded default rules file, as a user file would hold them.
func defaultSections(t *testing.T, names ...string) map[string]any {
	t.Helper()
	all := defaultDocument(t)
	out := make(map[string]any, len(names))
	for _, name := range names {
		out[name] = all[name]
	}
	return out
}
