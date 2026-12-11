package rules

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

// RootPath prefixes every rules validation path, e.g. "rules.ladder.P0.escalates_to".
const RootPath = "rules"

// Template placeholders.
const (
	placeholderProfile = "profile"
	placeholderAttempt = "attempt"
)

// Path segments used by more than one check.
const (
	segProfile            = "profile"
	segUnit               = "unit"
	segCoordinatorProfile = "coordinator_profile"
	segRule               = "rule"
	segPersona            = "persona"
	segWhy                = "why"
	segFamilies           = "families"
)

const (
	msgEmpty        = "must not be empty"
	msgNotLadderKey = "%q is not a ladder key; ladder keys: %s"
	msgNegative     = "%d must not be negative"
	msgListedTwice  = "%q is listed twice"
)

// Validate checks the whole config: enum values, orders that must list every effort and verifier once, ladder
// references, family effort bounds, pattern templates, escalation and override settings, every rule's predicate and
// action, note templates, the targets' names and family mappings, and the price table. Errors are
// *model.ValidationError under RootPath.
func (r *Rules) Validate() error {
	checks := []func() error{
		r.checkTexts, r.checkLoopCap, r.checkOrders, r.checkFamilies, r.checkLadder, r.checkDefaults, r.checkProfileLists,
		r.checkUnitRules, r.checkExecution, r.checkDecompose, r.checkLoop, r.checkEscalation, r.checkRuleList,
		r.checkOverride, r.checkTargets, r.checkPricing,
	}
	return firstFailure(checks)
}

// rulesPath joins RootPath and segments with dots.
func rulesPath(segments ...string) string {
	return strings.Join(append([]string{RootPath}, segments...), ".")
}

// enumValue is the constraint shared by the model and rules enums.
type enumValue interface {
	~string
	model.Enum
	Valid() bool
}

func checkEnumList[T enumValue](path string, values []T) error {
	for i, v := range values {
		if err := model.CheckEnum(model.IndexPath(path, i), v); err != nil {
			return err
		}
	}
	return nil
}

// checkPermutation requires order to list every value of T exactly once.
func checkPermutation[T enumValue](path string, order []T) error {
	if err := checkEnumList(path, order); err != nil {
		return err
	}
	var zero T
	all := zero.EnumValues()
	for i, v := range order {
		if slices.Index(order, v) != i {
			return model.Invalid(model.IndexPath(path, i), msgListedTwice, string(v))
		}
	}
	if len(order) != len(all) {
		return model.Invalid(path, "must list each of %s exactly once", strings.Join(all, ", "))
	}
	return nil
}

func checkText(path, s string) error {
	if strings.TrimSpace(s) == "" {
		return model.Invalid(path, msgEmpty)
	}
	return nil
}

func checkNonNegative(path string, n int) error {
	if n < 0 {
		return model.Invalid(path, msgNegative, n)
	}
	return nil
}

func (r *Rules) ladderKeys() []string {
	return model.EnumStrings(slices.Sorted(maps.Keys(r.Ladder)))
}

func (r *Rules) checkProfile(path string, p model.Profile) error {
	if _, ok := r.Ladder[p]; ok {
		return nil
	}
	return model.Invalid(path, msgNotLadderKey, string(p), strings.Join(r.ladderKeys(), ", "))
}

func (r *Rules) checkProfileList(path string, ps []model.Profile) error {
	for i, p := range ps {
		if err := r.checkProfile(model.IndexPath(path, i), p); err != nil {
			return err
		}
	}
	return nil
}

// checkTexts rejects empty required text, which an omitted key would otherwise leave as "".
func (r *Rules) checkTexts() error {
	loop, esc := r.Patterns.ReviewLoop, r.Escalation
	texts := []struct{ path, value string }{
		{rulesPath("version"), r.Version},
		{rulesPath("patterns", string(model.PatternDecompose), segPersona), r.Patterns.Decompose.Persona},
		{rulesPath("patterns", string(model.PatternDecompose), segWhy), r.Patterns.Decompose.Why},
		{rulesPath("patterns", string(model.PatternReviewLoop), segPersona), loop.Persona},
		{rulesPath("patterns", string(model.PatternReviewLoop), segWhy), loop.Why},
		{rulesPath("patterns", string(model.PatternReviewLoop), "review", "agent"), loop.Review.Agent},
		{rulesPath("escalation", "ambiguity_why"), esc.AmbiguityWhy},
		{rulesPath("escalation", "exhausted_why"), esc.ExhaustedWhy},
		{rulesPath("escalation", "loop_exhausted_why"), esc.LoopExhaustedWhy},
		{rulesPath("escalation", "off_ladder_why"), esc.OffLadderWhy},
		{rulesPath("override", "decompose_why"), r.Override.DecomposeWhy},
	}
	for _, text := range texts {
		if err := checkText(text.path, text.value); err != nil {
			return err
		}
	}
	return nil
}

