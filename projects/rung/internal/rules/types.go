// Package rules holds the selection rules config: the model ladder, the ordered rules with typed predicates, the
// pattern templates, escalation and override settings, and the price table. The config is YAML (decoded strictly
// with KnownFields) and validated as a whole by Rules.Validate when it loads, so a bad predicate or dangling profile
// is reported up front rather than when a rule is evaluated.
package rules

import "github.com/duplicateguid/rung/projects/rung/internal/model"

// Rules is the whole selection config. JSON and YAML field names are identical. Every field without omitempty or
// omitzero is a required key: decoding (UnmarshalJSON, UnmarshalYAML) rejects a document that leaves one out or adds
// an unknown one, at every level, so an omitted key never silently becomes false, 0 or "".
type Rules struct {
	Version                string                        `json:"version" yaml:"version"`
	LoopCap                int                           `json:"loop_cap" yaml:"loop_cap" jsonschema:"minimum=0"`
	EffortOrder            []model.Effort                `json:"effort_order" yaml:"effort_order"`
	VerifierOrder          []model.Verifier              `json:"verifier_order" yaml:"verifier_order"`
	Defaults               model.Defaults                `json:"defaults" yaml:"defaults"`
	Families               map[model.Family]FamilyLimits `json:"families" yaml:"families"`
	LadderOrder            []model.Profile               `json:"ladder_order" yaml:"ladder_order"`
	Ladder                 map[model.Profile]Rung        `json:"ladder" yaml:"ladder"`
	ReviewWhenCodeProfiles []model.Profile               `json:"review_when_code_profiles" yaml:"review_when_code_profiles"`
	CriticalDomains        []model.RiskDomain            `json:"critical_domains" yaml:"critical_domains"`
	UnitRules              UnitRules                     `json:"unit_rules" yaml:"unit_rules"`
	Execution              Execution                     `json:"execution" yaml:"execution"`
	Patterns               Patterns                      `json:"patterns" yaml:"patterns"`
	Escalation             Escalation                    `json:"escalation" yaml:"escalation"`
	Override               Override                      `json:"override" yaml:"override"`
	Rules                  []Rule                        `json:"rules" yaml:"rules"`
	// Targets map the selected family per agent tool (claude, copilot, ...). Optional, so a rules file written
	// before targets existed still decodes; the built-in rules define them.
	Targets map[string]Target `json:"targets,omitempty" yaml:"targets,omitempty"`
	// Pricing is optional: without it every call is unpriced unless the source records a billed amount.
	Pricing Pricing `json:"pricing,omitzero" yaml:"pricing,omitempty"`
}

// FamilyLimits clamps the effort a model family accepts.
type FamilyLimits struct {
	MinEffort model.Effort `json:"min_effort" yaml:"min_effort"`
	MaxEffort model.Effort `json:"max_effort" yaml:"max_effort"`
}

// Rung is one ladder entry.
type Rung struct {
	Name        string       `json:"name" yaml:"name"`
	ModelFamily model.Family `json:"model_family" yaml:"model_family"`
	Effort      model.Effort `json:"effort" yaml:"effort"`
	// EscalatesTo is the next profile up, or human at the top.
	EscalatesTo model.Next `json:"escalates_to" yaml:"escalates_to"`
}

// UnitRules decides whether a block runs as a child session (and PRs) or a task agent.
type UnitRules struct {
	ChildSessionWorkKinds []model.WorkKind `json:"child_session_work_kinds" yaml:"child_session_work_kinds"`
	ChildSessionPatterns  []model.Pattern  `json:"child_session_patterns" yaml:"child_session_patterns"`
	// PRTargetPlaceholder is the pr_target when a descriptor names no integration branch.
	PRTargetPlaceholder string `json:"pr_target_placeholder" yaml:"pr_target_placeholder"`
}

// Execution decides which blocks may run in the cloud.
type Execution struct {
	CloudEnabled           bool             `json:"cloud_enabled" yaml:"cloud_enabled"`
	CloudProfiles          []model.Profile  `json:"cloud_profiles" yaml:"cloud_profiles"`
	CloudPatterns          []model.Pattern  `json:"cloud_patterns" yaml:"cloud_patterns"`
	CloudExcludedWorkKinds []model.WorkKind `json:"cloud_excluded_work_kinds" yaml:"cloud_excluded_work_kinds"`
}

// Patterns holds the templates for the multi-session patterns.
type Patterns struct {
	Decompose  DecomposeTemplate `json:"decompose" yaml:"decompose"`
	ReviewLoop LoopTemplate      `json:"review_loop" yaml:"review_loop"`
}

// DecomposeTemplate configures pattern=decompose.
type DecomposeTemplate struct {
	Persona            string        `json:"persona" yaml:"persona"`
	CoordinatorProfile model.Profile `json:"coordinator_profile" yaml:"coordinator_profile"`
	Why                string        `json:"why" yaml:"why"`
}

// LoopTemplate configures pattern=review_loop.
type LoopTemplate struct {
	Persona            string        `json:"persona" yaml:"persona"`
	CoordinatorProfile model.Profile `json:"coordinator_profile" yaml:"coordinator_profile"`
	Implement          ImplementStep `json:"implement" yaml:"implement"`
	Review             ReviewStep    `json:"review" yaml:"review"`
	Fix                FixStep       `json:"fix" yaml:"fix"`
	MaxCycles          int           `json:"max_cycles" yaml:"max_cycles" jsonschema:"minimum=0"`
	ClosingReview      bool          `json:"closing_review" yaml:"closing_review"`
	OnExhausted        model.Pattern `json:"on_exhausted" yaml:"on_exhausted"`
	Why                string        `json:"why" yaml:"why"`
}

