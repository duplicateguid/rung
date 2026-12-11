package rules

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

func TestValueDecode(t *testing.T) {
	tests := []struct {
		input string
		kind  ValueKind
		check func(Value) bool
	}{
		{`"plan"`, ValueString, func(v Value) bool { return v.Str() == "plan" }},
		{`["a", "b"]`, ValueStrings, func(v Value) bool { return slices.Equal(v.Strs(), []string{"a", "b"}) }},
		{`[]`, ValueStrings, func(v Value) bool { return len(v.Strs()) == 0 }},
		{`150000`, ValueInt, func(v Value) bool { return v.Int() == 150000 }},
		{`-2`, ValueInt, func(v Value) bool { return v.Int() == -2 }},
		{`true`, ValueBool, func(v Value) bool { return v.Bool() }},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			var fromJSON, fromYAML Value
			if err := json.Unmarshal([]byte(tt.input), &fromJSON); err != nil {
				t.Fatal(err)
			}
			if err := yaml.Unmarshal([]byte(tt.input), &fromYAML); err != nil {
				t.Fatal(err)
			}
			for _, v := range []Value{fromJSON, fromYAML} {
				if v.Kind() != tt.kind || !tt.check(v) {
					t.Fatalf("decoded %+v", v)
				}
			}
			out, err := json.Marshal(fromJSON)
			if err != nil || strings.ReplaceAll(string(out), ",", ", ") != tt.input {
				t.Fatalf("Marshal = %s, %v", out, err)
			}
		})
	}
}

func TestValueRejects(t *testing.T) {
	for _, input := range []string{`1.5`, `null`, `{"a": 1}`, `["a", 1]`, `1e30`} {
		var v Value
		if err := json.Unmarshal([]byte(input), &v); err == nil {
			t.Errorf("JSON %s accepted as %+v", input, v)
		}
	}
	for _, input := range []string{`1.5`, `{a: 1}`, `[a, [b]]`} {
		var v Value
		if err := yaml.Unmarshal([]byte(input), &v); err == nil {
			t.Errorf("YAML %s accepted as %+v", input, v)
		}
	}
	var v Value
	if err := v.UnmarshalJSON([]byte(`{`)); err == nil {
		t.Error("malformed JSON accepted")
	}
	if err := v.UnmarshalYAML(func(any) error { return errTest }); err != errTest {
		t.Errorf("UnmarshalYAML error = %v", err)
	}
}

type testError string

func (e testError) Error() string { return string(e) }

const errTest = testError("boom")

func TestToInt(t *testing.T) {
	tests := []struct {
		in   any
		want int
		ok   bool
	}{
		{7, 7, true},
		{int64(8), 8, true},
		{uint64(9), 9, true},
		{float64(10), 10, true},
		{json.Number("11"), 11, true},
		{json.Number("1.5"), 0, false},
		{"12", 0, false},
	}
	for _, tt := range tests {
		got, ok := toInt(tt.in)
		if ok != tt.ok || (ok && got != tt.want) {
			t.Errorf("toInt(%#v) = %d, %v", tt.in, got, ok)
		}
	}
}

func TestValueMarshalYAMLAndPlain(t *testing.T) {
	out, err := yaml.Marshal(map[string]Value{"a": StringsValue(), "b": IntValue(3), "c": BoolValue(false)})
	if err != nil || string(out) != "a: []\nb: 3\nc: false\n" {
		t.Fatalf("yaml = %q, %v", out, err)
	}
	if (Value{}).plain() != nil || (Value{}).Kind().String() != "no value" {
		t.Fatal("zero Value is not empty")
	}
}

func TestPredicateMarshalKeepsEmptyGroups(t *testing.T) {
	tests := []struct {
		pred Predicate
		json string
		yaml string
	}{
		{Predicate{All: []Predicate{}}, `{"all":[]}`, "all: []\n"},
		{Predicate{Any: []Predicate{}}, `{"any":[]}`, "any: []\n"},
		{Predicate{Field: FieldDepth, Op: OpEq, Value: &[]Value{IntValue(0)}[0]},
			`{"field":"depth","op":"eq","value":0}`, "field: depth\nop: eq\nvalue: 0\n"},
	}
	for _, tt := range tests {
		got, err := json.Marshal(tt.pred)
		if err != nil || string(got) != tt.json {
			t.Errorf("json = %s, %v; want %s", got, err, tt.json)
		}
		gotYAML, err := yaml.Marshal(tt.pred)
		if err != nil || string(gotYAML) != tt.yaml {
			t.Errorf("yaml = %q, %v; want %q", gotYAML, err, tt.yaml)
		}
	}
}

