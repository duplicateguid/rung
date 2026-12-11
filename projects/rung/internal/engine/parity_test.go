package engine

// Ports of the Python selector's behaviour tests. Request validation lives in internal/model, and rendering and
// command-line handling belong to the packages that own them.

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

const (
	vecExplore         = "T1"
	vecImplement       = "T4"
	vecHuman           = "T15"
	vecCloud           = "X1-cloud-p2"
	vecOrdinaryCertain = "S3-ordinary-certain"
	vecLoopNovel       = "S5-loop-novel"
	vecLoopNotNovel    = "S6-loop-not-novel"
	vecDebugNoRepro    = "S8-debug-no-repro"

	largeContextWarning = "exceeds"

	wantHuman     = "human/R0///"
	wantPlan      = "single/R3.0b/P4M/opus/medium"
	wantRiskyPlan = "single/R3.0a/P4/opus/high"
)

type edit func(*model.Descriptor)

// selected runs the engine on the named vector with the default rules, after edits.
func selected(t *testing.T, name string, edits ...edit) model.Response {
	t.Helper()
	d := descriptorOf(t, name)
	for _, e := range edits {
		e(&d)
	}
	return selectOrSkip(t, d, loadRules(t))
}

func retry(attempt int, failure model.PriorFailure) edit {
	return func(d *model.Descriptor) { d.Attempt, d.PriorFailure = attempt, failure }
}

func override(o model.UserOverride) edit {
	return func(d *model.Descriptor) { d.UserOverride = &o }
}

// value dereferences p, giving the zero value (printed as empty) when it is null.
func value[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

// summary is the "pattern/rule/profile/family/effort" of a response; null fields are empty.
func summary(r model.Response) string {
	return strings.Join([]string{string(r.Pattern), r.Rule, string(value(r.Profile)),
		string(value(r.ModelFamily)), string(value(r.Effort))}, "/")
}

func check[T comparable](t *testing.T, label string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %v, want %v", label, got, want)
	}
}

func TestSelectionCases(t *testing.T) {
	// plan and coordinate are read-only blocks built from the explore vector.
	kind := func(k model.WorkKind) edit {
		return func(d *model.Descriptor) {
			d.WorkKind, d.WritesCode, d.Verifier = k, false, model.VerifierHumanRead
			d.SpecPrecision, d.EstContextTokens = model.SpecClear, 30000
		}
	}
	big := func(d *model.Descriptor) {
		kind(model.WorkImplement)(d)
		d.WritesCode, d.Verifier, d.IndependentSeams = true, model.VerifierUnitTests, 4
	}
	risk := func(domain model.RiskDomain) edit {
		return func(d *model.Descriptor) { d.RiskDomains = []model.RiskDomain{domain} }
	}
	failed := model.FailureValidation
	rejected := model.FailureReviewRejected
	ambiguity := model.FailureAmbiguity

	tests := []struct {
		name  string
		from  string
		edits []edit
		want  string
	}{
		{"stdin single", vecImplement, nil, "single/R8.2/P2/sonnet/medium"},
		{"retry of a reviewed block", vecOrdinaryCertain, []edit{retry(1, rejected)}, "review_loop/R0///"},
		{"loop never retried", vecLoopNovel, []edit{retry(1, rejected)}, wantHuman},
		{"loop exhausted", vecLoopNovel, []edit{retry(2, rejected)}, wantHuman},
		{"past the loop is human", vecLoopNotNovel, []edit{retry(3, rejected),
			func(d *model.Descriptor) { d.RiskDomains = []model.RiskDomain{} }}, wantHuman},
		{"ambiguity refines before loop", vecLoopNovel, []edit{retry(1, ambiguity)}, "refine_spec/R0///"},
		{"profile override stays single", vecLoopNovel, []edit{override(model.UserOverride{Profile: model.ProfileP4})},
			"single/U0(R4a)/P4/opus/high"},
		{"non-code debug stays single", vecDebugNoRepro,
			[]edit{func(d *model.Descriptor) { d.WritesCode = false }}, "single/R6.2/P4/opus/high"},
		{"coordinate", vecExplore, []edit{kind(model.WorkCoordinate)}, "single/R3.1/P2/sonnet/medium"},
		{"decompose", vecExplore, []edit{big}, "decompose/R2/P2/sonnet/medium"},
		{"forced decompose", vecExplore, []edit{big, func(d *model.Descriptor) { d.IndependentSeams = 1 },
			override(model.UserOverride{Pattern: model.PatternDecompose})}, "decompose/U0(R2)/P2/sonnet/medium"},
		{"decompose first retry", vecExplore, []edit{big, retry(1, failed)}, "decompose/R0/P3/sonnet/high"},
		{"decompose second retry", vecExplore, []edit{big, retry(2, failed)}, "decompose/R0/P4/opus/high"},
		{"decompose exhausted", vecExplore, []edit{big, retry(3, failed)}, wantHuman},
		{"plan", vecExplore, []edit{kind(model.WorkPlan)}, wantPlan},
		{"plan billing risk", vecExplore, []edit{kind(model.WorkPlan), risk(model.RiskBilling)},
			wantRiskyPlan},
		{"plan security risk", vecExplore, []edit{kind(model.WorkPlan), risk(model.RiskSecurity)},
			wantRiskyPlan},
		{"plan ignores mechanical verifier", vecExplore, []edit{kind(model.WorkPlan), func(d *model.Descriptor) {
			d.NeedsCodeUnderstanding, d.Verifier = model.Ptr(false), model.VerifierIntegrationTests
		}}, wantPlan},
		{"plan ignores ambiguity", vecExplore, []edit{kind(model.WorkPlan),
			func(d *model.Descriptor) { d.SpecPrecision = model.SpecAmbiguous }}, wantPlan},
		{"plan first retry", vecExplore, []edit{kind(model.WorkPlan), retry(1, failed)}, "single/R0/P4/opus/high"},
		{"plan second retry", vecExplore, []edit{kind(model.WorkPlan), retry(2, failed)}, wantHuman},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := selected(t, tt.from, tt.edits...)
			check(t, "summary", summary(got), tt.want)
			check(t, "model_id", got.ModelID, nil)
			if got.Rationale == "" {
				t.Error("empty rationale")
			}
		})
	}
}

