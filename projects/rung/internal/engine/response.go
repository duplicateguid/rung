package engine

import (
	"fmt"
	"slices"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

// buildResponse turns the final result into the response. effort is the user's effort override, if any.
func buildResponse(d model.Descriptor, res result, effort model.Effort, r *rules.Rules) model.Response {
	resp := model.Response{ID: d.ID, Pattern: res.pattern, LoopCap: r.LoopCap, Rule: res.rule}
	resp.Unit, resp.PRTarget = deriveUnit(res.pattern, d, r)
	resp.ExecutionLocation = deriveLocation(res.pattern, res.profile, resp.Unit, d, r)
	if res.pattern == model.PatternReviewLoop {
		return withReviewLoop(resp, d, res, r)
	}
	if res.profile == "" {
		resp.Rationale = fmt.Sprintf("%s via %s: %s.", res.pattern, res.rule, res.why)
		return resp
	}
	rung := r.Ladder[res.profile]
	family := rung.ModelFamily
	chosen := rung.Effort
	if effort != "" {
		chosen = effort
	}
	clamped := clampEffort(chosen, family, r)
	resp.Profile, resp.ModelFamily, resp.Effort = model.Ptr(res.profile), model.Ptr(family), model.Ptr(clamped)
	resp.RequiresIndependentReview = needsReview(res, d, r)
	resp.NextOnFailure = model.Ptr(nextOnFailure(rung, effort, res, d, r))
	resp.Rationale = rationale(res, family, clamped, d)
	if res.reviewPolicy != nil {
		resp.ReviewPolicy = model.Ptr(buildReviewPolicy(*res.reviewPolicy, r))
	}
	return resp
}

// rationale explains a single or decompose result, flagging a context above the rule's limit.
func rationale(res result, family model.Family, effort model.Effort, d model.Descriptor) string {
	text := fmt.Sprintf("%s-%s (%s) via %s: %s.", family, effort, res.profile, res.rule, res.why)
	if limit := res.flagContextOver; limit != 0 && d.EstContextTokens > limit {
		text += fmt.Sprintf(" Context %d exceeds %d tokens (higher price tier).", d.EstContextTokens, limit)
	}
	return text
}

// needsReview is true when the rule asked for review or a code-writing block runs on a review profile.
func needsReview(res result, d model.Descriptor, r *rules.Rules) bool {
	return res.review || (d.WritesCode && slices.Contains(r.ReviewWhenCodeProfiles, res.profile))
}

// nextOnFailure is what a retry gets: human once the attempts are spent or the effort is off-ladder, the code
// loop when a code-writing single block would escalate onto the code-loop profile, else the next rung.
func nextOnFailure(rung rules.Rung, effort model.Effort, res result, d model.Descriptor, r *rules.Rules) model.Next {
	esc := r.Escalation
	if d.Attempt+1 >= esc.MaxAttempt || offLadder(effort, rung.ModelFamily, r) {
		return model.NextHuman
	}
	if res.pattern == model.PatternSingle && d.WritesCode && rung.EscalatesTo == model.NextProfile(esc.CodeLoopProfile) {
		return model.Next(esc.CodeLoopPattern)
	}
	return rung.EscalatesTo
}

// isTerminal reports whether a pattern spawns nothing: refine_spec and human.
func isTerminal(p model.Pattern) bool {
	return p == model.PatternRefineSpec || p == model.PatternHuman
}

// deriveUnit returns the execution unit and PR target. Repository writes are child sessions that open a PR to
// the integration branch (or the placeholder); other child-session blocks have no PR target.
func deriveUnit(p model.Pattern, d model.Descriptor, r *rules.Rules) (*model.Unit, *string) {
	if isTerminal(p) {
		return nil, nil
	}
	ur := r.UnitRules
	childPattern := slices.Contains(ur.ChildSessionPatterns, p)
	if !d.WritesCode && !childPattern && !slices.Contains(ur.ChildSessionWorkKinds, d.WorkKind) {
		return model.Ptr(model.UnitTaskAgent), nil
	}
	unit := model.Ptr(model.UnitChildSession)
	if !d.WritesCode && !childPattern {
		return unit, nil
	}
	if d.IntegrationBranch != "" {
		return unit, model.Ptr(d.IntegrationBranch)
	}
	return unit, model.Ptr(ur.PRTargetPlaceholder)
}

// deriveLocation is cloud only for eligible child-session blocks that opted out of local_only; local otherwise.
func deriveLocation(p model.Pattern, profile model.Profile, unit *model.Unit, d model.Descriptor,
	r *rules.Rules) *model.Location {
	if isTerminal(p) {
		return nil
	}
	ex := r.Execution
	cloud := ex.CloudEnabled && !d.IsLocalOnly() && unit != nil && *unit == model.UnitChildSession &&
		slices.Contains(ex.CloudPatterns, p) && slices.Contains(ex.CloudProfiles, profile) &&
		!slices.Contains(ex.CloudExcludedWorkKinds, d.WorkKind)
	if cloud {
		return model.Ptr(model.LocationCloud)
	}
	return model.Ptr(model.LocationLocal)
}

// withReviewLoop fills the review-loop fields, which always end in human on failure.
func withReviewLoop(resp model.Response, d model.Descriptor, res result, r *rules.Rules) model.Response {
	tpl := r.Patterns.ReviewLoop
	coord := role(tpl.CoordinatorProfile, r)
	resp.Coordinator = &model.Coordinator{
		Profile: coord.Profile, ModelFamily: coord.ModelFamily, Effort: coord.Effort, Persona: tpl.Persona,
	}
	review := loopStep(model.StepReview, tpl.Review.Profile, tpl.Review.Unit, r)
	review.Agent, review.FreshContext = tpl.Review.Agent, model.Ptr(tpl.Review.FreshContext)
	resp.Steps = []model.Step{
		loopStep(model.StepImplement, tpl.Implement.ByNovelty[d.Novelty], tpl.Implement.Unit, r),
		review,
		loopStep(model.StepFix, tpl.Fix.Profile, tpl.Fix.Unit, r),
	}
	resp.MaxCycles = model.Ptr(tpl.MaxCycles)
	resp.ClosingReview = model.Ptr(tpl.ClosingReview)
	resp.OnExhausted = model.Ptr(tpl.OnExhausted)
	resp.RequiresIndependentReview = true
	resp.NextOnFailure = model.Ptr(model.NextHuman)
	resp.Rationale = fmt.Sprintf("%s (%s %s-%s) via %s: %s; %s.", model.PatternReviewLoop, tpl.Persona,
		coord.ModelFamily, coord.Effort, res.rule, res.why, tpl.Why)
	return resp
}

// role is a profile with its ladder family and clamped ladder effort.
func role(profile model.Profile, r *rules.Rules) model.Role {
	rung := r.Ladder[profile]
	return model.Role{Profile: profile, ModelFamily: rung.ModelFamily, Effort: clampEffort(rung.Effort, rung.ModelFamily, r)}
}

func loopStep(kind model.StepKind, profile model.Profile, unit model.Unit, r *rules.Rules) model.Step {
	ro := role(profile, r)
	return model.Step{Step: kind, Profile: ro.Profile, ModelFamily: ro.ModelFamily, Effort: ro.Effort, Unit: unit}
}

// buildReviewPolicy resolves a rule's review policy; the reviewer is the review loop's review agent.
func buildReviewPolicy(tpl rules.ReviewPolicyTemplate, r *rules.Rules) model.ReviewPolicy {
	reviewer := role(tpl.ReviewerProfile, r)
	reviewer.Agent = r.Patterns.ReviewLoop.Review.Agent
	return model.ReviewPolicy{
		Reviewer:     reviewer,
		Fix:          role(tpl.FixProfile, r),
		MaxFixRounds: tpl.MaxFixRounds,
		OnUnresolved: tpl.OnUnresolved,
	}
}
