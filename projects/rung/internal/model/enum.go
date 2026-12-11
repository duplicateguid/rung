package model

import (
	"fmt"
	"slices"
)

// Enum is implemented by every named string type in this package (and in internal/rules) whose values come from a
// fixed set. EnumValues lists the allowed values in their canonical order; schema generation maps it to `enum`.
type Enum interface {
	EnumValues() []string
}

// EnumError reports a value outside an enum's allowed set.
type EnumError struct {
	Type    string
	Value   string
	Allowed []string
}

// Error lists the allowed values so the caller can correct the input.
func (e *EnumError) Error() string {
	return fmt.Sprintf("%q is not a valid %s; allowed values: %s", e.Value, e.Type, joinValues(e.Allowed))
}

// EnumStrings converts a slice of enum values to plain strings.
func EnumStrings[T ~string](values []T) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = string(v)
	}
	return out
}

// ParseEnum returns text as T when it is one of allowed, or an *EnumError naming typeName.
func ParseEnum[T ~string](typeName string, allowed []T, text string) (T, error) {
	if slices.Contains(allowed, T(text)) {
		return T(text), nil
	}
	return "", &EnumError{Type: typeName, Value: text, Allowed: EnumStrings(allowed)}
}

func unmarshalEnum[T ~string](dst *T, typeName string, allowed []T, text []byte) error {
	v, err := ParseEnum(typeName, allowed, string(text))
	if err != nil {
		return err
	}
	*dst = v
	return nil
}

// WorkKind is what a block does.
type WorkKind string

// WorkKind values.
const (
	WorkCoordinate     WorkKind = "coordinate"
	WorkPlan           WorkKind = "plan"
	WorkReview         WorkKind = "review"
	WorkSecurityReview WorkKind = "security_review"
	WorkExplore        WorkKind = "explore"
	WorkMechanicalEdit WorkKind = "mechanical_edit"
	WorkDocs           WorkKind = "docs"
	WorkImplement      WorkKind = "implement"
	WorkTest           WorkKind = "test"
	WorkDebug          WorkKind = "debug"
)

var workKinds = []WorkKind{
	WorkCoordinate, WorkPlan, WorkReview, WorkSecurityReview, WorkExplore,
	WorkMechanicalEdit, WorkDocs, WorkImplement, WorkTest, WorkDebug,
}

// EnumValues lists every WorkKind.
func (WorkKind) EnumValues() []string { return EnumStrings(workKinds) }

// Valid reports whether w is a known WorkKind.
func (w WorkKind) Valid() bool { return slices.Contains(workKinds, w) }

// UnmarshalText rejects unknown values.
func (w *WorkKind) UnmarshalText(b []byte) error { return unmarshalEnum(w, "work_kind", workKinds, b) }

// Verifier is the strongest automatic check the block's output faces, weakest first.
type Verifier string

// Verifier values, weakest first.
const (
	VerifierNone             Verifier = "none"
	VerifierHumanRead        Verifier = "human_read"
	VerifierLintBuild        Verifier = "lint_build"
	VerifierUnitTests        Verifier = "unit_tests"
	VerifierFailingTestRepro Verifier = "failing_test_repro"
	VerifierIntegrationTests Verifier = "integration_tests"
)

var verifiers = []Verifier{
	VerifierNone, VerifierHumanRead, VerifierLintBuild, VerifierUnitTests, VerifierFailingTestRepro,
	VerifierIntegrationTests,
}

// EnumValues lists every Verifier, weakest first.
func (Verifier) EnumValues() []string { return EnumStrings(verifiers) }

// Valid reports whether v is a known Verifier.
func (v Verifier) Valid() bool { return slices.Contains(verifiers, v) }

// UnmarshalText rejects unknown values.
func (v *Verifier) UnmarshalText(b []byte) error { return unmarshalEnum(v, "verifier", verifiers, b) }

// SpecPrecision is how completely the block is specified.
type SpecPrecision string

// SpecPrecision values.
const (
	SpecExact     SpecPrecision = "exact"
	SpecClear     SpecPrecision = "clear"
	SpecPartial   SpecPrecision = "partial"
	SpecAmbiguous SpecPrecision = "ambiguous"
)

var specPrecisions = []SpecPrecision{SpecExact, SpecClear, SpecPartial, SpecAmbiguous}

// EnumValues lists every SpecPrecision.
func (SpecPrecision) EnumValues() []string { return EnumStrings(specPrecisions) }

// Valid reports whether s is a known SpecPrecision.
func (s SpecPrecision) Valid() bool { return slices.Contains(specPrecisions, s) }

// UnmarshalText rejects unknown values.
func (s *SpecPrecision) UnmarshalText(b []byte) error {
	return unmarshalEnum(s, "spec_precision", specPrecisions, b)
}

// Novelty is whether an in-repo pattern exists for the work.
type Novelty string

// Novelty values.
const (
	NoveltyPatternExists Novelty = "pattern_exists"
	NoveltyAdaptPattern  Novelty = "adapt_pattern"
	NoveltyNovel         Novelty = "novel"
)