func (r *Rules) checkLoopCap() error { return checkNonNegative(rulesPath("loop_cap"), r.LoopCap) }

func (r *Rules) checkOrders() error {
	if err := checkPermutation(rulesPath("effort_order"), r.EffortOrder); err != nil {
		return err
	}
	return checkPermutation(rulesPath("verifier_order"), r.VerifierOrder)
}

func (r *Rules) checkFamilies() error {
	if len(r.Families) == 0 {
		return model.Invalid(rulesPath(segFamilies), msgEmpty)
	}
	for _, f := range slices.Sorted(maps.Keys(r.Families)) {
		if err := r.checkFamily(f, r.Families[f]); err != nil {
			return err
		}
	}
	return nil
}

func (r *Rules) checkFamily(f model.Family, limits FamilyLimits) error {
	path := rulesPath(segFamilies, string(f))
	if err := model.CheckEnum(path, f); err != nil {
		return err
	}
	if err := model.CheckEnum(model.FieldPath(path, "min_effort"), limits.MinEffort); err != nil {
		return err
	}
	if err := model.CheckEnum(model.FieldPath(path, "max_effort"), limits.MaxEffort); err != nil {
		return err
	}
	if slices.Index(r.EffortOrder, limits.MinEffort) > slices.Index(r.EffortOrder, limits.MaxEffort) {
		return model.Invalid(path, "min_effort %q is above max_effort %q", limits.MinEffort, limits.MaxEffort)
	}
	return nil
}

func (r *Rules) checkLadder() error {
	if len(r.Ladder) == 0 {
		return model.Invalid(rulesPath("ladder"), msgEmpty)
	}
	if err := r.checkLadderOrder(); err != nil {
		return err
	}
	for _, p := range slices.Sorted(maps.Keys(r.Ladder)) {
		if err := r.checkRung(p, r.Ladder[p]); err != nil {
			return err
		}
	}
	return nil
}

func (r *Rules) checkLadderOrder() error {
	path := rulesPath("ladder_order")
	if err := r.checkProfileList(path, r.LadderOrder); err != nil {
		return err
	}
	for i, p := range r.LadderOrder {
		if slices.Index(r.LadderOrder, p) != i {
			return model.Invalid(model.IndexPath(path, i), msgListedTwice, string(p))
		}
	}
	return nil
}

func (r *Rules) checkRung(p model.Profile, rung Rung) error {
	path := rulesPath("ladder", string(p))
	if err := model.CheckEnum(path, p); err != nil {
		return err
	}
	if err := checkText(model.FieldPath(path, "name"), rung.Name); err != nil {
		return err
	}
	famPath := model.FieldPath(path, "model_family")
	if _, ok := r.Families[rung.ModelFamily]; !ok {
		return model.Invalid(famPath, msgNotFamilyKey, string(rung.ModelFamily))
	}
	if err := model.CheckEnum(model.FieldPath(path, "effort"), rung.Effort); err != nil {
		return err
	}
	next := model.FieldPath(path, "escalates_to")
	if rung.EscalatesTo == model.NextHuman {
		return nil
	}
	target, ok := rung.EscalatesTo.Profile()
	if !ok {
		return model.Invalid(next, "%q is neither a ladder key nor %q", string(rung.EscalatesTo), model.NextHuman)
	}
	return r.checkProfile(next, target)
}

func (r *Rules) checkDefaults() error {
	path := rulesPath("defaults")
	if err := model.CheckEnum(model.FieldPath(path, "prior_failure"), r.Defaults.PriorFailure); err != nil {
		return err
	}
	return r.Defaults.UserOverride.ValidateAt(model.FieldPath(path, "user_override"))
}

