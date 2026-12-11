// Package engine selects the pattern, profile, model family and effort for a descriptor by interpreting the rules
// config. It is a port of the Python selector; outputs, rationale strings included, match it exactly.
//
// Selection runs in three stages. The first matching rule gives the attempt-0 result, the user override (U0)
// adjusts it, and on a retry (attempt >= 1) escalation (R0) steps up from that adjusted result. The response is
// then built from the final result.
package engine

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

// ErrNoRuleMatched is returned when no rule matches a descriptor: the rules need a catch-all rule.
var ErrNoRuleMatched = errors.New("no rule matched; the rules need a catch-all rule")

// errNilRules is returned when Select is called without rules.
var errNilRules = errors.New("engine: no rules")

// result is the selection before the response is built: the Python selector's "core" dictionary.
type result struct {
	pattern model.Pattern
	// profile is empty when the pattern has none (review_loop, refine_spec, human).
	profile model.Profile
	review  bool
	rule    string
	why     string
	// flagContextOver is 0 when the rule does not flag large contexts.
	flagContextOver int
	reviewPolicy    *rules.ReviewPolicyTemplate
	// noted is set once a profile override has added its note to why.
	noted bool
}

// Select returns the selection for one descriptor under r. The descriptor must already be decoded and validated
// (model.DecodeDescriptors) and r validated (rules.Rules.Validate); defaults are applied here. Select neither
// changes nor keeps r.
func Select(d model.Descriptor, r *rules.Rules) (model.Response, error) {
	if r == nil {
		return model.Response{}, errNilRules
	}
	desc := d.WithDefaults(r.Defaults)
	if err := checkOverrideProfile(desc, r); err != nil {
		return model.Response{}, err
	}
	res, effort, err := selectAtFirstAttempt(desc, r)
	if err != nil {
		return model.Response{}, err
	}
	if desc.Attempt >= 1 {
		res, effort = escalate(res, effort, desc, r)
	}
	return buildResponse(desc, res, effort, r), nil
}

// overrideProfilePath is where an off-ladder user_override.profile is reported.
var overrideProfilePath = model.FieldPath(model.FieldPath(model.RootPath, "user_override"), "profile")

// checkOverrideProfile rejects a user_override.profile, given or from defaults.user_override, that the ladder
// does not define: it would select a profile with no model family or effort.
func checkOverrideProfile(d model.Descriptor, r *rules.Rules) error {
	profile := d.Override().Profile
	if profile == "" {
		return nil
	}
	if _, ok := r.Ladder[profile]; ok {
		return nil
	}
	return model.Invalid(overrideProfilePath, "profile %q is not on the ladder; allowed: %s", profile,
		strings.Join(model.EnumStrings(r.LadderOrder), ", "))
}

// selectAtFirstAttempt is the attempt-0 result with the user override applied, and the override's effort.
func selectAtFirstAttempt(d model.Descriptor, r *rules.Rules) (result, model.Effort, error) {
	d.Attempt = 0
	base, err := firstMatch(d, r, nil)
	if err != nil {
		return result{}, "", err
	}
	return applyOverride(base, d, r)
}

// firstMatch returns the result of the first rule, outside skip, whose predicate holds.
func firstMatch(d model.Descriptor, r *rules.Rules, skip []string) (result, error) {
	for _, rule := range r.Rules {
		if slices.Contains(skip, rule.ID) || !evaluate(rule.When, d, r) {
			continue
		}
		return resultFromRule(rule, d, r), nil
	}
	return result{}, ErrNoRuleMatched
}

func resultFromRule(rule rules.Rule, d model.Descriptor, r *rules.Rules) result {
	then := rule.Then
	res := result{
		pattern:         then.Pattern,
		profile:         then.Profile,
		review:          then.Review,
		rule:            rule.ID,
		why:             rule.Why,
		flagContextOver: rule.FlagContextOver,
		reviewPolicy:    then.ReviewPolicy,
	}
	if then.Pattern == model.PatternDecompose {
		res.profile = r.Patterns.Decompose.CoordinatorProfile
	}
	if then.CodePattern != "" && d.WritesCode {
		res.pattern, res.profile = then.CodePattern, ""
	}
	if rule.EchoInputs {
		res.why += fmt.Sprintf(" (novelty=%s, spec_precision=%s, verifier=%s)", d.Novelty, d.SpecPrecision, d.Verifier)
	}
	return res
}

// terminal is a result without a model: refine_spec or human.
func terminal(pattern model.Pattern, rule, why string) result {
	return result{pattern: pattern, rule: rule, why: why}
}

// clampEffort limits effort to the family's range in rules.effort_order. Validated rules name every effort and
// family; an effort outside effort_order, or a family without limits, leaves the effort unchanged.
func clampEffort(effort model.Effort, family model.Family, r *rules.Rules) model.Effort {
	order := r.EffortOrder
	at := slices.Index(order, effort)
	if at < 0 {
		return effort
	}
	limits := r.Families[family]
	idx := min(max(at, slices.Index(order, limits.MinEffort)), slices.Index(order, limits.MaxEffort))
	if idx < 0 {
		return effort
	}
	return order[idx]
}
