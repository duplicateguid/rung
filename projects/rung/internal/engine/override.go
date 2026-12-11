package engine

import (
	"slices"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

// applyOverride is U0: it applies user_override to the attempt-0 result and returns the effort override, which
// is empty unless the result names a profile. The rule is wrapped as U0(<rule>) only when U0 changed something.
func applyOverride(base result, d model.Descriptor, r *rules.Rules) (result, model.Effort, error) {
	ov := d.Override()
	if ov.IsZero() || base.pattern == model.PatternHuman {
		return base, "", nil
	}
	res, err := patternOverride(base, ov, d, r)
	if err != nil {
		return result{}, "", err
	}
	if ov.Profile != "" {
		if res, err = profileOverride(res, ov, d, r); err != nil {
			return result{}, "", err
		}
	}
	var effort model.Effort
	if res.pattern.HasProfile() {
		effort = ov.Effort
	}
	changed := res.pattern != base.pattern || res.profile != base.profile || res.rule != base.rule
	if changed || effortChanged(res, effort, r) {
		res.rule = wrapRule(r.Override.Rule, res.rule)
	}
	return res, effort, nil
}

// wrapRule is "<outer>(<inner>)", the label of a result another rule adjusted.
func wrapRule(outer, inner string) string { return outer + "(" + inner + ")" }

// patternOverride lifts an R2/R2b result for pattern=single (re-evaluating without them) and forces decompose at
// depth 0 for pattern=decompose.
func patternOverride(res result, ov model.UserOverride, d model.Descriptor, r *rules.Rules) (result, error) {
	skips := r.Override.SingleSkips
	switch {
	case ov.Pattern == model.PatternSingle && slices.Contains(skips, res.rule):
		return firstMatch(d, r, skips)
	case ov.Pattern == model.PatternDecompose && d.Depth == 0 && res.pattern != model.PatternDecompose:
		return forcedDecompose(res, r)
	}
	return res, nil
}

// forcedDecompose replaces the result with the decompose rule's pattern and the override's own rationale.
func forcedDecompose(res result, r *rules.Rules) (result, error) {
	forced, ok := r.RuleByID(r.Override.DecomposeRule)
	if !ok {
		return result{}, ErrNoRuleMatched
	}
	res.pattern = forced.Then.Pattern
	res.profile = r.Patterns.Decompose.CoordinatorProfile
	res.review = forced.Then.Review
	res.rule = forced.ID
	res.why = r.Override.DecomposeWhy
	res.flagContextOver = 0
	res.reviewPolicy = nil
	return res, nil
}

// profileOverride re-evaluates a skipped R2/R2b result first, so no review or risk rule is lost, then yields a
// single block on the requested profile. Review is kept when the result asked for it or was a review loop.
func profileOverride(res result, ov model.UserOverride, d model.Descriptor, r *rules.Rules) (result, error) {
	skips := r.Override.SingleSkips
	if slices.Contains(skips, res.rule) {
		var err error
		if res, err = firstMatch(d, r, skips); err != nil {
			return result{}, err
		}
		res.why += "; " + rules.FormatNote(r.Override.ProfileNote, "profile", string(ov.Profile))
		res.noted = true
	}
	res.review = res.review || res.pattern == model.PatternReviewLoop
	res.pattern, res.profile = model.PatternSingle, ov.Profile
	return res, nil
}

// effortChanged reports whether the effort override changes the clamped effort of the result's profile.
func effortChanged(res result, effort model.Effort, r *rules.Rules) bool {
	if effort == "" || res.profile == "" {
		return false
	}
	rung := r.Ladder[res.profile]
	return clampEffort(effort, rung.ModelFamily, r) != clampEffort(rung.Effort, rung.ModelFamily, r)
}
