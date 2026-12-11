package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/invopop/jsonschema"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

// Predicate is a rule condition: exactly one of All (every child holds; an empty list always holds), Any (some
// child holds; an empty list never holds) or a leaf comparing a descriptor Field with Op against Value or ValueRef.
type Predicate struct {
	All      []Predicate `json:"all,omitempty" yaml:"all,omitempty"`
	Any      []Predicate `json:"any,omitempty" yaml:"any,omitempty"`
	Field    Field       `json:"field,omitempty" yaml:"field,omitempty"`
	Op       Op          `json:"op,omitempty" yaml:"op,omitempty"`
	Value    *Value      `json:"value,omitempty" yaml:"value,omitempty"`
	ValueRef ValueRef    `json:"value_ref,omitempty" yaml:"value_ref,omitempty"`
}

// PredicateKind says which form a Predicate takes.
type PredicateKind int

// PredicateKind values.
const (
	PredicateLeaf PredicateKind = iota
	PredicateAll
	PredicateAny
)

// Kind reports the predicate's form. A predicate with All set (even empty) is PredicateAll.
func (p Predicate) Kind() PredicateKind {
	switch {
	case p.All != nil:
		return PredicateAll
	case p.Any != nil:
		return PredicateAny
	default:
		return PredicateLeaf
	}
}

func (p Predicate) hasLeaf() bool {
	return p.Field != "" || p.Op != "" || p.Value != nil || p.ValueRef != ""
}

// predicateWire is Predicate without its marshal methods.
type predicateWire Predicate

const (
	keyAll = "all"
	keyAny = "any"
)

// emptyGroup returns the key of an empty all/any group, which omitempty would otherwise drop.
func (p Predicate) emptyGroup() (string, bool) {
	switch p.Kind() {
	case PredicateAll:
		return keyAll, len(p.All) == 0
	case PredicateAny:
		return keyAny, len(p.Any) == 0
	case PredicateLeaf:
		return "", false
	}
	return "", false
}

// MarshalJSON keeps an empty all/any group (the catch-all rule is `all: []`).
func (p Predicate) MarshalJSON() ([]byte, error) {
	if key, ok := p.emptyGroup(); ok {
		return json.Marshal(map[string][]Predicate{key: {}})
	}
	return json.Marshal(predicateWire(p))
}

// MarshalYAML keeps an empty all/any group (the catch-all rule is `all: []`).
func (p Predicate) MarshalYAML() (any, error) {
	if key, ok := p.emptyGroup(); ok {
		return map[string][]Predicate{key: {}}, nil
	}
	return predicateWire(p), nil
}

// Field is a descriptor field a predicate can test.
type Field string

// Field values.
const (
	FieldWorkKind               Field = "work_kind"
	FieldWritesCode             Field = "writes_code"
	FieldNeedsCodeUnderstanding Field = "needs_code_understanding"
	FieldVerifier               Field = "verifier"
	FieldSpecPrecision          Field = "spec_precision"
	FieldNovelty                Field = "novelty"
	FieldRiskDomains            Field = "risk_domains"
	FieldIndependentSeams       Field = "independent_seams"
	FieldEstContextTokens       Field = "est_context_tokens"
	FieldDepth                  Field = "depth"
	FieldAttempt                Field = "attempt"
	FieldPriorFailure           Field = "prior_failure"
	FieldLocalOnly              Field = "local_only"
)

var fields = []Field{
	FieldWorkKind, FieldWritesCode, FieldNeedsCodeUnderstanding, FieldVerifier, FieldSpecPrecision, FieldNovelty,
	FieldRiskDomains, FieldIndependentSeams, FieldEstContextTokens, FieldDepth, FieldAttempt, FieldPriorFailure,
	FieldLocalOnly,
}

// EnumValues lists every Field.
func (Field) EnumValues() []string { return model.EnumStrings(fields) }

// Valid reports whether f is a known Field.
func (f Field) Valid() bool { return slices.Contains(fields, f) }

// UnmarshalText rejects unknown values.
func (f *Field) UnmarshalText(b []byte) error {
	v, err := model.ParseEnum("field", fields, string(b))
	*f = v
	return err
}

// FieldKind is the type of value a Field holds.
type FieldKind int

// FieldKind values.
const (
	// KindEnum fields hold one enum value (work_kind, verifier, spec_precision, novelty, prior_failure).
	KindEnum FieldKind = iota
	// KindList fields hold a set of enum values (risk_domains).
	KindList
	// KindInt fields hold an integer.
	KindInt
	// KindBool fields hold a boolean.
	KindBool
)

