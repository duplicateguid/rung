package model

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const validDescriptor = `{"id": "B1", "work_kind": "implement", "writes_code": true, "verifier": "unit_tests",
  "spec_precision": "clear", "novelty": "adapt_pattern", "risk_domains": ["auth"], "independent_seams": 1,
  "est_context_tokens": 40000, "depth": 0, "attempt": 0}`

// descriptorFields is validDescriptor as a field map.
func descriptorFields() map[string]json.RawMessage {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(validDescriptor), &fields); err != nil {
		panic(err)
	}
	return fields
}

func encodeFields(fields map[string]json.RawMessage) string {
	out, err := json.Marshal(fields)
	if err != nil {
		panic(err)
	}
	return string(out)
}

// withField returns validDescriptor with one field added or replaced by raw JSON.
func withField(name, raw string) string {
	fields := descriptorFields()
	fields[name] = json.RawMessage(raw)
	return encodeFields(fields)
}

// withoutField returns validDescriptor without one field.
func withoutField(name string) string {
	fields := descriptorFields()
	delete(fields, name)
	return encodeFields(fields)
}

func TestDecodeDescriptorsForms(t *testing.T) {
	descs, isList, err := DecodeDescriptors([]byte(validDescriptor))
	if err != nil || isList || len(descs) != 1 || descs[0].ID != "B1" {
		t.Fatalf("single: %v %v %+v", err, isList, descs)
	}
	descs, isList, err = DecodeDescriptors([]byte("[" + validDescriptor + "," + validDescriptor + "]"))
	if err != nil || !isList || len(descs) != 2 {
		t.Fatalf("list: %v %v %d", err, isList, len(descs))
	}
	descs, isList, err = DecodeDescriptors([]byte("[]"))
	if err != nil || !isList || len(descs) != 0 {
		t.Fatalf("empty list: %v %v %d", err, isList, len(descs))
	}
}

func TestDecodeDescriptorFields(t *testing.T) {
	d, err := DecodeDescriptor([]byte(withField("user_override", `{"profile": "P4", "effort": "max"}`)), RootPath)
	if err != nil {
		t.Fatal(err)
	}
	if d.WorkKind != WorkImplement || !d.WritesCode || d.RiskDomains[0] != RiskAuth || d.EstContextTokens != 40000 {
		t.Fatalf("decoded %+v", d)
	}
	if d.Override() != (UserOverride{Profile: ProfileP4, Effort: EffortMax}) {
		t.Fatalf("override %+v", d.Override())
	}
	if d.NeedsCodeUnderstanding != nil || d.LocalOnly != nil || d.PriorFailure != "" {
		t.Fatal("absent optional fields were set")
	}
	d, err = DecodeDescriptor([]byte(withField("local_only", "false")), RootPath)
	if err != nil || d.LocalOnly == nil || *d.LocalOnly {
		t.Fatalf("local_only: %v %v", err, d.LocalOnly)
	}
}

func TestDecodeDescriptorsErrors(t *testing.T) {
	list := func(items ...string) string { return "[" + strings.Join(items, ",") + "]" }
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"invalid json", `{"id":`, "$: invalid JSON"},
		{"trailing data", validDescriptor + " {}", "$: invalid JSON"},
		{"scalar", `"x"`, "$: expected object or array, got string"},
		{"item not object", list(validDescriptor, "3"), "$[1]: expected object, got integer"},
		{"unknown field", withField("colour", `"red"`), "$: unexpected field 'colour'; allowed fields: id, work_kind"},
		{"unknown field in list", list(validDescriptor, validDescriptor, validDescriptor, withField("x", "1")),
			"$[3]: unexpected field 'x'"},
		{"unknown override field", withField("user_override", `{"model": "opus"}`),
			"$.user_override: unexpected field 'model'; allowed fields: pattern, profile, effort"},
		{"missing required", withoutField("verifier"), "$: missing required field 'verifier'"},
		{"bad enum", withField("work_kind", `"build"`), `$.work_kind: "build" is not one of: coordinate, plan`},
		{"bad list enum", withField("risk_domains", `["auth", "weather"]`), `$.risk_domains[1]: "weather" is not one of`},
		{"bad override enum", list(withField("user_override", `{"profile": "P9"}`)),
			`$[0].user_override.profile: "P9" is not one of: P0`},
		{"wrong type string", withField("id", "7"), "$.id: expected string, got integer"},
		{"wrong type bool", withField("writes_code", `"yes"`), "$.writes_code: expected boolean, got string"},
		{"wrong type int", withField("depth", "true"), "$.depth: expected integer, got boolean"},
		{"fraction", withField("attempt", "1.5"), "$.attempt: cannot decode number 1.5 as integer"},
		{"float int", withField("attempt", "1.0"), "$.attempt: cannot decode number 1.0 as integer"},
		{"list not array", withField("risk_domains", `"auth"`), "$.risk_domains: expected array, got string"},
		{"null", withField("title", "null"), "$.title: expected string, got null"},
		{"null pointer", withField("local_only", "null"), "$.local_only: expected boolean, got null"},
		{"override not object", withField("user_override", "[]"), "$.user_override: expected object, got array"},
		{"validation after decode", list(validDescriptor, withField("depth", "2")), "$[1].depth: 2 is above maximum 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := DecodeDescriptors([]byte(tt.input))
			if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
				t.Fatalf("error = %v, want prefix %q", err, tt.want)
			}
			var ve *ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("error %T is not a *ValidationError", err)
			}
		})
	}
}