var novelties = []Novelty{NoveltyPatternExists, NoveltyAdaptPattern, NoveltyNovel}

// EnumValues lists every Novelty.
func (Novelty) EnumValues() []string { return EnumStrings(novelties) }

// Valid reports whether n is a known Novelty.
func (n Novelty) Valid() bool { return slices.Contains(novelties, n) }

// UnmarshalText rejects unknown values.
func (n *Novelty) UnmarshalText(b []byte) error { return unmarshalEnum(n, "novelty", novelties, b) }

// RiskDomain is an area where a defect is costly.
type RiskDomain string

// RiskDomain values.
const (
	RiskSecurity      RiskDomain = "security"
	RiskAuth          RiskDomain = "auth"
	RiskCrypto        RiskDomain = "crypto"
	RiskSecrets       RiskDomain = "secrets"
	RiskDataMigration RiskDomain = "data_migration"
	RiskPublicAPI     RiskDomain = "public_api"
	RiskConcurrency   RiskDomain = "concurrency"
	RiskInfraDeploy   RiskDomain = "infra_deploy"
	RiskBilling       RiskDomain = "billing"
)

var riskDomains = []RiskDomain{
	RiskSecurity, RiskAuth, RiskCrypto, RiskSecrets, RiskDataMigration, RiskPublicAPI, RiskConcurrency,
	RiskInfraDeploy, RiskBilling,
}

// EnumValues lists every RiskDomain.
func (RiskDomain) EnumValues() []string { return EnumStrings(riskDomains) }

// Valid reports whether r is a known RiskDomain.
func (r RiskDomain) Valid() bool { return slices.Contains(riskDomains, r) }

// UnmarshalText rejects unknown values.
func (r *RiskDomain) UnmarshalText(b []byte) error {
	return unmarshalEnum(r, "risk_domain", riskDomains, b)
}

// Profile is a rung of the model ladder.
type Profile string

// Profile values in ladder order.
const (
	ProfileP0  Profile = "P0"
	ProfileP1  Profile = "P1"
	ProfileP2L Profile = "P2L"
	ProfileP2  Profile = "P2"
	ProfileP3  Profile = "P3"
	ProfileP3b Profile = "P3b"
	ProfileP4M Profile = "P4M"
	ProfileP4  Profile = "P4"
)

var profiles = []Profile{
	ProfileP0, ProfileP1, ProfileP2L, ProfileP2, ProfileP3, ProfileP3b, ProfileP4M, ProfileP4,
}

// EnumValues lists every Profile in ladder order.
func (Profile) EnumValues() []string { return EnumStrings(profiles) }

// Valid reports whether p is a known Profile.
func (p Profile) Valid() bool { return slices.Contains(profiles, p) }

// UnmarshalText rejects unknown values.
func (p *Profile) UnmarshalText(b []byte) error { return unmarshalEnum(p, "profile", profiles, b) }

// Family is a model family.
type Family string

// Family values.
const (
	FamilyHaiku  Family = "haiku"
	FamilyMAI    Family = "mai"
	FamilySonnet Family = "sonnet"
	FamilyOpus   Family = "opus"
)

var families = []Family{FamilyHaiku, FamilyMAI, FamilySonnet, FamilyOpus}

// EnumValues lists every Family.
func (Family) EnumValues() []string { return EnumStrings(families) }

// Valid reports whether f is a known Family.
func (f Family) Valid() bool { return slices.Contains(families, f) }

// UnmarshalText rejects unknown values.
func (f *Family) UnmarshalText(b []byte) error { return unmarshalEnum(f, "model_family", families, b) }

// Effort is a reasoning effort level, lowest first.
type Effort string

// Effort values, lowest first.
const (
	EffortLow    Effort = "low"
	EffortMedium Effort = "medium"
	EffortHigh   Effort = "high"
	EffortXHigh  Effort = "xhigh"
	EffortMax    Effort = "max"
)

var efforts = []Effort{EffortLow, EffortMedium, EffortHigh, EffortXHigh, EffortMax}

// EnumValues lists every Effort, lowest first.
func (Effort) EnumValues() []string { return EnumStrings(efforts) }

// Valid reports whether e is a known Effort.
func (e Effort) Valid() bool { return slices.Contains(efforts, e) }

// UnmarshalText rejects unknown values.
func (e *Effort) UnmarshalText(b []byte) error { return unmarshalEnum(e, "effort", efforts, b) }

// Pattern is how a block is executed.
type Pattern string

// Pattern values.
const (
	PatternSingle     Pattern = "single"
	PatternDecompose  Pattern = "decompose"
	PatternReviewLoop Pattern = "review_loop"
	PatternRefineSpec Pattern = "refine_spec"
	PatternHuman      Pattern = "human"
)

var patterns = []Pattern{PatternSingle, PatternDecompose, PatternReviewLoop, PatternRefineSpec, PatternHuman}

// overridePatterns are the patterns a user_override may request.
var overridePatterns = []Pattern{PatternSingle, PatternDecompose}