// Kind is the type of value f holds.
func (f Field) Kind() FieldKind {
	switch f {
	case FieldWorkKind, FieldVerifier, FieldSpecPrecision, FieldNovelty, FieldPriorFailure:
		return KindEnum
	case FieldRiskDomains:
		return KindList
	case FieldIndependentSeams, FieldEstContextTokens, FieldDepth, FieldAttempt:
		return KindInt
	case FieldWritesCode, FieldNeedsCodeUnderstanding, FieldLocalOnly:
		return KindBool
	}
	return KindEnum
}

// Values lists the values an enum or list field may hold; nil for int and bool fields.
func (f Field) Values() []string {
	switch f {
	case FieldWorkKind:
		return model.WorkKind("").EnumValues()
	case FieldVerifier:
		return model.Verifier("").EnumValues()
	case FieldSpecPrecision:
		return model.SpecPrecision("").EnumValues()
	case FieldNovelty:
		return model.Novelty("").EnumValues()
	case FieldPriorFailure:
		return model.PriorFailure("").EnumValues()
	case FieldRiskDomains:
		return model.RiskDomain("").EnumValues()
	case FieldWritesCode, FieldNeedsCodeUnderstanding, FieldLocalOnly,
		FieldIndependentSeams, FieldEstContextTokens, FieldDepth, FieldAttempt:
		return nil
	}
	return nil
}

// Op is a predicate comparison.
type Op string

// Op values.
const (
	// OpEq: field equals the value.
	OpEq Op = "eq"
	// OpIn: field is one of the listed values.
	OpIn Op = "in"
	// OpNotIn: field is none of the listed values.
	OpNotIn Op = "not_in"
	// OpGte: integer field is at least the value.
	OpGte Op = "gte"
	// OpGt: integer field is above the value.
	OpGt Op = "gt"
	// OpIntersects: list field shares a value with the listed values (or ValueRef).
	OpIntersects Op = "intersects"
	// OpVerifierLt: verifier is weaker than the value in verifier_order.
	OpVerifierLt Op = "verifier_lt"
	// OpVerifierGte: verifier is at least as strong as the value in verifier_order.
	OpVerifierGte Op = "verifier_gte"
	// OpNonempty: list field has a value.
	OpNonempty Op = "nonempty"
	// OpEmpty: list field has no value.
	OpEmpty Op = "empty"
)

var ops = []Op{OpEq, OpIn, OpNotIn, OpGte, OpGt, OpIntersects, OpVerifierLt, OpVerifierGte, OpNonempty, OpEmpty}

// EnumValues lists every Op.
func (Op) EnumValues() []string { return model.EnumStrings(ops) }

// Valid reports whether o is a known Op.
func (o Op) Valid() bool { return slices.Contains(ops, o) }

// UnmarshalText rejects unknown values.
func (o *Op) UnmarshalText(b []byte) error {
	v, err := model.ParseEnum("op", ops, string(b))
	*o = v
	return err
}

// OpsFor lists the ops a field accepts.
func OpsFor(f Field) []Op {
	switch f.Kind() {
	case KindEnum:
		if f == FieldVerifier {
			return []Op{OpEq, OpIn, OpNotIn, OpVerifierLt, OpVerifierGte}
		}
		return []Op{OpEq, OpIn, OpNotIn}
	case KindList:
		return []Op{OpIntersects, OpNonempty, OpEmpty}
	case KindInt:
		return []Op{OpEq, OpGte, OpGt}
	case KindBool:
		return []Op{OpEq}
	}
	return nil
}

// ValueRef names a rules list a predicate compares against instead of an inline value.
type ValueRef string

// ValueRefCriticalDomains refers to Rules.CriticalDomains.
const ValueRefCriticalDomains ValueRef = "critical_domains"

var valueRefs = []ValueRef{ValueRefCriticalDomains}

// EnumValues lists every ValueRef.
func (ValueRef) EnumValues() []string { return model.EnumStrings(valueRefs) }

// Valid reports whether r is a known ValueRef.
func (r ValueRef) Valid() bool { return slices.Contains(valueRefs, r) }

// UnmarshalText rejects unknown values.
func (r *ValueRef) UnmarshalText(b []byte) error {
	v, err := model.ParseEnum("value_ref", valueRefs, string(b))
	*r = v
	return err
}

// Resolve returns the list r refers to.
func (r ValueRef) Resolve(rules *Rules) []string {
	switch r {
	case ValueRefCriticalDomains:
		return model.EnumStrings(rules.CriticalDomains)
	}
	return nil
}

// ValueKind is the type of a predicate Value.
type ValueKind int

// ValueKind values.
const (
	ValueString ValueKind = iota + 1
	ValueStrings
	ValueInt
	ValueBool
)