func TestPlanUnit(t *testing.T) {
	got := selected(t, vecExplore, func(d *model.Descriptor) { d.WorkKind = model.WorkPlan })
	check(t, "unit", value(got.Unit), model.UnitChildSession)
	check(t, "pr_target", got.PRTarget, nil)
}

func TestLargeContextFlagged(t *testing.T) {
	flagged := selected(t, "T22")
	if !strings.Contains(flagged.Rationale, "180000") {
		t.Errorf("rationale does not name the limit: %s", flagged.Rationale)
	}
	if strings.Contains(selected(t, vecExplore).Rationale, largeContextWarning) {
		t.Error("small context flagged")
	}
}

func TestNullFieldsForNonSpawnPatterns(t *testing.T) {
	for _, name := range []string{"T11", vecHuman, "T19"} {
		t.Run(name, func(t *testing.T) {
			got := selected(t, name)
			if got.Profile != nil || got.ModelFamily != nil || got.Effort != nil {
				t.Errorf("summary = %s, want null profile, family and effort", summary(got))
			}
		})
	}
}

func TestExecutionLocation(t *testing.T) {
	t.Run("cloud disabled forces local", func(t *testing.T) {
		r := loadRules(t)
		r.Execution.CloudEnabled = false
		got := selectOrSkip(t, descriptorOf(t, vecCloud), r)
		check(t, "execution_location", value(got.ExecutionLocation), model.LocationLocal)
	})
	t.Run("ineligible profile stays local", func(t *testing.T) {
		got := selected(t, vecCloud, func(d *model.Descriptor) {
			d.RiskDomains, d.Novelty = []model.RiskDomain{}, model.NoveltyNovel
			d.Verifier = model.VerifierIntegrationTests
		})
		if slices.Contains(loadRules(t).Execution.CloudProfiles, value(got.Profile)) {
			t.Errorf("profile %s is cloud eligible", value(got.Profile))
		}
		check(t, "execution_location", value(got.ExecutionLocation), model.LocationLocal)
	})
}

