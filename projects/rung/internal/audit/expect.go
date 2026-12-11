package audit

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/duplicateguid/rung/projects/rung/internal/engine"
	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

// Roles that justify an expected pair, besides the review-loop step kinds.
const (
	roleBlock          = "block"
	roleSubCoordinator = "sub-coordinator"
	roleReview         = "review"
	roleFix            = "fix"
)

// ExpectedPair is a (family, effort) pair the selector allows for a block, and the role that justifies it.
type ExpectedPair struct {
	Pair
	Role string `json:"role"`
}

// expectation is what the selector chose for one block.
type expectation struct {
	id      string
	title   string
	pattern model.Pattern
	rule    string
	unit    string
	// pairs maps every allowed pair to the first role that justifies it.
	pairs map[Pair]string
	// hasOverride is set when the descriptor carries a user override (U0).
	hasOverride bool
}

// sourceTarget is the target whose family mapping applies to a source's spawns: the target named after the source
// (claude, copilot), or none when the rules define no such target.
func sourceTarget(s Source, r *rules.Rules) string {
	if _, ok := r.Target(string(s)); ok {
		return string(s)
	}
	return ""
}

// selectFor runs the selector on d and maps the selection onto target ("" for none), as `rung select` does
// inside that agent tool.
func selectFor(d model.Descriptor, r *rules.Rules, target string) (model.Response, error) {
	resp, err := engine.Select(d, r)
	if err != nil {
		return model.Response{}, err
	}
	return engine.ApplyTarget(resp, target, r)
}

// expect runs the selector on one block, mapped onto target. A selection error (no rule matched, an override
// profile off the ladder) is invalid input, reported at the block's path.
func expect(d model.Descriptor, r *rules.Rules, target, path string) (expectation, error) {
	resp, err := selectFor(d, r, target)
	if err != nil {
		return expectation{}, model.Invalid(path, "%v", err)
	}
	withDefaults := d.WithDefaults(r.Defaults)
	pairs, err := expectedPairs(resp, withDefaults, r, target)
	if err != nil {
		return expectation{}, model.Invalid(path, "%v", err)
	}
	exp := expectation{
		id: d.ID, title: d.Title, pattern: resp.Pattern, rule: resp.Rule, pairs: pairs,
		hasOverride: !withDefaults.Override().IsZero(),
	}
	if resp.Unit != nil {
		exp.unit = string(*resp.Unit)
	}
	return exp, nil
}

// list is the expected pairs sorted by family then effort.
func (e expectation) list() []ExpectedPair {
	out := make([]ExpectedPair, 0, len(e.pairs))
	for pair, role := range e.pairs {
		out = append(out, ExpectedPair{Pair: pair, Role: role})
	}
	slices.SortFunc(out, func(a, b ExpectedPair) int { return comparePairs(a.Pair, b.Pair) })
	return out
}

// allowed is the expected pairs without their roles.
func (e expectation) allowed() []Pair {
	out := make([]Pair, 0, len(e.pairs))
	for _, p := range e.list() {
		out = append(out, p.Pair)
	}
	return out
}

func newPair(family model.Family, effort model.Effort) Pair {
	return Pair{Family: string(family), Effort: string(effort)}
}

// setDefault records role for pair unless the pair already has one.
func setDefault(pairs map[Pair]string, pair Pair, role string) {
	if _, ok := pairs[pair]; !ok {
		pairs[pair] = role
	}
}

// expectedPairs lists every pair the selector allows for the block: a review loop's coordinator and steps; else the
// block's own pair plus its review policy's reviewer and fixer, or the independent reviewer the rules would pick.
// A pattern without a model (refine_spec, human) expects no spawn at all.
func expectedPairs(resp model.Response, d model.Descriptor, r *rules.Rules, target string) (map[Pair]string, error) {
	pairs := map[Pair]string{}
	if resp.Pattern == model.PatternReviewLoop {
		if c := resp.Coordinator; c != nil {
			pairs[newPair(c.ModelFamily, c.Effort)] = roleSubCoordinator
		}
		for _, step := range resp.Steps {
			setDefault(pairs, newPair(step.ModelFamily, step.Effort), string(step.Step))
		}
		return pairs, nil
	}
	if resp.ModelFamily == nil || resp.Effort == nil {
		return pairs, nil
	}
	pairs[newPair(*resp.ModelFamily, *resp.Effort)] = roleBlock
	if policy := resp.ReviewPolicy; policy != nil {
		setDefault(pairs, newPair(policy.Reviewer.ModelFamily, policy.Reviewer.Effort), roleReview)
		setDefault(pairs, newPair(policy.Fix.ModelFamily, policy.Fix.Effort), roleFix)
		return pairs, nil
	}
	if resp.RequiresIndependentReview {
		review, err := reviewPair(d, r, target)
		if err != nil {
			return nil, err
		}
		setDefault(pairs, review, roleReview)
	}
	return pairs, nil
}

// reviewSuffix names the synthetic review block of a block that requires an independent review.
const reviewSuffix = "-review"

// reviewPair is the pair the selector picks, mapped onto target, for an independent read-only review of the block:
// same risk domains and depth, a clear spec, an adapted pattern, verified by a human read.
func reviewPair(d model.Descriptor, r *rules.Rules, target string) (Pair, error) {
	risks := d.RiskDomains
	if risks == nil {
		risks = []model.RiskDomain{}
	}
	// A map of strings, numbers and string slices always marshals.
	data, _ := json.Marshal(map[string]any{
		"id": d.ID + reviewSuffix, "work_kind": model.WorkReview, "writes_code": false,
		"verifier": model.VerifierHumanRead, "spec_precision": model.SpecClear, "novelty": model.NoveltyAdaptPattern,
		"risk_domains": risks, "independent_seams": 1, "est_context_tokens": 0, "depth": d.Depth, "attempt": 0,
	})
	review, err := model.DecodeDescriptor(data, model.RootPath)
	if err != nil {
		return Pair{}, fmt.Errorf("review descriptor: %w", err)
	}
	resp, err := selectFor(review, r, target)
	if err != nil {
		return Pair{}, fmt.Errorf("review selection: %w", err)
	}
	if resp.ModelFamily == nil || resp.Effort == nil {
		return Pair{}, fmt.Errorf("review selection: rule %s picks no model", resp.Rule)
	}
	return newPair(*resp.ModelFamily, *resp.Effort), nil
}
