package engine

import (
	"slices"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

// evaluate reports whether the descriptor satisfies the predicate. An empty all is true and an empty any is
// false, as in the Python selector.
func evaluate(p rules.Predicate, d model.Descriptor, r *rules.Rules) bool {
	switch p.Kind() {
	case rules.PredicateAll:
		return !slices.ContainsFunc(p.All, func(sub rules.Predicate) bool { return !evaluate(sub, d, r) })
	case rules.PredicateAny:
		return slices.ContainsFunc(p.Any, func(sub rules.Predicate) bool { return evaluate(sub, d, r) })
	case rules.PredicateLeaf:
		return evaluateLeaf(p, d, r)
	}
	return false
}

// operand is the value a leaf compares against: the resolved value_ref, else its value (zero when it takes none).
func operand(p rules.Predicate, r *rules.Rules) rules.Value {
	if p.ValueRef != "" {
		return rules.StringsValue(p.ValueRef.Resolve(r)...)
	}
	if p.Value == nil {
		return rules.Value{}
	}
	return *p.Value
}

func evaluateLeaf(p rules.Predicate, d model.Descriptor, r *rules.Rules) bool {
	actual, wanted := fieldValue(d, p.Field), operand(p, r)
	switch p.Op {
	case rules.OpEq:
		return sameValue(actual, wanted)
	case rules.OpIn:
		return slices.Contains(wanted.Strs(), actual.Str())
	case rules.OpNotIn:
		return !slices.Contains(wanted.Strs(), actual.Str())
	case rules.OpGte:
		return actual.Int() >= wanted.Int()
	case rules.OpGt:
		return actual.Int() > wanted.Int()
	case rules.OpIntersects:
		want := wanted.Strs()
		return slices.ContainsFunc(actual.Strs(), func(s string) bool { return slices.Contains(want, s) })
	case rules.OpVerifierLt:
		return !verifierAtLeast(actual.Str(), wanted.Str(), r)
	case rules.OpVerifierGte:
		return verifierAtLeast(actual.Str(), wanted.Str(), r)
	case rules.OpNonempty:
		return len(actual.Strs()) > 0
	case rules.OpEmpty:
		return len(actual.Strs()) == 0
	}
	return false
}

// verifierAtLeast reports whether verifier actual is at least as strong as wanted in rules.verifier_order.
func verifierAtLeast(actual, wanted string, r *rules.Rules) bool {
	return slices.Index(r.VerifierOrder, model.Verifier(actual)) >= slices.Index(r.VerifierOrder, model.Verifier(wanted))
}

// sameValue is Python ==: values of different kinds are never equal.
func sameValue(a, b rules.Value) bool {
	if a.Kind() != b.Kind() {
		return false
	}
	switch a.Kind() {
	case rules.ValueString:
		return a.Str() == b.Str()
	case rules.ValueStrings:
		return slices.Equal(a.Strs(), b.Strs())
	case rules.ValueInt:
		return a.Int() == b.Int()
	case rules.ValueBool:
		return a.Bool() == b.Bool()
	}
	return true
}

// fieldValue reads one descriptor field, after defaults, as a typed value.
func fieldValue(d model.Descriptor, f rules.Field) rules.Value {
	switch f {
	case rules.FieldWorkKind:
		return rules.StringValue(string(d.WorkKind))
	case rules.FieldVerifier:
		return rules.StringValue(string(d.Verifier))
	case rules.FieldSpecPrecision:
		return rules.StringValue(string(d.SpecPrecision))
	case rules.FieldNovelty:
		return rules.StringValue(string(d.Novelty))
	case rules.FieldPriorFailure:
		return rules.StringValue(string(d.Failure()))
	case rules.FieldRiskDomains:
		return rules.StringsValue(model.EnumStrings(d.RiskDomains)...)
	case rules.FieldIndependentSeams:
		return rules.IntValue(d.IndependentSeams)
	case rules.FieldEstContextTokens:
		return rules.IntValue(d.EstContextTokens)
	case rules.FieldDepth:
		return rules.IntValue(d.Depth)
	case rules.FieldAttempt:
		return rules.IntValue(d.Attempt)
	case rules.FieldWritesCode:
		return rules.BoolValue(d.WritesCode)
	case rules.FieldNeedsCodeUnderstanding:
		return rules.BoolValue(d.NeedsCode())
	case rules.FieldLocalOnly:
		return rules.BoolValue(d.IsLocalOnly())
	}
	return rules.Value{}
}
