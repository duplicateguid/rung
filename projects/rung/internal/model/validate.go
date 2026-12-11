package model

import "slices"

// Field names used in validation paths.
const (
	fieldWorkKind         = "work_kind"
	fieldWritesCode       = "writes_code"
	fieldVerifier         = "verifier"
	fieldSpecPrecision    = "spec_precision"
	fieldNovelty          = "novelty"
	fieldRiskDomains      = "risk_domains"
	fieldIndependentSeams = "independent_seams"
	fieldEstContext       = "est_context_tokens"
	fieldDepth            = "depth"
	fieldAttempt          = "attempt"
	fieldPriorFailure     = "prior_failure"
	fieldUserOverride     = "user_override"
	fieldPattern          = "pattern"
	fieldProfile          = "profile"
	fieldEffort           = "effort"
)

// Messages for the cross-field rules.
const (
	// MsgPlanWritesCode rejects a plan block that writes code.
	MsgPlanWritesCode = "work_kind=plan cannot write code (the planner is read-only and never opens a PR)"
	// MsgPlanDecompose rejects a plan block with a decompose override.
	MsgPlanDecompose = "work_kind=plan cannot be combined with pattern=decompose (there are no nested planners)"
	// MsgDecomposeCombined rejects a decompose override that also sets a profile or effort.
	MsgDecomposeCombined = "pattern=decompose cannot be combined with profile/effort"
)

// Bounds on the integer fields.
const (
	minIndependentSeams = 1
	maxDepth            = 1
)

// Validate checks d at the root path "$". See ValidateAt.
func (d Descriptor) Validate() error { return d.ValidateAt(RootPath) }

// ValidateAt checks enum values, integer bounds, unique risk domains, the override's allowed patterns and the
// cross-field rules (plan + writes_code, plan + decompose, decompose + profile/effort). Errors are
// *ValidationError located under path, e.g. "$[3].user_override".
func (d Descriptor) ValidateAt(path string) error {
	checks := []func(string) error{d.checkEnums, d.checkRiskDomains, d.checkBounds, d.checkOverride, d.checkPlan}
	for _, check := range checks {
		if err := check(path); err != nil {
			return err
		}
	}
	return nil
}

func (d Descriptor) checkEnums(path string) error {
	errs := []error{
		CheckEnum(FieldPath(path, fieldWorkKind), d.WorkKind),
		CheckEnum(FieldPath(path, fieldVerifier), d.Verifier),
		CheckEnum(FieldPath(path, fieldSpecPrecision), d.SpecPrecision),
		CheckEnum(FieldPath(path, fieldNovelty), d.Novelty),
	}
	if d.PriorFailure != "" {
		errs = append(errs, CheckEnum(FieldPath(path, fieldPriorFailure), d.PriorFailure))
	}
	return firstError(errs)
}

func (d Descriptor) checkRiskDomains(path string) error {
	base := FieldPath(path, fieldRiskDomains)
	for i, r := range d.RiskDomains {
		if err := CheckEnum(IndexPath(base, i), r); err != nil {
			return err
		}
		if slices.Index(d.RiskDomains, r) != i {
			return Invalid(base, "items must be unique (%q repeats)", string(r))
		}
	}
	return nil
}

func (d Descriptor) checkBounds(path string) error {
	return firstError([]error{
		checkMin(FieldPath(path, fieldIndependentSeams), d.IndependentSeams, minIndependentSeams),
		checkMin(FieldPath(path, fieldEstContext), d.EstContextTokens, 0),
		checkMin(FieldPath(path, fieldDepth), d.Depth, 0),
		checkMax(FieldPath(path, fieldDepth), d.Depth, maxDepth),
		checkMin(FieldPath(path, fieldAttempt), d.Attempt, 0),
	})
}

func (d Descriptor) checkOverride(path string) error {
	if d.UserOverride == nil {
		return nil
	}
	return d.UserOverride.ValidateAt(FieldPath(path, fieldUserOverride))
}

func (d Descriptor) checkPlan(path string) error {
	if d.WorkKind != WorkPlan {
		return nil
	}
	if d.WritesCode {
		return Invalid(FieldPath(path, fieldWritesCode), MsgPlanWritesCode)
	}
	if d.Override().Pattern == PatternDecompose {
		return Invalid(FieldPath(path, fieldUserOverride), MsgPlanDecompose)
	}
	return nil
}

// ValidateAt checks that the override names only single/decompose, known profiles and efforts, and that
// decompose is not combined with a profile or effort.
func (o UserOverride) ValidateAt(path string) error {
	if o.Pattern != "" && !slices.Contains(overridePatterns, o.Pattern) {
		return Invalid(FieldPath(path, fieldPattern), "%q is not one of: %s", string(o.Pattern),
			joinValues(EnumStrings(overridePatterns)))
	}
	if o.Profile != "" {
		if err := CheckEnum(FieldPath(path, fieldProfile), o.Profile); err != nil {
			return err
		}
	}
	if o.Effort != "" {
		if err := CheckEnum(FieldPath(path, fieldEffort), o.Effort); err != nil {
			return err
		}
	}
	if o.Pattern == PatternDecompose && (o.Profile != "" || o.Effort != "") {
		return Invalid(path, MsgDecomposeCombined)
	}
	return nil
}

func checkMin(path string, v, lowest int) error {
	if v < lowest {
		return Invalid(path, "%d is below minimum %d", v, lowest)
	}
	return nil
}

func checkMax(path string, v, highest int) error {
	if v > highest {
		return Invalid(path, "%d is above maximum %d", v, highest)
	}
	return nil
}

func firstError(errs []error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