// EnumValues lists every Pattern.
func (Pattern) EnumValues() []string { return EnumStrings(patterns) }

// Valid reports whether p is a known Pattern.
func (p Pattern) Valid() bool { return slices.Contains(patterns, p) }

// HasProfile reports whether a block with this pattern runs on one ladder profile (single and decompose do; a
// review loop describes its own roles; refine_spec and human spawn nothing).
func (p Pattern) HasProfile() bool {
	switch p {
	case PatternSingle, PatternDecompose:
		return true
	case PatternReviewLoop, PatternRefineSpec, PatternHuman:
		return false
	}
	return false
}

// UnmarshalText rejects unknown values.
func (p *Pattern) UnmarshalText(b []byte) error { return unmarshalEnum(p, "pattern", patterns, b) }

// PriorFailure is why the previous attempt at a block failed.
type PriorFailure string

// PriorFailure values.
const (
	FailureNone           PriorFailure = "none"
	FailureValidation     PriorFailure = "validation_failed"
	FailureAmbiguity      PriorFailure = "worker_escalated_ambiguity"
	FailureLoopCapHit     PriorFailure = "loop_cap_hit"
	FailureReviewRejected PriorFailure = "review_rejected"
)

const priorFailureTypeName = "prior_failure"

var priorFailures = []PriorFailure{
	FailureNone, FailureValidation, FailureAmbiguity, FailureLoopCapHit, FailureReviewRejected,
}

// EnumValues lists every PriorFailure.
func (PriorFailure) EnumValues() []string { return EnumStrings(priorFailures) }

// Valid reports whether f is a known PriorFailure.
func (f PriorFailure) Valid() bool { return slices.Contains(priorFailures, f) }

// UnmarshalText rejects unknown values.
func (f *PriorFailure) UnmarshalText(b []byte) error {
	return unmarshalEnum(f, priorFailureTypeName, priorFailures, b)
}

// Unit is the execution unit a block runs in.
type Unit string

// Unit values.
const (
	UnitChildSession Unit = "child_session"
	UnitTaskAgent    Unit = "task_agent"
)

var units = []Unit{UnitChildSession, UnitTaskAgent}

// EnumValues lists every Unit.
func (Unit) EnumValues() []string { return EnumStrings(units) }

// Valid reports whether u is a known Unit.
func (u Unit) Valid() bool { return slices.Contains(units, u) }

// UnmarshalText rejects unknown values.
func (u *Unit) UnmarshalText(b []byte) error { return unmarshalEnum(u, "unit", units, b) }

// Location is where a block executes.
type Location string

// Location values.
const (
	LocationLocal Location = "local"
	LocationCloud Location = "cloud"
)

var locations = []Location{LocationLocal, LocationCloud}

// EnumValues lists every Location.
func (Location) EnumValues() []string { return EnumStrings(locations) }

// Valid reports whether l is a known Location.
func (l Location) Valid() bool { return slices.Contains(locations, l) }

// UnmarshalText rejects unknown values.
func (l *Location) UnmarshalText(b []byte) error {
	return unmarshalEnum(l, "execution_location", locations, b)
}

// StepKind names a step of a review loop.
type StepKind string

// StepKind values.
const (
	StepImplement StepKind = "implement"
	StepReview    StepKind = "review"
	StepFix       StepKind = "fix"
)

var stepKinds = []StepKind{StepImplement, StepReview, StepFix}

// EnumValues lists every StepKind in loop order.
func (StepKind) EnumValues() []string { return EnumStrings(stepKinds) }

// Valid reports whether s is a known StepKind.
func (s StepKind) Valid() bool { return slices.Contains(stepKinds, s) }

// UnmarshalText rejects unknown values.
func (s *StepKind) UnmarshalText(b []byte) error { return unmarshalEnum(s, "step", stepKinds, b) }

// Next is what follows a failed attempt: a ladder profile, the review loop, or a human.
type Next string

// NextReviewLoop and NextHuman are the non-profile Next values.
const (
	NextReviewLoop = Next(PatternReviewLoop)
	NextHuman      = Next(PatternHuman)
)

func nextValues() []Next {
	out := make([]Next, 0, len(profiles)+2)
	for _, p := range profiles {
		out = append(out, Next(p))
	}
	return append(out, NextReviewLoop, NextHuman)
}

// NextProfile returns p as a Next value.
func NextProfile(p Profile) Next { return Next(p) }

// Profile returns the ladder profile n names, if it names one.
func (n Next) Profile() (Profile, bool) {
	p := Profile(n)
	return p, p.Valid()
}

// EnumValues lists every Next: the profiles in ladder order, then review_loop and human.
func (Next) EnumValues() []string { return EnumStrings(nextValues()) }

// Valid reports whether n is a profile, review_loop or human.
func (n Next) Valid() bool { return slices.Contains(nextValues(), n) }

// UnmarshalText rejects unknown values.
func (n *Next) UnmarshalText(b []byte) error {
	return unmarshalEnum(n, "next_on_failure", nextValues(), b)
}
