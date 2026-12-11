package engine

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

// Unit tests of the engine's own paths. The helper names here must not clash with those of parity_test.go and
// vectors_test.go, which share the package.

const (
	skippedRuleID = "R2"
	catchAllWhy   = "catch-all"
)

// catchAll is a rule that matches every descriptor.
func catchAll(id string) rules.Rule {
	return rules.Rule{
		ID:   id,
		When: rules.Predicate{All: []rules.Predicate{}},
		Then: rules.Action{Pattern: model.PatternSingle, Profile: model.ProfileP2},
		Why:  catchAllWhy,
	}
}

func TestSelectErrors(t *testing.T) {
	onlySkipped := func(r *rules.Rules) { r.Rules = []rules.Rule{catchAll(skippedRuleID)} }
	tests := []struct {
		name   string
		damage func(*rules.Rules)
		ov     *model.UserOverride
		want   error
	}{
		{"no rules", func(r *rules.Rules) { r.Rules = nil }, nil, ErrNoRuleMatched},
		{"single override skips the only rule", onlySkipped,
			&model.UserOverride{Pattern: model.PatternSingle}, ErrNoRuleMatched},
		{"profile override skips the only rule", onlySkipped,
			&model.UserOverride{Profile: model.ProfileP3}, ErrNoRuleMatched},
		{"forced decompose without its rule", func(r *rules.Rules) { r.Override.DecomposeRule = "missing" },
			&model.UserOverride{Pattern: model.PatternDecompose}, ErrNoRuleMatched},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := loadRules(t)
			tt.damage(r)
			d := descriptorOf(t, vecImplement)
			d.UserOverride = tt.ov
			if _, err := Select(d, r); !errors.Is(err, tt.want) {
				t.Fatalf("Select error = %v, want %v", err, tt.want)
			}
		})
	}
	t.Run("nil rules", func(t *testing.T) {
		if _, err := Select(descriptorOf(t, vecImplement), nil); !errors.Is(err, errNilRules) {
			t.Fatalf("Select error = %v, want %v", err, errNilRules)
		}
	})
}

// TestOffLadderOverrideProfile rejects an override profile the ladder lacks, whether the descriptor or the rules
// defaults set it.
func TestOffLadderOverrideProfile(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*model.Descriptor, *rules.Rules)
	}{
		{"descriptor", func(d *model.Descriptor, _ *rules.Rules) {
			d.UserOverride = &model.UserOverride{Profile: model.ProfileP4M}
		}},
		{"defaults", func(d *model.Descriptor, r *rules.Rules) {
			d.UserOverride = nil
			r.Defaults.UserOverride = model.UserOverride{Profile: model.ProfileP4M}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, d := loadRules(t), descriptorOf(t, vecImplement)
			delete(r.Ladder, model.ProfileP4M)
			tt.setup(&d, r)
			_, err := Select(d, r)
			var verr *model.ValidationError
			if !errors.As(err, &verr) || verr.Path != "$.user_override.profile" {
				t.Fatalf("Select error = %v, want a validation error at $.user_override.profile", err)
			}
		})
	}
}

// TestSelectLeavesRulesAlone runs every vector and checks the rules are unchanged afterwards.
func TestSelectLeavesRulesAlone(t *testing.T) {
	r, pristine := loadRules(t), loadRules(t)
	for _, v := range loadVectors(t) {
		mustSelect(t, decodeDescriptor(t, v.Descriptor), r)
	}
	if !reflect.DeepEqual(r, pristine) {
		t.Fatal("Select changed the rules")
	}
}

// TestDefaultRulesParity checks the embedded default rules select exactly what the Python selector does.
func TestDefaultRulesParity(t *testing.T) {
	r, err := rules.Load("")
	if err != nil {
		t.Fatal(err)
	}
	responses := loadResponses(t)
	for i, v := range loadVectors(t) {
		encoded, err := model.MarshalJSON(mustSelect(t, decodeDescriptor(t, v.Descriptor), r))
		if err != nil {
			t.Fatal(err)
		}
		if compactJSON(t, encoded) != compactJSON(t, responses[i]) {
			t.Errorf("%s: got %s\nwant %s", v.Name, compactJSON(t, encoded), compactJSON(t, responses[i]))
		}
	}
}

// TestTerminalRetryIsUnchanged covers R0 on a refine_spec result for a failure other than ambiguity.
func TestTerminalRetryIsUnchanged(t *testing.T) {
	d := descriptorOf(t, vecImplement)
	d.SpecPrecision, d.Attempt, d.PriorFailure = model.SpecAmbiguous, 1, model.FailureValidation
	got := mustSelect(t, d, loadRules(t))
	if got.Pattern != model.PatternRefineSpec || got.Rule != "R1" || got.Effort != nil {
		t.Fatalf("got %s via %s, want refine_spec via R1", got.Pattern, got.Rule)
	}
}

// leaf builds a predicate leaf; a nil operand means the op takes none.
func leaf(f rules.Field, op rules.Op, operand *rules.Value) rules.Predicate {
	return rules.Predicate{Field: f, Op: op, Value: operand}
}

