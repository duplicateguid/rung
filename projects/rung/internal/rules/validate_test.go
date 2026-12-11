package rules

import (
	"errors"
	"strings"
	"testing"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

func mustRule(t *testing.T, r *Rules, id string) *Rule {
	t.Helper()
	for i := range r.Rules {
		if r.Rules[i].ID == id {
			return &r.Rules[i]
		}
	}
	t.Fatalf("no rule %s", id)
	return nil
}

func TestValidateRejects(t *testing.T) {
	leaf := func(f Field, op Op, v *Value) Predicate { return Predicate{Field: f, Op: op, Value: v} }
	val := func(v Value) *Value { return &v }
	tests := []struct {
		name   string
		mutate func(t *testing.T, r *Rules)
		want   string
	}{
		{"loop cap", func(_ *testing.T, r *Rules) { r.LoopCap = -1 }, "rules.loop_cap: -1 must not be negative"},
		{"effort order short", func(_ *testing.T, r *Rules) { r.EffortOrder = r.EffortOrder[:4] },
			"rules.effort_order: must list each of low, medium, high, xhigh, max exactly once"},
		{"effort order repeat", func(_ *testing.T, r *Rules) { r.EffortOrder[4] = model.EffortLow },
			`rules.effort_order[4]: "low" is listed twice`},
		{"effort order bad", func(_ *testing.T, r *Rules) { r.EffortOrder[0] = "tiny" }, "rules.effort_order[0]:"},
		{"verifier order", func(_ *testing.T, r *Rules) { r.VerifierOrder = nil }, "rules.verifier_order: must list"},
		{"families empty", func(_ *testing.T, r *Rules) { r.Families = nil }, "rules.families: must not be empty"},
		{"family key", func(_ *testing.T, r *Rules) { r.Families["gpt"] = FamilyLimits{} }, "rules.families.gpt:"},
		{"family min", func(_ *testing.T, r *Rules) {
			r.Families[model.FamilyOpus] = FamilyLimits{MinEffort: "zero", MaxEffort: model.EffortMax}
		}, "rules.families.opus.min_effort:"},
		{"family max", func(_ *testing.T, r *Rules) {
			r.Families[model.FamilyOpus] = FamilyLimits{MinEffort: model.EffortLow}
		}, "rules.families.opus.max_effort:"},
		{"family inverted", func(_ *testing.T, r *Rules) {
			r.Families[model.FamilyOpus] = FamilyLimits{MinEffort: model.EffortMax, MaxEffort: model.EffortLow}
		}, `rules.families.opus: min_effort "max" is above max_effort "low"`},
		{"ladder empty", func(_ *testing.T, r *Rules) { r.Ladder = nil }, "rules.ladder: must not be empty"},
		{"ladder order key", func(_ *testing.T, r *Rules) {
			delete(r.Ladder, model.ProfileP0)
			r.ReviewWhenCodeProfiles = nil
		}, `rules.ladder_order[0]: "P0" is not a ladder key; ladder keys: P1, P2, P2L`},
		{"ladder order repeat", func(_ *testing.T, r *Rules) {
			r.LadderOrder = append(r.LadderOrder, model.ProfileP2)
		}, `rules.ladder_order[8]: "P2" is listed twice`},
		{"ladder bad key", func(_ *testing.T, r *Rules) {
			r.Ladder["P9"] = Rung{ModelFamily: model.FamilyOpus, Effort: model.EffortLow, EscalatesTo: model.NextHuman}
		}, "rules.ladder.P9:"},
		{"rung family", func(_ *testing.T, r *Rules) {
			delete(r.Families, model.FamilyMAI)
		}, `rules.ladder.P1.model_family: "mai" is not a key of rules.families`},
		{"rung effort", func(_ *testing.T, r *Rules) {
			e := r.Ladder[model.ProfileP0]
			e.Effort = "tiny"
			r.Ladder[model.ProfileP0] = e
		}, "rules.ladder.P0.effort:"},
		{"rung escalates loop", func(_ *testing.T, r *Rules) {
			e := r.Ladder[model.ProfileP0]
			e.EscalatesTo = model.NextReviewLoop
			r.Ladder[model.ProfileP0] = e
		}, `rules.ladder.P0.escalates_to: "review_loop" is neither a ladder key nor "human"`},
		{"rung escalates missing", func(_ *testing.T, r *Rules) {
			delete(r.Ladder, model.ProfileP2L)
			r.LadderOrder = []model.Profile{model.ProfileP0}
			r.Execution.CloudProfiles = nil
		}, `rules.ladder.P0.escalates_to: "P2L" is not a ladder key`},
		{"defaults failure", func(_ *testing.T, r *Rules) { r.Defaults.PriorFailure = "" },
			"rules.defaults.prior_failure:"},
		{"defaults override", func(_ *testing.T, r *Rules) {
			r.Defaults.UserOverride = model.UserOverride{Pattern: model.PatternHuman}
		}, "rules.defaults.user_override.pattern:"},
		{"review profiles", func(_ *testing.T, r *Rules) { r.ReviewWhenCodeProfiles = []model.Profile{"P9"} },
			"rules.review_when_code_profiles[0]:"},
		{"critical domains", func(_ *testing.T, r *Rules) { r.CriticalDomains = []model.RiskDomain{"x"} },
			"rules.critical_domains[0]:"},
		{"unit work kinds", func(_ *testing.T, r *Rules) { r.UnitRules.ChildSessionWorkKinds[0] = "x" },
			"rules.unit_rules.child_session_work_kinds[0]:"},
		{"unit patterns", func(_ *testing.T, r *Rules) { r.UnitRules.ChildSessionPatterns[0] = "x" },
			"rules.unit_rules.child_session_patterns[0]:"},
		{"unit placeholder", func(_ *testing.T, r *Rules) { r.UnitRules.PRTargetPlaceholder = " " },
			"rules.unit_rules.pr_target_placeholder: must not be empty"},
		{"cloud profiles", func(_ *testing.T, r *Rules) { r.Execution.CloudProfiles[0] = "P9" },
			"rules.execution.cloud_profiles[0]:"},
		{"cloud patterns", func(_ *testing.T, r *Rules) { r.Execution.CloudPatterns[0] = "x" },
			"rules.execution.cloud_patterns[0]:"},
		{"cloud work kinds", func(_ *testing.T, r *Rules) { r.Execution.CloudExcludedWorkKinds[0] = "x" },
			"rules.execution.cloud_excluded_work_kinds[0]:"},
		{"decompose profile", func(_ *testing.T, r *Rules) { r.Patterns.Decompose.CoordinatorProfile = "" },
			"rules.patterns.decompose.coordinator_profile:"},
		{"loop coordinator", func(_ *testing.T, r *Rules) { r.Patterns.ReviewLoop.CoordinatorProfile = "P9" },
			"rules.patterns.review_loop.coordinator_profile:"},
		{"loop novelty missing", func(_ *testing.T, r *Rules) {
			delete(r.Patterns.ReviewLoop.Implement.ByNovelty, model.NoveltyNovel)
		}, `rules.patterns.review_loop.implement.by_novelty: missing novelty "novel"`},
		{"loop novelty profile", func(_ *testing.T, r *Rules) {
			r.Patterns.ReviewLoop.Implement.ByNovelty[model.NoveltyNovel] = "P9"
		}, "rules.patterns.review_loop.implement.by_novelty.novel:"},
		{"loop implement unit", func(_ *testing.T, r *Rules) { r.Patterns.ReviewLoop.Implement.Unit = "" },
			"rules.patterns.review_loop.implement.unit:"},
		{"loop review profile", func(_ *testing.T, r *Rules) { r.Patterns.ReviewLoop.Review.Profile = "" },
			"rules.patterns.review_loop.review.profile:"},
		{"loop review unit", func(_ *testing.T, r *Rules) { r.Patterns.ReviewLoop.Review.Unit = "" },
			"rules.patterns.review_loop.review.unit:"},
		{"loop fix profile", func(_ *testing.T, r *Rules) { r.Patterns.ReviewLoop.Fix.Profile = "" },
			"rules.patterns.review_loop.fix.profile:"},
		{"loop fix unit", func(_ *testing.T, r *Rules) { r.Patterns.ReviewLoop.Fix.Unit = "" },
			"rules.patterns.review_loop.fix.unit:"},
		{"loop cycles", func(_ *testing.T, r *Rules) { r.Patterns.ReviewLoop.MaxCycles = -1 },
			"rules.patterns.review_loop.max_cycles:"},
		{"loop exhausted", func(_ *testing.T, r *Rules) { r.Patterns.ReviewLoop.OnExhausted = "" },
			"rules.patterns.review_loop.on_exhausted:"},
		{"escalation rule", func(_ *testing.T, r *Rules) { r.Escalation.Rule = "" },
			"rules.escalation.rule: must not be empty"},
		{"escalation attempts", func(_ *testing.T, r *Rules) { r.Escalation.MaxAttempt = 0 },
			"rules.escalation.max_attempt: 0 is below minimum 1"},
		{"escalation failure", func(_ *testing.T, r *Rules) { r.Escalation.AmbiguityFailure = "" },
			"rules.escalation.ambiguity_failure:"},
		{"escalation profile", func(_ *testing.T, r *Rules) { r.Escalation.CodeLoopProfile = "P9" },
			"rules.escalation.code_loop_profile:"},
		{"escalation pattern", func(_ *testing.T, r *Rules) { r.Escalation.CodeLoopPattern = "" },
			"rules.escalation.code_loop_pattern:"},
		{"escalation efforts", func(_ *testing.T, r *Rules) { r.Escalation.OffLadderEfforts[0] = "" },
			"rules.escalation.off_ladder_efforts[0]:"},
		{"loop note placeholder", func(_ *testing.T, r *Rules) { r.Escalation.LoopEscalationNote = "after {tries}" },
			"rules.escalation.loop_escalation_note: unknown placeholder {tries}; allowed: {attempt}"},
		{"override note brace", func(_ *testing.T, r *Rules) { r.Escalation.OverrideNote = "set {profile" },
			"rules.escalation.override_note: unbalanced brace in template"},
		{"override rule", func(_ *testing.T, r *Rules) { r.Override.Rule = "" },
			"rules.override.rule: must not be empty"},
		{"profile note", func(_ *testing.T, r *Rules) { r.Override.ProfileNote = "" },
			"rules.override.profile_note: must not be empty"},
		{"single skips", func(_ *testing.T, r *Rules) { r.Override.SingleSkips = []string{"R2", "R9"} },
			`rules.override.single_skips[1]: "R9" is not a rule id`},
		{"decompose rule missing", func(_ *testing.T, r *Rules) { r.Override.DecomposeRule = "R9" },
			`rules.override.decompose_rule: "R9" is not a rule id`},
		{"decompose rule pattern", func(_ *testing.T, r *Rules) { r.Override.DecomposeRule = "R1" },
			`rules.override.decompose_rule: rule "R1" does not select pattern "decompose"`},
		{"no rules", func(_ *testing.T, r *Rules) { r.Rules = nil }, "rules.rules: must not be empty"},
		{"rule id", func(t *testing.T, r *Rules) { mustRule(t, r, "R1").ID = "" }, "rules.rules[0].id: must not be empty"},
		{"rule id repeat", func(t *testing.T, r *Rules) { mustRule(t, r, "R2b").ID = "R2" },
			`rules.rules[2].id: "R2" repeats the id of rules[1]`},
		{"rule why", func(t *testing.T, r *Rules) { mustRule(t, r, "R1").Why = "" }, "rules.rules[0].why:"},
		{"flag context", func(t *testing.T, r *Rules) { mustRule(t, r, "R3.5").FlagContextOver = -5 },
			"rules.rules[9].flag_context_over: -5 must not be negative"},
		{"then pattern", func(t *testing.T, r *Rules) { mustRule(t, r, "R1").Then.Pattern = "" },
			"rules.rules[0].then.pattern:"},
		{"single without profile", func(t *testing.T, r *Rules) { mustRule(t, r, "R3.1").Then.Profile = "" },
			`rules.rules[5].then.profile: "" is not a ladder key`},
		{"profile on loop", func(t *testing.T, r *Rules) { mustRule(t, r, "R4a").Then.Profile = model.ProfileP2 },
			`rules.rules[10].then.profile: only pattern "single" takes a profile`},
		{"code pattern bad", func(t *testing.T, r *Rules) { mustRule(t, r, "R6.2").Then.CodePattern = "x" },
			"rules.rules[14].then.code_pattern:"},
		{"code pattern single", func(t *testing.T, r *Rules) {
			mustRule(t, r, "R6.2").Then.CodePattern = model.PatternSingle
		}, `rules.rules[14].then.code_pattern: "single" needs a profile`},
		{"policy reviewer", func(t *testing.T, r *Rules) { mustRule(t, r, "R4b").Then.ReviewPolicy.ReviewerProfile = "" },
			"rules.rules[11].then.review_policy.reviewer_profile:"},
		{"policy fix", func(t *testing.T, r *Rules) { mustRule(t, r, "R4b").Then.ReviewPolicy.FixProfile = "P9" },
			"rules.rules[11].then.review_policy.fix_profile:"},
		{"policy rounds", func(t *testing.T, r *Rules) { mustRule(t, r, "R4b").Then.ReviewPolicy.MaxFixRounds = -1 },
			"rules.rules[11].then.review_policy.max_fix_rounds:"},
		{"policy unresolved", func(t *testing.T, r *Rules) { mustRule(t, r, "R4b").Then.ReviewPolicy.OnUnresolved = "" },
			"rules.rules[11].then.review_policy.on_unresolved:"},
		{"predicate empty", func(t *testing.T, r *Rules) { mustRule(t, r, "R3.1").When = Predicate{} },
			"rules.rules[5].when: a predicate needs exactly one of all, any or field/op"},
		{"predicate two forms", func(t *testing.T, r *Rules) {
			mustRule(t, r, "R3.1").When.All = []Predicate{}
		}, "rules.rules[5].when: a predicate needs exactly one"},
		{"predicate nested", func(t *testing.T, r *Rules) {
			mustRule(t, r, "R2").When.All[1].Any[1].Op = OpNonempty
		}, `rules.rules[1].when.all[1].any[1].op: op "nonempty" does not apply to field "est_context_tokens"; allowed ops: eq, gte, gt`},
		{"leaf field", func(t *testing.T, r *Rules) { mustRule(t, r, "R3.1").When.Field = "colour" },
			"rules.rules[5].when.field:"},
		{"leaf op", func(t *testing.T, r *Rules) { mustRule(t, r, "R3.1").When.Op = "lt" },
			"rules.rules[5].when.op:"},
		{"value missing", func(t *testing.T, r *Rules) { mustRule(t, r, "R3.1").When.Value = nil },
			`rules.rules[5].when: op "eq" needs a value (a string)`},
		{"value type", func(t *testing.T, r *Rules) { mustRule(t, r, "R3.1").When.Value = val(IntValue(1)) },
			`rules.rules[5].when.value: op "eq" on field "work_kind" needs a string, got an integer`},
		{"value member", func(t *testing.T, r *Rules) {
			mustRule(t, r, "R3.1").When.Value = val(StringValue("coordinating"))
		}, `rules.rules[5].when.value: "coordinating" is not a work_kind value; allowed values: coordinate`},
		{"value list member", func(t *testing.T, r *Rules) {
			mustRule(t, r, "R1").When.All[1].Value = val(StringsValue("review", "audit"))
		}, `rules.rules[0].when.all[1].value[1]: "audit" is not a work_kind value`},
		{"verifier member", func(t *testing.T, r *Rules) {
			mustRule(t, r, "R5").When.All[1].Value = val(StringValue("compiles"))
		}, `rules.rules[12].when.all[1].value: "compiles" is not a verifier value`},
		{"no value op given value", func(t *testing.T, r *Rules) {
			mustRule(t, r, "R3.3").When.All[1].Value = val(BoolValue(true))
		}, `rules.rules[7].when.all[1].value: op "nonempty" takes no value`},
		{"value and ref", func(t *testing.T, r *Rules) {
			mustRule(t, r, "R4a").When.All[2].Any[0].Value = val(StringsValue("auth"))
		}, "rules.rules[10].when.all[2].any[0]: value and value_ref are mutually exclusive"},
		{"ref on other op", func(t *testing.T, r *Rules) {
			mustRule(t, r, "R3.1").When = Predicate{Field: FieldRiskDomains, Op: OpNonempty, ValueRef: ValueRefCriticalDomains}
		}, `rules.rules[5].when.value_ref: only op "intersects" takes a value_ref`},
		{"ref unknown", func(t *testing.T, r *Rules) { mustRule(t, r, "R4a").When.All[2].Any[0].ValueRef = "x" },
			"rules.rules[10].when.all[2].any[0].value_ref:"},
		{"bool field", func(t *testing.T, r *Rules) {
			mustRule(t, r, "R3.1").When = leaf(FieldLocalOnly, OpEq, val(StringValue("yes")))
		}, `rules.rules[5].when.value: op "eq" on field "local_only" needs a boolean, got a string`},
		{"version", func(_ *testing.T, r *Rules) { r.Version = "" }, "rules.version: must not be empty"},
		{"persona", func(_ *testing.T, r *Rules) { r.Patterns.ReviewLoop.Persona = "" },
			"rules.patterns.review_loop.persona: must not be empty"},
		{"loop why", func(_ *testing.T, r *Rules) { r.Escalation.LoopExhaustedWhy = " " },
			"rules.escalation.loop_exhausted_why: must not be empty"},
		{"rung name", func(_ *testing.T, r *Rules) {
			e := r.Ladder[model.ProfileP4]
			e.Name = ""
			r.Ladder[model.ProfileP4] = e
		}, "rules.ladder.P4.name: must not be empty"},
		{"rate negative", func(_ *testing.T, r *Rules) { r.Pricing.Rates["haiku"] = Rate{Input: -1} },
			"rules.pricing.rates.haiku: rates must not be negative"},
		{"tier threshold", func(_ *testing.T, r *Rules) { r.Pricing.Rates["haiku"] = Rate{LongPrompt: &RateTier{}} },
			"rules.pricing.rates.haiku.long_prompt.above_input_tokens: must be at least 1"},
		{"tier rate negative", func(_ *testing.T, r *Rules) {
			r.Pricing.Rates["haiku"] = Rate{LongPrompt: &RateTier{AboveInputTokens: 1, CacheWrite1h: -1}}
		}, "rules.pricing.rates.haiku.long_prompt: rates must not be negative"},
		{"fast rate negative", func(_ *testing.T, r *Rules) {
			r.Pricing.Rates["haiku"] = Rate{Fast: &FastRate{CachedInput: -1}}
		}, "rules.pricing.rates.haiku.fast: rates must not be negative"},
		{"speed empty", func(_ *testing.T, r *Rules) { r.Pricing.Modifiers.FastSpeeds = []string{" "} },
			"rules.pricing.modifiers.fast_speeds[0]: must not be empty"},
		{"speed in both lists", func(_ *testing.T, r *Rules) { r.Pricing.Modifiers.FastSpeeds = []string{"standard"} },
			`rules.pricing.modifiers.fast_speeds[0]: "standard" is listed twice`},
		{"geo standard and surcharged", func(_ *testing.T, r *Rules) {
			r.Pricing.Modifiers.StandardGeos = []string{"global", "us"}
		}, `rules.pricing.modifiers.geos[0].geo: "us" is listed twice`},
		{"geo empty", func(_ *testing.T, r *Rules) { r.Pricing.Modifiers.Geos[0].Geo = "" },
			"rules.pricing.modifiers.geos[0].geo: must not be empty"},
		{"geo multiplier", func(_ *testing.T, r *Rules) { r.Pricing.Modifiers.Geos[0].Multiplier = 0 },
			"rules.pricing.modifiers.geos[0].multiplier: must be greater than 0"},
		{"geo rate key", func(_ *testing.T, r *Rules) { r.Pricing.Modifiers.Geos[0].Rates = []string{"gpt"} },
			`rules.pricing.modifiers.geos[0].rates[0]: "gpt" is not a key of rules.pricing.rates`},
		{"geo rate twice", func(_ *testing.T, r *Rules) {
			r.Pricing.Modifiers.Geos[0].Rates = []string{"sonnet", "sonnet"}
		}, `rules.pricing.modifiers.geos[0].rates[1]: "sonnet" is listed twice`},
		{"price regexp", func(_ *testing.T, r *Rules) { r.Pricing.Models[0].Match = "(" },
			"rules.pricing.models[0].match: invalid regular expression"},
		{"price rate key", func(_ *testing.T, r *Rules) { r.Pricing.Models[1].Rate = "gpt" },
			`rules.pricing.models[1].rate: "gpt" is not a key of rules.pricing.rates`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := loadFixture(t)
			tt.mutate(t, r)
			err := r.Validate()
			var ve *model.ValidationError
			if !errors.As(err, &ve) || !strings.HasPrefix(err.Error(), tt.want) {
				t.Fatalf("error = %v, want prefix %q", err, tt.want)
			}
		})
	}
}

