package model

import "slices"

// Descriptor describes one block of delegated work: the selection request. Required fields have no omitempty;
// optional fields are pointers or zero-valued when absent so WithDefaults can tell "absent" from "false".
type Descriptor struct {
	ID                     string        `json:"id" jsonschema_description:"Block id from the plan."`
	WorkKind               WorkKind      `json:"work_kind" jsonschema_description:"plan requires writes_code=false and no user_override.pattern=decompose."`
	WritesCode             bool          `json:"writes_code"`
	NeedsCodeUnderstanding *bool         `json:"needs_code_understanding,omitempty" jsonschema:"default=true"`
	Verifier               Verifier      `json:"verifier"`
	SpecPrecision          SpecPrecision `json:"spec_precision"`
	Novelty                Novelty       `json:"novelty"`
	RiskDomains            []RiskDomain  `json:"risk_domains" jsonschema:"uniqueItems=true"`
	IndependentSeams       int           `json:"independent_seams" jsonschema:"minimum=1"`
	EstContextTokens       int           `json:"est_context_tokens" jsonschema:"minimum=0"`
	Depth                  int           `json:"depth" jsonschema:"minimum=0,maximum=1"`
	Attempt                int           `json:"attempt" jsonschema:"minimum=0"`
	LocalOnly              *bool         `json:"local_only,omitempty" jsonschema:"default=true" jsonschema_description:"Conservative default true: the block needs local-only resources and runs locally. Set false to allow cloud execution."`
	IntegrationBranch      string        `json:"integration_branch,omitempty" jsonschema_description:"Branch that child-session PRs target; optional."`
	Title                  string        `json:"title,omitempty" jsonschema_description:"Plan-only: block title shown by the plan renderer."`
	DependsOn              []string      `json:"depends_on,omitempty" jsonschema_description:"Plan-only: ids of blocks that must finish first."`
	Parent                 string        `json:"parent,omitempty" jsonschema_description:"Plan-only: id of the decompose block this block is a child of."`
	Branch                 string        `json:"branch,omitempty" jsonschema_description:"Plan-only: working branch shown in a sub-coordinator section."`
	PriorFailure           PriorFailure  `json:"prior_failure,omitempty" jsonschema:"default=none"`
	UserOverride           *UserOverride `json:"user_override,omitempty"`
}

// UserOverride is the user's explicit choice of pattern, profile or effort (rule U0). Empty fields are unset.
type UserOverride struct {
	Pattern Pattern `json:"pattern,omitempty" yaml:"pattern,omitempty"`
	Profile Profile `json:"profile,omitempty" yaml:"profile,omitempty"`
	Effort  Effort  `json:"effort,omitempty" yaml:"effort,omitempty"`
}

// IsZero reports whether no override field is set (an absent or empty user_override).
func (o UserOverride) IsZero() bool { return o == UserOverride{} }

// Defaults are the descriptor fields the rules config fills in when a descriptor omits them.
type Defaults struct {
	NeedsCodeUnderstanding bool         `json:"needs_code_understanding" yaml:"needs_code_understanding"`
	PriorFailure           PriorFailure `json:"prior_failure" yaml:"prior_failure"`
	UserOverride           UserOverride `json:"user_override" yaml:"user_override"`
}

// WithDefaults returns a copy of d with every absent optional field taken from def. Slices are copied so the
// result can be changed without touching d.
func (d Descriptor) WithDefaults(def Defaults) Descriptor {
	out := d
	out.RiskDomains = slices.Clone(d.RiskDomains)
	out.DependsOn = slices.Clone(d.DependsOn)
	if out.NeedsCodeUnderstanding == nil {
		out.NeedsCodeUnderstanding = Ptr(def.NeedsCodeUnderstanding)
	}
	if out.PriorFailure == "" {
		out.PriorFailure = def.PriorFailure
	}
	if out.UserOverride == nil {
		out.UserOverride = Ptr(def.UserOverride)
	}
	return out
}

// NeedsCode is needs_code_understanding, true when absent (the schema default).
func (d Descriptor) NeedsCode() bool {
	return d.NeedsCodeUnderstanding == nil || *d.NeedsCodeUnderstanding
}

// IsLocalOnly is local_only, true when absent (the conservative default).
func (d Descriptor) IsLocalOnly() bool { return d.LocalOnly == nil || *d.LocalOnly }

// Failure is prior_failure, none when absent.
func (d Descriptor) Failure() PriorFailure {
	if d.PriorFailure == "" {
		return FailureNone
	}
	return d.PriorFailure
}

// Override is user_override, the zero override when absent.
func (d Descriptor) Override() UserOverride {
	if d.UserOverride == nil {
		return UserOverride{}
	}
	return *d.UserOverride
}

// Ptr returns a pointer to a copy of v.
func Ptr[T any](v T) *T { return &v }