func TestLadderEscalation(t *testing.T) {
	r := loadRules(t)
	for name, rung := range r.Ladder {
		if _, ok := r.Families[rung.ModelFamily]; !ok {
			t.Errorf("%s: unknown family %s", name, rung.ModelFamily)
		}
		seen := map[model.Profile]bool{}
		for cur := model.NextProfile(name); cur != model.NextHuman; {
			p, ok := cur.Profile()
			if _, onLadder := r.Ladder[p]; !ok || !onLadder || seen[p] {
				t.Fatalf("%s: escalation reaches %q (cycle or off ladder)", name, cur)
			}
			seen[p] = true
			cur = r.Ladder[p].EscalatesTo
		}
	}
}

func TestEffortClamping(t *testing.T) {
	tests := []struct {
		name    string
		profile model.Profile
		effort  model.Effort
		cap     model.Effort
		want    model.Effort
	}{
		{"mai max", model.ProfileP2L, model.EffortMax, model.EffortMax, model.EffortMax},
		{"mai capped", model.ProfileP2L, model.EffortMax, model.EffortHigh, model.EffortHigh},
		{"sonnet xhigh", model.ProfileP2, model.EffortXHigh, model.EffortMax, model.EffortXHigh},
		{"opus low", model.ProfileP4, model.EffortLow, model.EffortMax, model.EffortLow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := loadRules(t)
			limits := r.Families[model.FamilyMAI]
			limits.MaxEffort = tt.cap
			r.Families[model.FamilyMAI] = limits
			d := descriptorOf(t, vecImplement)
			d.UserOverride = &model.UserOverride{Profile: tt.profile, Effort: tt.effort}
			check(t, "effort", value(selectOrSkip(t, d, r).Effort), tt.want)
		})
	}
}

func TestFamilySwapIsDataOnly(t *testing.T) {
	check(t, "default family", value(selected(t, vecExplore).ModelFamily), model.FamilyHaiku)
	r := loadRules(t)
	rung := r.Ladder[model.ProfileP0]
	rung.ModelFamily = model.FamilyMAI
	r.Ladder[model.ProfileP0] = rung
	got := selectOrSkip(t, descriptorOf(t, vecExplore), r)
	check(t, "swapped family", value(got.ModelFamily), model.FamilyMAI)
}

// roleSummary is "family/effort" of one role.
func roleSummary(family model.Family, effort model.Effort) string {
	return string(family) + "/" + string(effort)
}

func TestReviewLoopShape(t *testing.T) {
	tests := []struct {
		name, from, implement string
	}{
		{"novel", vecLoopNovel, "opus/medium"},
		{"not novel", vecLoopNotNovel, "opus/low"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := selected(t, tt.from)
			check(t, "pattern", got.Pattern, model.PatternReviewLoop)
			check(t, "max_cycles", value(got.MaxCycles), 2)
			check(t, "closing_review", value(got.ClosingReview), true)
			check(t, "on_exhausted", value(got.OnExhausted), model.PatternHuman)
			coord := value(got.Coordinator)
			check(t, "coordinator", roleSummary(coord.ModelFamily, coord.Effort), "sonnet/medium")
			check(t, "persona", coord.Persona, "sub-coordinator")
			if len(got.Steps) != 3 {
				t.Fatalf("%d steps, want 3", len(got.Steps))
			}
			implement, review, fix := got.Steps[0], got.Steps[1], got.Steps[2]
			check(t, "implement", roleSummary(implement.ModelFamily, implement.Effort), tt.implement)
			check(t, "review", roleSummary(review.ModelFamily, review.Effort), "opus/high")
			check(t, "review agent", review.Agent, "reviewer")
			check(t, "fresh_context", value(review.FreshContext), true)
			check(t, "fix", roleSummary(fix.ModelFamily, fix.Effort), "sonnet/medium")
		})
	}
}

func TestReviewPolicy(t *testing.T) {
	got := selected(t, vecOrdinaryCertain)
	check(t, "summary", summary(got), "single/R4b/P3/sonnet/high")
	check(t, "requires_independent_review", got.RequiresIndependentReview, true)
	if got.ReviewPolicy == nil {
		t.Fatal("no review_policy")
	}
	policy := *got.ReviewPolicy
	check(t, "reviewer effort", policy.Reviewer.Effort, model.EffortHigh)
	check(t, "fix effort", policy.Fix.Effort, model.EffortMedium)
	check(t, "max_fix_rounds", policy.MaxFixRounds, 2)
	check(t, "on_unresolved", policy.OnUnresolved, model.PatternReviewLoop)
	if !strings.Contains(got.Rationale, "novelty=pattern_exists") {
		t.Errorf("rationale does not echo the inputs: %s", got.Rationale)
	}
}

