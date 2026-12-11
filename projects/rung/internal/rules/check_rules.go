package rules

import (
	"slices"
	"strings"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

func (r *Rules) checkRuleList() error {
	base := rulesPath("rules")
	if len(r.Rules) == 0 {
		return model.Invalid(base, msgEmpty)
	}
	for i, rule := range r.Rules {
		path := model.IndexPath(base, i)
		if err := r.checkRule(path, rule); err != nil {
			return err
		}
		if first := slices.IndexFunc(r.Rules, func(o Rule) bool { return o.ID == rule.ID }); first != i {
			return model.Invalid(model.FieldPath(path, "id"), "%q repeats the id of rules[%d]", rule.ID, first)
		}
	}
	return nil
}

func (r *Rules) checkRule(path string, rule Rule) error {
	checks := []func() error{
		func() error { return checkText(model.FieldPath(path, "id"), rule.ID) },
		func() error { return checkText(model.FieldPath(path, segWhy), rule.Why) },
		func() error {
			return checkNonNegative(model.FieldPath(path, "flag_context_over"), rule.FlagContextOver)
		},
		func() error { return CheckPredicate(model.FieldPath(path, "when"), rule.When) },
		func() error { return r.checkAction(model.FieldPath(path, "then"), rule.Then) },
	}
	return firstFailure(checks)
}

func (r *Rules) checkAction(path string, a Action) error {
	if err := model.CheckEnum(model.FieldPath(path, "pattern"), a.Pattern); err != nil {
		return err
	}
	profilePath := model.FieldPath(path, segProfile)
	if a.Pattern == model.PatternSingle {
		if err := r.checkProfile(profilePath, a.Profile); err != nil {
			return err
		}
	} else if a.Profile != "" {
		return model.Invalid(profilePath, "only pattern %q takes a profile", model.PatternSingle)
	}
	if a.CodePattern != "" {
		codePath := model.FieldPath(path, "code_pattern")
		if err := model.CheckEnum(codePath, a.CodePattern); err != nil {
			return err
		}
		if a.CodePattern.HasProfile() {
			return model.Invalid(codePath, "%q needs a profile; use a pattern without one", a.CodePattern)
		}
	}
	if a.ReviewPolicy == nil {
		return nil
	}
	return r.checkReviewPolicy(model.FieldPath(path, "review_policy"), *a.ReviewPolicy)
}

func (r *Rules) checkReviewPolicy(path string, p ReviewPolicyTemplate) error {
	checks := []func() error{
		func() error { return r.checkProfile(model.FieldPath(path, "reviewer_profile"), p.ReviewerProfile) },
		func() error { return r.checkProfile(model.FieldPath(path, "fix_profile"), p.FixProfile) },
		func() error { return checkNonNegative(model.FieldPath(path, "max_fix_rounds"), p.MaxFixRounds) },
		func() error { return model.CheckEnum(model.FieldPath(path, "on_unresolved"), p.OnUnresolved) },
	}
	return firstFailure(checks)
}

// CheckPredicate validates a predicate tree at path: each node is exactly one of all, any or a leaf; each leaf's
// op applies to its field, and its operand (value or value_ref) has the type and values the op needs.
func CheckPredicate(path string, p Predicate) error {
	forms := 0
	for _, set := range []bool{p.All != nil, p.Any != nil, p.hasLeaf()} {
		if set {
			forms++
		}
	}
	if forms != 1 {
		return model.Invalid(path, "a predicate needs exactly one of all, any or field/op")
	}
	switch p.Kind() {
	case PredicateAll:
		return checkChildren(model.FieldPath(path, keyAll), p.All)
	case PredicateAny:
		return checkChildren(model.FieldPath(path, keyAny), p.Any)
	case PredicateLeaf:
		return checkLeaf(path, p)
	}
	return nil
}

func checkChildren(path string, children []Predicate) error {
	for i, child := range children {
		if err := CheckPredicate(model.IndexPath(path, i), child); err != nil {
			return err
		}
	}
	return nil
}

func checkLeaf(path string, p Predicate) error {
	if err := model.CheckEnum(model.FieldPath(path, "field"), p.Field); err != nil {
		return err
	}
	opPath := model.FieldPath(path, "op")
	if err := model.CheckEnum(opPath, p.Op); err != nil {
		return err
	}
	allowed := OpsFor(p.Field)
	if !slices.Contains(allowed, p.Op) {
		return model.Invalid(opPath, "op %q does not apply to field %q; allowed ops: %s", p.Op, p.Field,
			strings.Join(model.EnumStrings(allowed), ", "))
	}
	return checkOperand(path, p)
}

// OperandKind is the Value kind op needs for field f, or 0 when the op takes no operand.
func OperandKind(f Field, op Op) ValueKind {
	switch op {
	case OpEq:
		return scalarKind(f)
	case OpIn, OpNotIn, OpIntersects:
		return ValueStrings
	case OpGte, OpGt:
		return ValueInt
	case OpVerifierLt, OpVerifierGte:
		return ValueString
	case OpNonempty, OpEmpty:
		return 0
	}
	return 0
}

func scalarKind(f Field) ValueKind {
	switch f.Kind() {
	case KindEnum:
		return ValueString
	case KindList:
		return ValueStrings
	case KindInt:
		return ValueInt
	case KindBool:
		return ValueBool
	}
	return 0
}

func checkOperand(path string, p Predicate) error {
	want := OperandKind(p.Field, p.Op)
	if p.ValueRef != "" {
		return checkValueRef(path, p)
	}
	valuePath := model.FieldPath(path, "value")
	if want == 0 {
		if p.Value != nil {
			return model.Invalid(valuePath, "op %q takes no value", p.Op)
		}
		return nil
	}
	if p.Value == nil {
		return model.Invalid(path, "op %q needs a value (%s)", p.Op, want)
	}
	if p.Value.Kind() != want {
		return model.Invalid(valuePath, "op %q on field %q needs %s, got %s", p.Op, p.Field, want, p.Value.Kind())
	}
	return checkMembers(valuePath, p.Field, *p.Value)
}

func checkValueRef(path string, p Predicate) error {
	refPath := model.FieldPath(path, "value_ref")
	if p.Value != nil {
		return model.Invalid(path, "value and value_ref are mutually exclusive")
	}
	if p.Op != OpIntersects {
		return model.Invalid(refPath, "only op %q takes a value_ref", OpIntersects)
	}
	return model.CheckEnum(refPath, p.ValueRef)
}

// checkMembers requires string operands to be values of the field's enum.
func checkMembers(path string, f Field, v Value) error {
	allowed := f.Values()
	if allowed == nil {
		return nil
	}
	var members []string
	switch v.Kind() {
	case ValueString:
		members = []string{v.Str()}
	case ValueStrings:
		members = v.Strs()
	case ValueInt, ValueBool:
		return nil
	}
	for i, m := range members {
		if !slices.Contains(allowed, m) {
			at := path
			if v.Kind() == ValueStrings {
				at = model.IndexPath(path, i)
			}
			return model.Invalid(at, "%q is not a %s value; allowed values: %s", m, f, strings.Join(allowed, ", "))
		}
	}
	return nil
}
