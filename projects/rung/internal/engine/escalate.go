package engine

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

// escalate is R0: it steps up from the attempt-0 result, which already includes U0. An escalated result uses the
// stepped profile's ladder effort, so the effort override is dropped.
func escalate(res result, effort model.Effort, d model.Descriptor, r *rules.Rules) (result, model.Effort) {
	esc := r.Escalation
	switch {
	case d.Failure() == esc.AmbiguityFailure:
		return terminal(model.PatternRefineSpec, esc.Rule, esc.AmbiguityWhy), ""
	case res.pattern == model.PatternReviewLoop:
		return terminal(model.PatternHuman, esc.Rule, esc.LoopExhaustedWhy), ""
	case !res.pattern.HasProfile():
		return res, effort
	}
	return escalateProfile(res, effort, d, r), ""
}

// escalateProfile steps a single or decompose result up the ladder by the attempt count. A code-writing single
// block that reaches the code-loop profile becomes a review loop instead.
func escalateProfile(res result, effort model.Effort, d model.Descriptor, r *rules.Rules) result {
	esc := r.Escalation
	family := r.Ladder[res.profile].ModelFamily
	if d.Attempt >= esc.MaxAttempt {
		return terminal(model.PatternHuman, esc.Rule, esc.ExhaustedWhy)
	}
	if offLadder(effort, family, r) {
		return terminal(model.PatternHuman, esc.Rule, esc.OffLadderWhy)
	}
	profile, ok := stepUp(res.profile, d.Attempt, r)
	if !ok {
		return terminal(model.PatternHuman, esc.Rule, esc.ExhaustedWhy)
	}
	why := res.why
	if strings.HasPrefix(res.rule, r.Override.Rule) && !res.noted {
		why += "; " + rules.FormatNote(esc.OverrideNote, "profile", string(res.profile))
	}
	out := res
	out.rule = esc.Rule
	if res.pattern == model.PatternSingle && d.WritesCode && profile == esc.CodeLoopProfile {
		out.why = why + "; " + rules.FormatNote(esc.LoopEscalationNote, "attempt", strconv.Itoa(d.Attempt))
		out.pattern, out.profile, out.review, out.reviewPolicy = esc.CodeLoopPattern, "", true, nil
		return out
	}
	out.why = why + fmt.Sprintf("; escalated %d step(s) after failure", d.Attempt)
	out.profile = profile
	return out
}

// stepUp follows escalates_to attempts times; ok is false once the ladder reaches human.
func stepUp(profile model.Profile, attempts int, r *rules.Rules) (model.Profile, bool) {
	for range attempts {
		next, ok := r.Ladder[profile].EscalatesTo.Profile()
		if !ok {
			return "", false
		}
		profile = next
	}
	return profile, true
}

// offLadder reports whether an effort override, clamped to the family, is one the ladder never uses.
func offLadder(effort model.Effort, family model.Family, r *rules.Rules) bool {
	return effort != "" && slices.Contains(r.Escalation.OffLadderEfforts, clampEffort(effort, family, r))
}