func TestFieldsAndOps(t *testing.T) {
	for _, f := range fields {
		ops := OpsFor(f)
		if len(ops) == 0 {
			t.Errorf("%s accepts no ops", f)
		}
		for _, op := range ops {
			kind := OperandKind(f, op)
			if (op == OpNonempty || op == OpEmpty) != (kind == 0) {
				t.Errorf("%s %s operand kind %v", f, op, kind)
			}
		}
		hasValues := f.Kind() == KindEnum || f.Kind() == KindList
		if hasValues != (f.Values() != nil) {
			t.Errorf("%s values = %v", f, f.Values())
		}
	}
	if !slices.Contains(OpsFor(FieldVerifier), OpVerifierLt) || slices.Contains(OpsFor(FieldNovelty), OpVerifierLt) {
		t.Fatal("verifier ops misassigned")
	}
	if OperandKind(FieldRiskDomains, OpEq) != ValueStrings || OperandKind(FieldDepth, "bogus") != 0 {
		t.Fatal("unexpected operand kinds")
	}
	if Field("x").Kind() != KindEnum || Field("x").Values() != nil || OpsFor(Field("x")) == nil {
		t.Fatal("unknown field defaults changed")
	}
	if ValueRef("x").Resolve(&Rules{}) != nil {
		t.Fatal("unknown ref resolved")
	}
	r := &Rules{CriticalDomains: []model.RiskDomain{model.RiskAuth}}
	if got := ValueRefCriticalDomains.Resolve(r); !slices.Equal(got, []string{"auth"}) {
		t.Fatalf("Resolve = %v", got)
	}
}

func TestRulesEnums(t *testing.T) {
	var f Field
	var o Op
	var ref ValueRef
	if f.UnmarshalText([]byte("depth")) != nil || o.UnmarshalText([]byte("gt")) != nil ||
		ref.UnmarshalText([]byte("critical_domains")) != nil {
		t.Fatal("valid values rejected")
	}
	if f.UnmarshalText([]byte("x")) == nil || o.UnmarshalText([]byte("x")) == nil || ref.UnmarshalText([]byte("x")) == nil {
		t.Fatal("invalid values accepted")
	}
	if len(Field("").EnumValues()) != len(fields) || len(Op("").EnumValues()) != len(ops) ||
		len(ValueRef("").EnumValues()) != 1 {
		t.Fatal("EnumValues incomplete")
	}
	for _, k := range []PredicateKind{PredicateLeaf, PredicateAll, PredicateAny} {
		p := Predicate{}
		switch k {
		case PredicateAll:
			p.All = []Predicate{}
		case PredicateAny:
			p.Any = []Predicate{}
		case PredicateLeaf:
		}
		if p.Kind() != k {
			t.Errorf("Kind = %v, want %v", p.Kind(), k)
		}
	}
}

func TestPricingRateFor(t *testing.T) {
	p := testPricing()
	p.Models = append([]ModelPrice{{Match: "(", Rate: "haiku"}}, p.Models...)
	tests := []struct {
		model string
		key   string
		ok    bool
	}{
		{"claude-sonnet-4.6", "sonnet", true},
		{"Claude-Haiku-4.5", "haiku", true},
		{"mai-code-1-flash", "mai-flash", true},
		{"mai-code-2", "", false},
		{"gpt-5", "", false},
	}
	for _, tt := range tests {
		key, rate, ok := p.RateFor(tt.model)
		if key != tt.key || ok != tt.ok || (ok && rate != p.Rates[tt.key]) {
			t.Errorf("RateFor(%q) = %q, %+v, %v", tt.model, key, rate, ok)
		}
	}
	p.Models = []ModelPrice{{Match: "opus", Rate: "opus"}}
	if key, _, ok := p.RateFor("opus-5"); key != "opus" || ok {
		t.Errorf("missing rate key reported priced: %q %v", key, ok)
	}
	if got := p.RateKeys(); !slices.Equal(got, []string{"haiku", "mai-flash", "sonnet"}) {
		t.Errorf("RateKeys = %v", got)
	}
}