func (r *Rules) checkProfileLists() error {
	if err := r.checkProfileList(rulesPath("review_when_code_profiles"), r.ReviewWhenCodeProfiles); err != nil {
		return err
	}
	return checkEnumList(rulesPath("critical_domains"), r.CriticalDomains)
}

func (r *Rules) checkUnitRules() error {
	u := r.UnitRules
	if err := checkEnumList(rulesPath("unit_rules", "child_session_work_kinds"), u.ChildSessionWorkKinds); err != nil {
		return err
	}
	if err := checkEnumList(rulesPath("unit_rules", "child_session_patterns"), u.ChildSessionPatterns); err != nil {
		return err
	}
	return checkText(rulesPath("unit_rules", "pr_target_placeholder"), u.PRTargetPlaceholder)
}

func (r *Rules) checkExecution() error {
	e := r.Execution
	if err := r.checkProfileList(rulesPath("execution", "cloud_profiles"), e.CloudProfiles); err != nil {
		return err
	}
	if err := checkEnumList(rulesPath("execution", "cloud_patterns"), e.CloudPatterns); err != nil {
		return err
	}
	return checkEnumList(rulesPath("execution", "cloud_excluded_work_kinds"), e.CloudExcludedWorkKinds)
}

func (r *Rules) checkDecompose() error {
	path := rulesPath("patterns", string(model.PatternDecompose), segCoordinatorProfile)
	return r.checkProfile(path, r.Patterns.Decompose.CoordinatorProfile)
}

func (r *Rules) checkLoop() error {
	loop := r.Patterns.ReviewLoop
	base := rulesPath("patterns", string(model.PatternReviewLoop))
	checks := []func() error{
		func() error {
			return r.checkProfile(model.FieldPath(base, segCoordinatorProfile), loop.CoordinatorProfile)
		},
		func() error { return r.checkImplement(model.FieldPath(base, "implement"), loop.Implement) },
		func() error { return r.checkProfile(rulesPathOf(base, "review", segProfile), loop.Review.Profile) },
		func() error { return model.CheckEnum(rulesPathOf(base, "review", segUnit), loop.Review.Unit) },
		func() error { return r.checkProfile(rulesPathOf(base, "fix", segProfile), loop.Fix.Profile) },
		func() error { return model.CheckEnum(rulesPathOf(base, "fix", segUnit), loop.Fix.Unit) },
		func() error { return checkNonNegative(model.FieldPath(base, "max_cycles"), loop.MaxCycles) },
		func() error { return model.CheckEnum(model.FieldPath(base, "on_exhausted"), loop.OnExhausted) },
	}
	return firstFailure(checks)
}

func rulesPathOf(base string, segments ...string) string {
	return strings.Join(append([]string{base}, segments...), ".")
}

func (r *Rules) checkImplement(path string, impl ImplementStep) error {
	byPath := model.FieldPath(path, "by_novelty")
	for _, n := range model.Novelty("").EnumValues() {
		p, ok := impl.ByNovelty[model.Novelty(n)]
		if !ok {
			return model.Invalid(byPath, "missing novelty %q", n)
		}
		if err := r.checkProfile(model.FieldPath(byPath, n), p); err != nil {
			return err
		}
	}
	return model.CheckEnum(model.FieldPath(path, segUnit), impl.Unit)
}

func (r *Rules) checkEscalation() error {
	e := r.Escalation
	base := rulesPath("escalation")
	checks := []func() error{
		func() error { return checkText(model.FieldPath(base, segRule), e.Rule) },
		func() error {
			if e.MaxAttempt < 1 {
				return model.Invalid(model.FieldPath(base, "max_attempt"), "%d is below minimum 1", e.MaxAttempt)
			}
			return nil
		},
		func() error { return model.CheckEnum(model.FieldPath(base, "ambiguity_failure"), e.AmbiguityFailure) },
		func() error { return r.checkProfile(model.FieldPath(base, "code_loop_profile"), e.CodeLoopProfile) },
		func() error { return model.CheckEnum(model.FieldPath(base, "code_loop_pattern"), e.CodeLoopPattern) },
		func() error { return checkEnumList(model.FieldPath(base, "off_ladder_efforts"), e.OffLadderEfforts) },
		func() error {
			return checkTemplate(model.FieldPath(base, "loop_escalation_note"), e.LoopEscalationNote, placeholderAttempt)
		},
		func() error {
			return checkTemplate(model.FieldPath(base, "override_note"), e.OverrideNote, placeholderProfile)
		},
	}
	return firstFailure(checks)
}