func TestDecodeStrictRejectsNonStruct(t *testing.T) {
	var n int
	if err := DecodeStrict([]byte(`{}`), &n, RootPath); err == nil {
		t.Fatal("non-struct target accepted")
	}
	var d Descriptor
	if err := DecodeStrict([]byte(`{}`), d, RootPath); err == nil {
		t.Fatal("non-pointer target accepted")
	}
}

func TestDecodeStrictNestedTypes(t *testing.T) {
	type inner struct {
		Rate float64 `json:"rate"`
	}
	type outer struct {
		Name    string           `json:"-"`
		Untag   int              `json:",omitempty"`
		Inner   *inner           `json:"inner,omitempty"`
		Weights map[string]int   `json:"weights,omitempty"`
		Steps   []inner          `json:"steps,omitempty"`
		Nested  [][]RiskDomain   `json:"nested,omitempty"`
		Opt     *[]string        `json:"opt,omitempty"`
		Labels  map[string]Unit  `json:"labels,omitempty"`
		Units   []Unit           `json:"units,omitempty"`
		Extra   map[string][]int `json:"extra,omitempty"`
	}
	var o outer
	input := `{"Untag": 2, "inner": {"rate": 1}, "weights": {"a": 1}, "steps": [{"rate": 2.5}],
		"nested": [["auth"]], "opt": ["x"], "labels": {"a": "task_agent"}, "units": ["child_session"]}`
	if err := DecodeStrict([]byte(input), &o, RootPath); err != nil {
		t.Fatal(err)
	}
	if o.Untag != 2 || o.Inner.Rate != 1 || o.Steps[0].Rate != 2.5 || o.Nested[0][0] != RiskAuth || (*o.Opt)[0] != "x" {
		t.Fatalf("decoded %+v", o)
	}
	tests := map[string]string{
		`{"steps": [{"rate": 1, "x": 2}]}`: "$.steps[0]: unexpected field 'x'",
		`{"labels": {"a": "thread"}}`:      `$.labels: "thread" is not one of`,
		`{"weights": {"a": "b"}}`:          "$.weights: cannot decode object",
		`{"Name": "x"}`:                    "$: unexpected field 'Name'",
	}
	for input, want := range tests {
		var o outer
		err := DecodeStrict([]byte(input), &o, RootPath)
		if err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%s: error = %v, want prefix %q", input, err, want)
		}
	}
}

func TestJSONKind(t *testing.T) {
	tests := map[string]string{
		"": kindNull, " null": kindNull, "{}": kindObject, "[]": kindArray, `"s"`: kindString, "true": kindBoolean,
		"false": kindBoolean, "12": kindInteger, "-3": kindInteger, "1.5": kindNumber, "1e3": kindNumber,
	}
	for raw, want := range tests {
		if got := jsonKind([]byte(raw)); got != want {
			t.Errorf("jsonKind(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestDecodeAnnotatedDescriptors(t *testing.T) {
	annotated := withField("resolved_model", `"claude-opus"`)
	if _, _, err := DecodeDescriptors([]byte(annotated)); err == nil {
		t.Fatal("strict decode accepted an annotation")
	}
	descs, isList, err := DecodeAnnotatedDescriptors([]byte("[" + withField("pr", `{"number": 4}`) + "]"))
	if err != nil || !isList || len(descs) != 1 || descs[0].ID != "B1" {
		t.Fatalf("annotated list: %v %v %+v", err, isList, descs)
	}
	tests := map[string]string{
		withField("user_override", `{"model": "opus"}`): "$.user_override: unexpected field 'model'",
		withField("depth", `"0"`):                       "$.depth: expected integer, got string",
		withoutField("novelty"):                         "$: missing required field 'novelty'",
		withField("depth", "3"):                         "$.depth: 3 is above maximum 1",
	}
	for input, want := range tests {
		_, _, err := DecodeAnnotatedDescriptors([]byte(input))
		if err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("error = %v, want prefix %q", err, want)
		}
	}
	if _, _, err := DecodeAnnotatedDescriptors([]byte(annotated)); err != nil {
		t.Fatal(err)
	}
}

func TestStructFields(t *testing.T) {
	type sample struct {
		A int `json:"a"`
		B int `json:"b,omitempty"`
		C int `json:"c,omitzero"`
		D int `json:"-"`
		E int
	}
	got := StructFields(reflect.TypeFor[sample]())
	want := []StructField{{"a", 0, true}, {"b", 1, false}, {"c", 2, false}, {"E", 4, true}}
	if !slices.Equal(got, want) {
		t.Fatalf("StructFields = %+v", got)
	}
	if err := CheckKnownKeys("$", []string{"a", "z"}, FieldNames(got)); err == nil ||
		err.Error() != "$: unexpected field 'z'; allowed fields: a, b, c, E" {
		t.Fatalf("CheckKnownKeys = %v", err)
	}
}