func TestEvaluate(t *testing.T) {
	str := func(s string) *rules.Value { return model.Ptr(rules.StringValue(s)) }
	strs := func(s ...string) *rules.Value { return model.Ptr(rules.StringsValue(s...)) }
	num := func(n int) *rules.Value { return model.Ptr(rules.IntValue(n)) }
	flag := func(b bool) *rules.Value { return model.Ptr(rules.BoolValue(b)) }
	auth := string(model.RiskAuth)
	d := model.Descriptor{
		WorkKind: model.WorkImplement, WritesCode: true, Verifier: model.VerifierUnitTests,
		SpecPrecision: model.SpecClear, Novelty: model.NoveltyNovel, RiskDomains: []model.RiskDomain{model.RiskAuth},
		IndependentSeams: 2, EstContextTokens: 1000, Depth: 1, Attempt: 3,
	}
	tests := []struct {
		name string
		pred rules.Predicate
		want bool
	}{
		{"work_kind eq", leaf(rules.FieldWorkKind, rules.OpEq, str("implement")), true},
		{"spec in", leaf(rules.FieldSpecPrecision, rules.OpIn, strs("clear", "exact")), true},
		{"novelty not_in", leaf(rules.FieldNovelty, rules.OpNotIn, strs("novel")), false},
		{"prior_failure absent is none", leaf(rules.FieldPriorFailure, rules.OpEq, str("none")), true},
		{"seams gte", leaf(rules.FieldIndependentSeams, rules.OpGte, num(2)), true},
		{"context gt", leaf(rules.FieldEstContextTokens, rules.OpGt, num(1000)), false},
		{"depth eq", leaf(rules.FieldDepth, rules.OpEq, num(1)), true},
		{"attempt eq", leaf(rules.FieldAttempt, rules.OpEq, num(2)), false},
		{"risk intersects", leaf(rules.FieldRiskDomains, rules.OpIntersects, strs("billing", auth)), true},
		{"risk intersects nothing", leaf(rules.FieldRiskDomains, rules.OpIntersects, strs("billing")), false},
		{"risk nonempty", leaf(rules.FieldRiskDomains, rules.OpNonempty, nil), true},
		{"risk empty", leaf(rules.FieldRiskDomains, rules.OpEmpty, nil), false},
		{"critical domains ref", rules.Predicate{Field: rules.FieldRiskDomains, Op: rules.OpIntersects,
			ValueRef: rules.ValueRefCriticalDomains}, true},
		{"verifier_gte", leaf(rules.FieldVerifier, rules.OpVerifierGte, str("lint_build")), true},
		{"verifier_lt", leaf(rules.FieldVerifier, rules.OpVerifierLt, str("lint_build")), false},
		{"writes_code eq", leaf(rules.FieldWritesCode, rules.OpEq, flag(true)), true},
		{"needs_code absent is true", leaf(rules.FieldNeedsCodeUnderstanding, rules.OpEq, flag(true)), true},
		{"local_only absent is true", leaf(rules.FieldLocalOnly, rules.OpEq, flag(false)), false},
		{"eq across kinds", leaf(rules.FieldDepth, rules.OpEq, str("1")), false},
		{"unknown op", leaf(rules.FieldDepth, rules.Op("near"), num(1)), false},
		{"empty all", rules.Predicate{All: []rules.Predicate{}}, true},
		{"empty any", rules.Predicate{Any: []rules.Predicate{}}, false},
		{"any one holds", rules.Predicate{Any: []rules.Predicate{
			leaf(rules.FieldDepth, rules.OpEq, num(0)), leaf(rules.FieldDepth, rules.OpEq, num(1)),
		}}, true},
		{"all one fails", rules.Predicate{All: []rules.Predicate{
			leaf(rules.FieldDepth, rules.OpEq, num(1)), leaf(rules.FieldAttempt, rules.OpEq, num(0)),
		}}, false},
	}
	r := loadRules(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := evaluate(tt.pred, d, r); got != tt.want {
				encoded, _ := json.Marshal(tt.pred)
				t.Errorf("evaluate(%s) = %v, want %v", encoded, got, tt.want)
			}
		})
	}
}

func TestSameValue(t *testing.T) {
	tests := []struct {
		name string
		a, b rules.Value
		want bool
	}{
		{"strings equal", rules.StringsValue("a", "b"), rules.StringsValue("a", "b"), true},
		{"strings differ", rules.StringsValue("a"), rules.StringsValue("b"), false},
		{"bools differ", rules.BoolValue(true), rules.BoolValue(false), false},
		{"kinds differ", rules.IntValue(1), rules.BoolValue(true), false},
		{"both empty", rules.Value{}, rules.Value{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sameValue(tt.a, tt.b); got != tt.want {
				t.Errorf("sameValue = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFieldValueUnknownField(t *testing.T) {
	if got := fieldValue(model.Descriptor{}, rules.Field("colour")); got.Kind() != 0 {
		t.Errorf("unknown field kind = %v, want none", got.Kind())
	}
}

func TestClampEffort(t *testing.T) {
	tests := []struct {
		name   string
		effort model.Effort
		family model.Family
		want   model.Effort
	}{
		{"within range", model.EffortHigh, model.FamilyOpus, model.EffortHigh},
		{"raised to the family minimum", model.EffortLow, model.FamilyOpus, model.EffortMedium},
		{"lowered to the family maximum", model.EffortMax, model.FamilyOpus, model.EffortHigh},
		{"unknown family keeps the effort", model.EffortHigh, model.Family("other"), model.EffortHigh},
		{"unknown effort is unchanged", model.Effort("extreme"), model.FamilyOpus, model.Effort("extreme")},
	}
	r := loadRules(t)
	r.Families[model.FamilyOpus] = rules.FamilyLimits{MinEffort: model.EffortMedium, MaxEffort: model.EffortHigh}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := clampEffort(tt.effort, tt.family, r); got != tt.want {
				t.Errorf("clampEffort = %s, want %s", got, tt.want)
			}
		})
	}
}