func (r *Rules) checkOverride() error {
	o := r.Override
	base := rulesPath("override")
	if err := checkText(model.FieldPath(base, segRule), o.Rule); err != nil {
		return err
	}
	if err := checkTemplate(model.FieldPath(base, "profile_note"), o.ProfileNote, placeholderProfile); err != nil {
		return err
	}
	skips := model.FieldPath(base, "single_skips")
	for i, id := range o.SingleSkips {
		if _, ok := r.ruleByID(id); !ok {
			return model.Invalid(model.IndexPath(skips, i), "%q is not a rule id", id)
		}
	}
	forced, ok := r.ruleByID(o.DecomposeRule)
	if !ok {
		return model.Invalid(model.FieldPath(base, "decompose_rule"), "%q is not a rule id", o.DecomposeRule)
	}
	if forced.Then.Pattern != model.PatternDecompose {
		return model.Invalid(model.FieldPath(base, "decompose_rule"), "rule %q does not select pattern %q",
			o.DecomposeRule, model.PatternDecompose)
	}
	return nil
}

// RuleByID returns the rule with the given id.
func (r *Rules) RuleByID(id string) (Rule, bool) { return r.ruleByID(id) }

func (r *Rules) ruleByID(id string) (Rule, bool) {
	i := slices.IndexFunc(r.Rules, func(rule Rule) bool { return rule.ID == id })
	if i < 0 {
		return Rule{}, false
	}
	return r.Rules[i], true
}

func (r *Rules) checkPricing() error {
	base := rulesPath("pricing")
	for _, key := range r.Pricing.RateKeys() {
		if err := checkRate(rulesPathOf(base, "rates", key), r.Pricing.Rates[key]); err != nil {
			return err
		}
	}
	models := model.FieldPath(base, "models")
	for i, m := range r.Pricing.Models {
		path := model.IndexPath(models, i)
		if _, err := regexp.Compile(m.Match); err != nil {
			return model.Invalid(model.FieldPath(path, "match"), "invalid regular expression: %v", err)
		}
		if _, ok := r.Pricing.Rates[m.Rate]; !ok {
			return model.Invalid(model.FieldPath(path, "rate"), msgNotRateKey, m.Rate)
		}
	}
	return r.Pricing.checkModifiers(model.FieldPath(base, "modifiers"))
}

const msgNotRateKey = "%q is not a key of rules.pricing.rates"

// checkModifiers requires every speed and geography value to be non-empty and listed once across its lists, every
// multiplier to be positive and every geography's rates to be distinct rate keys.
func (p Pricing) checkModifiers(path string) error {
	m := p.Modifiers
	speeds := append(listValues(model.FieldPath(path, "standard_speeds"), m.StandardSpeeds),
		listValues(model.FieldPath(path, "fast_speeds"), m.FastSpeeds)...)
	if err := checkDistinctValues(speeds); err != nil {
		return err
	}
	geosPath := model.FieldPath(path, "geos")
	geos := listValues(model.FieldPath(path, "standard_geos"), m.StandardGeos)
	for i, g := range m.Geos {
		geos = append(geos, pathValue{model.FieldPath(model.IndexPath(geosPath, i), "geo"), g.Geo})
	}
	if err := checkDistinctValues(geos); err != nil {
		return err
	}
	for i, g := range m.Geos {
		if err := p.checkGeo(model.IndexPath(geosPath, i), g); err != nil {
			return err
		}
	}
	return nil
}

func (p Pricing) checkGeo(path string, g GeoPrice) error {
	if g.Multiplier <= 0 {
		return model.Invalid(model.FieldPath(path, "multiplier"), "must be greater than 0")
	}
	rates := model.FieldPath(path, "rates")
	for i, key := range g.Rates {
		if _, ok := p.Rates[key]; !ok {
			return model.Invalid(model.IndexPath(rates, i), msgNotRateKey, key)
		}
		if slices.Index(g.Rates, key) != i {
			return model.Invalid(model.IndexPath(rates, i), msgListedTwice, key)
		}
	}
	return nil
}

