package engine

import (
	"fmt"
	"slices"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

// targetPath is where an unknown target name is reported.
const targetPath = "target"

// ApplyTarget maps a selection onto the agent tool called name: every model family in resp (the block's own, a
// review loop's coordinator and steps, a review policy's roles) becomes the family the target maps it to, with its
// effort clamped to the mapped family's range. It runs after Select, so the rules, the user override, escalation
// and next_on_failure (profile ids) are the same for every target.
//
// An empty name is no target: resp is returned unchanged, without the target fields. Otherwise resp.Target is
// name, and when the block's own family changes, resp.SelectedFamily holds the family the rules chose and the
// rationale says what the target runs instead. A name the rules do not define is invalid input.
func ApplyTarget(resp model.Response, name string, r *rules.Rules) (model.Response, error) {
	if name == "" {
		return resp, nil
	}
	t, ok := r.Target(name)
	if !ok {
		return model.Response{}, r.UnknownTarget(targetPath, name)
	}
	m := mapper{target: t, rules: r}
	resp.Target = model.Ptr(name)
	m.mapBlock(&resp, name)
	if c := resp.Coordinator; c != nil {
		mapped := *c
		mapped.ModelFamily, mapped.Effort = m.pair(c.ModelFamily, c.Effort)
		resp.Coordinator = &mapped
	}
	resp.Steps = slices.Clone(resp.Steps)
	for i := range resp.Steps {
		step := &resp.Steps[i]
		step.ModelFamily, step.Effort = m.pair(step.ModelFamily, step.Effort)
	}
	if p := resp.ReviewPolicy; p != nil {
		mapped := *p
		mapped.Reviewer = m.role(p.Reviewer)
		mapped.Fix = m.role(p.Fix)
		resp.ReviewPolicy = &mapped
	}
	return resp, nil
}

// mapper maps (family, effort) pairs under one target.
type mapper struct {
	target rules.Target
	rules  *rules.Rules
}

func (m mapper) pair(family model.Family, effort model.Effort) (model.Family, model.Effort) {
	return TargetPair(m.target, family, effort, m.rules)
}

// TargetPair is the family t maps family to, and effort clamped to that family's range. A family t does not map
// keeps its effort.
func TargetPair(t rules.Target, family model.Family, effort model.Effort, r *rules.Rules) (model.Family, model.Effort) {
	mapped := t.Family(family)
	if mapped == family {
		return family, effort
	}
	return mapped, ClampEffort(effort, mapped, r)
}

func (m mapper) role(ro model.Role) model.Role {
	ro.ModelFamily, ro.Effort = m.pair(ro.ModelFamily, ro.Effort)
	return ro
}

// mapBlock maps the block's own family and effort, noting the change in selected_family and the rationale.
func (m mapper) mapBlock(resp *model.Response, name string) {
	if resp.ModelFamily == nil || resp.Effort == nil {
		return
	}
	family, effort := *resp.ModelFamily, *resp.Effort
	mapped, clamped := m.pair(family, effort)
	if mapped == family {
		return
	}
	resp.SelectedFamily = model.Ptr(family)
	resp.ModelFamily, resp.Effort = model.Ptr(mapped), model.Ptr(clamped)
	resp.Rationale += fmt.Sprintf(" Target %s runs %s-%s as %s-%s.", name, family, effort, mapped, clamped)
}