// String names the kind for error messages.
func (k ValueKind) String() string {
	switch k {
	case ValueString:
		return "a string"
	case ValueStrings:
		return "a list of strings"
	case ValueInt:
		return "an integer"
	case ValueBool:
		return "a boolean"
	}
	return "no value"
}

// Value is a predicate's literal operand: a string, a list of strings, an integer or a boolean. It is a typed
// union, so nothing untyped reaches the engine.
type Value struct {
	kind ValueKind
	str  string
	strs []string
	num  int
	flag bool
}

// StringValue, StringsValue, IntValue and BoolValue build a Value.
func StringValue(s string) Value { return Value{kind: ValueString, str: s} }

// StringsValue builds a list Value.
func StringsValue(s ...string) Value { return Value{kind: ValueStrings, strs: slices.Clone(s)} }

// IntValue builds an integer Value.
func IntValue(n int) Value { return Value{kind: ValueInt, num: n} }

// BoolValue builds a boolean Value.
func BoolValue(b bool) Value { return Value{kind: ValueBool, flag: b} }

// Kind is the value's type.
func (v Value) Kind() ValueKind { return v.kind }

// Str is the string value ("" unless Kind is ValueString).
func (v Value) Str() string { return v.str }

// Strs is the list value (nil unless Kind is ValueStrings).
func (v Value) Strs() []string { return slices.Clone(v.strs) }

// Int is the integer value (0 unless Kind is ValueInt).
func (v Value) Int() int { return v.num }

// Bool is the boolean value (false unless Kind is ValueBool).
func (v Value) Bool() bool { return v.flag }

func (v Value) plain() any {
	switch v.kind {
	case ValueString:
		return v.str
	case ValueStrings:
		if v.strs == nil {
			return []string{}
		}
		return v.strs
	case ValueInt:
		return v.num
	case ValueBool:
		return v.flag
	}
	return nil
}

// JSON Schema type names for a Value's alternatives.
const (
	schemaString  = "string"
	schemaArray   = "array"
	schemaInteger = "integer"
	schemaBoolean = "boolean"
)

// JSONSchema describes a Value for schema generation: one of a string, a list of strings, an integer or a boolean.
func (Value) JSONSchema() *jsonschema.Schema {
	return &jsonschema.Schema{OneOf: []*jsonschema.Schema{
		{Type: schemaString},
		{Type: schemaArray, Items: &jsonschema.Schema{Type: schemaString}},
		{Type: schemaInteger},
		{Type: schemaBoolean},
	}}
}

// MarshalJSON renders the plain JSON value.
func (v Value) MarshalJSON() ([]byte, error) { return json.Marshal(v.plain()) }

// MarshalYAML renders the plain YAML value.
func (v Value) MarshalYAML() (any, error) { return v.plain(), nil }

// UnmarshalJSON accepts a string, a list of strings, an integer or a boolean.
func (v *Value) UnmarshalJSON(b []byte) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var raw any
	if err := dec.Decode(&raw); err != nil {
		return err
	}
	return v.set(raw)
}

// UnmarshalYAML accepts a string, a list of strings, an integer or a boolean.
func (v *Value) UnmarshalYAML(unmarshal func(any) error) error {
	var raw any
	if err := unmarshal(&raw); err != nil {
		return err
	}
	return v.set(raw)
}

// errValueType is the message for an operand of an unsupported type.
const errValueType = "value must be a string, a list of strings, an integer or a boolean, got %T"

func (v *Value) set(raw any) error {
	switch x := raw.(type) {
	case string:
		*v = StringValue(x)
	case bool:
		*v = BoolValue(x)
	case []any:
		return v.setStrings(x)
	default:
		n, ok := toInt(raw)
		if !ok {
			return fmt.Errorf(errValueType, raw)
		}
		*v = IntValue(n)
	}
	return nil
}

func (v *Value) setStrings(items []any) error {
	strs := make([]string, len(items))
	for i, item := range items {
		s, ok := item.(string)
		if !ok {
			return fmt.Errorf("value[%d]: expected a string, got %T", i, item)
		}
		strs[i] = s
	}
	*v = StringsValue(strs...)
	return nil
}

func toInt(raw any) (int, bool) {
	switch x := raw.(type) {
	case int:
		return x, true
	case int64:
		return int(x), true
	case uint64:
		return int(x), x <= math.MaxInt
	case float64:
		return int(x), x == math.Trunc(x) && math.Abs(x) <= math.MaxInt32
	case json.Number:
		n, err := x.Int64()
		return int(n), err == nil
	}
	return 0, false
}