func TestValidateAcceptsVariants(t *testing.T) {
	tests := map[string]func(t *testing.T, r *Rules){
		"any empty": func(t *testing.T, r *Rules) { mustRule(t, r, "R8.2").When = Predicate{Any: []Predicate{}} },
		"int eq": func(t *testing.T, r *Rules) {
			mustRule(t, r, "R3.1").When = Predicate{Field: FieldAttempt, Op: OpEq, Value: &[]Value{IntValue(1)}[0]}
		},
		"bool eq": func(t *testing.T, r *Rules) {
			mustRule(t, r, "R3.1").When = Predicate{Field: FieldLocalOnly, Op: OpEq, Value: &[]Value{BoolValue(false)}[0]}
		},
		"inline domains": func(t *testing.T, r *Rules) {
			mustRule(t, r, "R4a").When.All[2].Any[0] = Predicate{Field: FieldRiskDomains, Op: OpIntersects, Value: &[]Value{StringsValue("billing")}[0]}
		},
		"escaped braces": func(_ *testing.T, r *Rules) { r.Escalation.OverrideNote = "{{literal}} {profile}" },
		"no pricing":     func(_ *testing.T, r *Rules) { r.Pricing = Pricing{} },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			r := loadFixture(t)
			mutate(t, r)
			if err := r.Validate(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestFormatNote(t *testing.T) {
	tests := []struct{ tmpl, want string }{
		{"user override set profile {profile}", "user override set profile P4"},
		{"{{profile}} is {profile}", "{profile} is P4"},
		{"no placeholder", "no placeholder"},
		{"{{{profile}}}", "{P4}"},
		{"{{{{profile}}}}", "{{profile}}"},
		{"}}{{", "}{"},
		{"{profile}{profile}", "P4P4"},
		{"{other} {profile", "{other} {profile"},
	}
	for _, tt := range tests {
		if got := FormatNote(tt.tmpl, placeholderProfile, "P4"); got != tt.want {
			t.Errorf("FormatNote(%q) = %q, want %q", tt.tmpl, got, tt.want)
		}
	}
}