func TestProfileOverrideKeepsLoopReview(t *testing.T) {
	for _, profile := range []model.Profile{model.ProfileP2, model.ProfileP4M} {
		t.Run(string(profile), func(t *testing.T) {
			got := selected(t, vecDebugNoRepro, override(model.UserOverride{Profile: profile}))
			check(t, "pattern", got.Pattern, model.PatternSingle)
			check(t, "profile", value(got.Profile), profile)
			check(t, "requires_independent_review", got.RequiresIndependentReview, true)
		})
	}
}

func TestCriticalDomainsComeFromRules(t *testing.T) {
	r := loadRules(t)
	r.CriticalDomains = []model.RiskDomain{model.RiskCrypto}
	check(t, "rule", selectOrSkip(t, descriptorOf(t, "S1a-critical-certain"), r).Rule, "R4b")
}

func TestUnitAndPRTarget(t *testing.T) {
	tests := []struct {
		vector string
		unit   model.Unit
		target string
	}{
		{"T46", model.UnitChildSession, "feature/example-integration"},
		{vecLoopNovel, model.UnitChildSession, "integration"},
		{"S14-review-no-risk", model.UnitTaskAgent, ""},
		{"S11-loop-exhausted", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.vector, func(t *testing.T) {
			got := selected(t, tt.vector)
			check(t, "unit", value(got.Unit), tt.unit)
			check(t, "pr_target", value(got.PRTarget), tt.target)
		})
	}
}

// at returns the nested object of doc reached by keys.
func at(doc map[string]any, keys ...string) map[string]any {
	for _, k := range keys {
		doc = doc[k].(map[string]any)
	}
	return doc
}

// TestBrokenPatternTemplates needs no engine: a rules file with a damaged pattern template is rejected on load.
func TestBrokenPatternTemplates(t *testing.T) {
	const (
		patterns  = "patterns"
		loop      = "review_loop"
		decompose = "decompose"
		implement = "implement"
		novelty   = "by_novelty"
		profile   = "coordinator_profile"
		unknown   = "PX"
	)
	set := func(key string, v any, path ...string) func(map[string]any) {
		return func(doc map[string]any) { at(doc, path...)[key] = v }
	}
	tests := map[string]func(map[string]any){
		"review null":          set("review", nil, patterns, loop),
		"review list":          set("review", []any{}, patterns, loop),
		"fix string":           set("fix", "x", patterns, loop),
		"implement list":       set(implement, []any{}, patterns, loop),
		"by_novelty null":      set(novelty, nil, patterns, loop, implement),
		"by_novelty list":      set(novelty, []any{}, patterns, loop, implement),
		"fix profile":          set("profile", unknown, patterns, loop, "fix"),
		"decompose null":       set(profile, nil, patterns, decompose),
		"decompose unknown":    set(profile, unknown, patterns, decompose),
		"decompose is missing": func(doc map[string]any) { delete(at(doc, patterns), decompose) },
	}
	data, err := os.ReadFile(rulesFixture)
	if err != nil {
		t.Fatal(err)
	}
	for name, damage := range tests {
		t.Run(name, func(t *testing.T) {
			var doc map[string]any
			if err := json.Unmarshal(data, &doc); err != nil {
				t.Fatal(err)
			}
			damage(doc)
			broken, err := json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			r := &rules.Rules{}
			if err := json.Unmarshal(broken, r); err == nil && r.Validate() == nil {
				t.Error("broken rules accepted")
			}
		})
	}
}

// TestBlockList ports the array input case: every D-B block decodes together and selects under one rules value.
func TestBlockList(t *testing.T) {
	var raw []json.RawMessage
	for _, v := range loadVectors(t) {
		if strings.HasPrefix(v.Name, "D-B") {
			raw = append(raw, v.Descriptor)
		}
	}
	data, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	descs, isList, err := model.DecodeDescriptors(data)
	if err != nil || !isList || len(descs) == 0 || len(descs) != len(raw) {
		t.Fatalf("decoded %d of %d blocks, list %v: %v", len(descs), len(raw), isList, err)
	}
	r := loadRules(t)
	for _, d := range descs {
		check(t, "id", selectOrSkip(t, d, r).ID, d.ID)
	}
}