// pathValue is a modifier value and the path it was read from.
type pathValue struct {
	path  string
	value string
}

func listValues(path string, values []string) []pathValue {
	out := make([]pathValue, 0, len(values))
	for i, v := range values {
		out = append(out, pathValue{model.IndexPath(path, i), v})
	}
	return out
}

// checkDistinctValues requires every value to be non-empty and to appear once.
func checkDistinctValues(values []pathValue) error {
	seen := map[string]bool{}
	for _, v := range values {
		if err := checkText(v.path, v.value); err != nil {
			return err
		}
		if seen[v.value] {
			return model.Invalid(v.path, msgListedTwice, v.value)
		}
		seen[v.value] = true
	}
	return nil
}

func checkRate(path string, rate Rate) error {
	if anyNegative(rate.Input, rate.CachedInput, rate.Output, rate.CacheWrite5m, rate.CacheWrite1h) {
		return model.Invalid(path, msgNegativeRates)
	}
	if err := checkFast(path, rate.Fast); err != nil {
		return err
	}
	tier := rate.LongPrompt
	if tier == nil {
		return nil
	}
	tierPath := model.FieldPath(path, "long_prompt")
	if tier.AboveInputTokens < 1 {
		return model.Invalid(model.FieldPath(tierPath, "above_input_tokens"), "must be at least 1")
	}
	if anyNegative(tier.Input, tier.CachedInput, tier.Output, tier.CacheWrite5m, tier.CacheWrite1h) {
		return model.Invalid(tierPath, msgNegativeRates)
	}
	return nil
}

func checkFast(path string, fast *FastRate) error {
	if fast != nil && anyNegative(fast.Input, fast.CachedInput, fast.Output, fast.CacheWrite5m, fast.CacheWrite1h) {
		return model.Invalid(model.FieldPath(path, "fast"), msgNegativeRates)
	}
	return nil
}

const msgNegativeRates = "rates must not be negative"

func anyNegative(values ...float64) bool {
	return slices.ContainsFunc(values, func(v float64) bool { return v < 0 })
}

// FormatNote fills a note template the way Python's str.format does for one named field, in one left-to-right
// pass: {{ and }} become single braces and {name} becomes value. Any other {field} is kept as written; Validate
// rejects such templates.
func FormatNote(tmpl, name, value string) string {
	var out strings.Builder
	for i := 0; i < len(tmpl); {
		n, text := formatToken(tmpl[i:], name, value)
		out.WriteString(text)
		i += n
	}
	return out.String()
}

// formatToken reads one token at the start of rest: an escaped brace, a {field}, or one plain byte. It returns
// the bytes consumed and the text they render as.
func formatToken(rest, name, value string) (int, string) {
	if strings.HasPrefix(rest, "{{") || strings.HasPrefix(rest, "}}") {
		return 2, rest[:1]
	}
	if rest[0] == '{' {
		if end := strings.IndexByte(rest, '}'); end > 0 && rest[1:end] == name {
			return end + 1, value
		}
	}
	return 1, rest[:1]
}

// placeholderRE finds {name} placeholders once {{ and }} escapes are removed.
var placeholderRE = regexp.MustCompile(`\{([^{}]*)\}`)

// checkTemplate allows only the named {placeholder} in a Python-style format template.
func checkTemplate(path, tmpl, allowed string) error {
	if err := checkText(path, tmpl); err != nil {
		return err
	}
	stripped := strings.NewReplacer("{{", "", "}}", "").Replace(tmpl)
	for _, m := range placeholderRE.FindAllStringSubmatch(stripped, -1) {
		if m[1] != allowed {
			return model.Invalid(path, "unknown placeholder {%s}; allowed: {%s}", m[1], allowed)
		}
	}
	if strings.ContainsAny(placeholderRE.ReplaceAllString(stripped, ""), "{}") {
		return model.Invalid(path, "unbalanced brace in template")
	}
	return nil
}

func firstFailure(checks []func() error) error {
	for _, check := range checks {
		if err := check(); err != nil {
			return err
		}
	}
	return nil
}