// ImplementStep picks the implementer's profile by novelty; every novelty must be covered.
type ImplementStep struct {
	ByNovelty map[model.Novelty]model.Profile `json:"by_novelty" yaml:"by_novelty"`
	Unit      model.Unit                      `json:"unit" yaml:"unit"`
}

// ReviewStep configures the loop's reviewer.
type ReviewStep struct {
	Profile      model.Profile `json:"profile" yaml:"profile"`
	Agent        string        `json:"agent" yaml:"agent"`
	Unit         model.Unit    `json:"unit" yaml:"unit"`
	FreshContext bool          `json:"fresh_context" yaml:"fresh_context"`
}

// FixStep configures the loop's fixer.
type FixStep struct {
	Profile model.Profile `json:"profile" yaml:"profile"`
	Unit    model.Unit    `json:"unit" yaml:"unit"`
}

// Escalation configures rule R0, which steps up the ladder after a failed attempt. The *Note fields are templates:
// OverrideNote takes {profile}, LoopEscalationNote takes {attempt}.
type Escalation struct {
	Rule               string             `json:"rule" yaml:"rule"`
	MaxAttempt         int                `json:"max_attempt" yaml:"max_attempt" jsonschema:"minimum=1"`
	AmbiguityFailure   model.PriorFailure `json:"ambiguity_failure" yaml:"ambiguity_failure"`
	AmbiguityWhy       string             `json:"ambiguity_why" yaml:"ambiguity_why"`
	ExhaustedWhy       string             `json:"exhausted_why" yaml:"exhausted_why"`
	CodeLoopProfile    model.Profile      `json:"code_loop_profile" yaml:"code_loop_profile"`
	CodeLoopPattern    model.Pattern      `json:"code_loop_pattern" yaml:"code_loop_pattern"`
	LoopExhaustedWhy   string             `json:"loop_exhausted_why" yaml:"loop_exhausted_why"`
	LoopEscalationNote string             `json:"loop_escalation_note" yaml:"loop_escalation_note"`
	OffLadderEfforts   []model.Effort     `json:"off_ladder_efforts" yaml:"off_ladder_efforts"`
	OffLadderWhy       string             `json:"off_ladder_why" yaml:"off_ladder_why"`
	OverrideNote       string             `json:"override_note" yaml:"override_note"`
}

// Override configures rule U0, the user override. ProfileNote is a template taking {profile}.
type Override struct {
	Rule        string `json:"rule" yaml:"rule"`
	ProfileNote string `json:"profile_note" yaml:"profile_note"`
	// SingleSkips are the rule ids a pattern=single or profile override skips.
	SingleSkips []string `json:"single_skips" yaml:"single_skips"`
	// DecomposeRule is the id of the rule a pattern=decompose override forces; its pattern must be decompose.
	DecomposeRule string `json:"decompose_rule" yaml:"decompose_rule"`
	DecomposeWhy  string `json:"decompose_why" yaml:"decompose_why"`
}

// Rule is one ordered selection rule: the first whose When matches decides.
type Rule struct {
	ID   string    `json:"id" yaml:"id"`
	When Predicate `json:"when" yaml:"when"`
	Then Action    `json:"then" yaml:"then"`
	Why  string    `json:"why" yaml:"why"`
	// FlagContextOver adds a price-tier note to the rationale above this many tokens; 0 disables it.
	FlagContextOver int `json:"flag_context_over,omitempty" yaml:"flag_context_over,omitempty" jsonschema:"minimum=0"`
	// EchoInputs appends novelty, spec_precision and verifier to the why.
	EchoInputs bool `json:"echo_inputs,omitempty" yaml:"echo_inputs,omitempty"`
}

// Action is what a matching rule selects. Profile is required for pattern=single and absent otherwise (decompose
// takes the decompose template's coordinator profile). CodePattern replaces the pattern when the block writes code.
type Action struct {
	Pattern      model.Pattern         `json:"pattern" yaml:"pattern"`
	Profile      model.Profile         `json:"profile,omitempty" yaml:"profile,omitempty"`
	Review       bool                  `json:"review,omitempty" yaml:"review,omitempty"`
	CodePattern  model.Pattern         `json:"code_pattern,omitempty" yaml:"code_pattern,omitempty"`
	ReviewPolicy *ReviewPolicyTemplate `json:"review_policy,omitempty" yaml:"review_policy,omitempty"`
}

// ReviewPolicyTemplate is the review policy a rule attaches to a single implementer.
type ReviewPolicyTemplate struct {
	ReviewerProfile model.Profile `json:"reviewer_profile" yaml:"reviewer_profile"`
	FixProfile      model.Profile `json:"fix_profile" yaml:"fix_profile"`
	MaxFixRounds    int           `json:"max_fix_rounds" yaml:"max_fix_rounds" jsonschema:"minimum=0"`
	OnUnresolved    model.Pattern `json:"on_unresolved" yaml:"on_unresolved"`
}
