package render

import (
	"errors"
	"fmt"
	"strings"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

// Entry is one block of a plan: its descriptor and the selection made for it.
type Entry struct {
	Descriptor model.Descriptor
	Response   model.Response
}

// Plan is the hierarchical plan: every block, and a section for each block run by a sub-coordinator. The JSON field
// names and order match the Python selector's.
type Plan struct {
	Blocks   []Block   `json:"blocks"`
	Sections []Section `json:"sections"`
}

// Block is one row of the work-block table. Title, Unit, Location, RunsAs and Section are null when unset.
type Block struct {
	ID       string          `json:"id"`
	Title    *string         `json:"title"`
	Unit     *model.Unit     `json:"unit"`
	Location *model.Location `json:"location"`
	Pattern  model.Pattern   `json:"pattern"`
	RunsAs   *string         `json:"runs_as"`
	Rule     string          `json:"rule"`
	PRTarget string          `json:"pr_target"`
	Deps     []string        `json:"deps"`
	Section  *string         `json:"section"`
}

// Section describes one sub-coordinator. Kind is review_loop, which has Steps, or decompose, which has Children.
type Section struct {
	ID       string        `json:"id"`
	Kind     model.Pattern `json:"kind"`
	Title    *string       `json:"title"`
	Spec     [][2]string   `json:"spec"`
	Steps    []Step        `json:"steps,omitzero"`
	Children []Child       `json:"children,omitzero"`
}

// Step is one row of a review loop's step table.
type Step struct {
	N           int    `json:"n"`
	Step        string `json:"step"`
	Unit        string `json:"unit"`
	ModelEffort string `json:"model_effort"`
	Input       string `json:"input"`
	Output      string `json:"output"`
	Repeats     string `json:"repeats"`
}

// Child is one row of a decompose section's table.
type Child struct {
	ID       string          `json:"id"`
	Title    *string         `json:"title"`
	Unit     *model.Unit     `json:"unit"`
	Location *model.Location `json:"location"`
	Pattern  model.Pattern   `json:"pattern"`
	RunsAs   *string         `json:"runs_as"`
	Rule     string          `json:"rule"`
	PRTarget string          `json:"pr_target"`
}

const (
	// subCoordinator runs a decompose block; coordinatorPersona is the persona it takes.
	subCoordinator     = "sub-coordinator"
	coordinatorPersona = "coordinator"

	specPersona = "Persona"
	specBranch  = "Branch"
	specExit    = "Exit"
	specRisk    = "Risk domains"

	runsAsFormat = "%s %s, see §%s"
	stepFindings = "findings"
	onceRepeat   = "once"
	novelSuffix  = " (novel block)"
	fromBranch   = "`, from the integration branch"
	codeQuote    = "`"
	atMostPrefix = "≤ "
)

// errIncompleteLoop reports a review_loop response without the fields the engine always sets for one.
var errIncompleteLoop = errors.New("render: incomplete review_loop response")

// BuildPlan assembles the plan from the entries in plan order. The children of a decompose block are the entries
// whose parent is its id.
func BuildPlan(entries []Entry) (Plan, error) {
	plan := Plan{Blocks: make([]Block, 0, len(entries)), Sections: []Section{}}
	for _, e := range entries {
		if e.Response.Pattern == model.PatternReviewLoop && !completeLoop(e.Response) {
			return Plan{}, fmt.Errorf("%w: block %q", errIncompleteLoop, e.Response.ID)
		}
		plan.Blocks = append(plan.Blocks, blockEntry(e))
		switch e.Response.Pattern {
		case model.PatternReviewLoop:
			plan.Sections = append(plan.Sections, loopSection(e))
		case model.PatternDecompose:
			plan.Sections = append(plan.Sections, decomposeSection(e, childrenOf(e.Response.ID, entries)))
		case model.PatternSingle, model.PatternRefineSpec, model.PatternHuman:
		}
	}
	return plan, nil
}

func completeLoop(r model.Response) bool {
	if r.Coordinator == nil || r.MaxCycles == nil || r.ClosingReview == nil || r.OnExhausted == nil {
		return false
	}
	_, ok := reviewStep(r.Steps)
	return ok
}

func reviewStep(steps []model.Step) (model.Step, bool) {
	for _, s := range steps {
		if s.Step == model.StepReview {
			return s, true
		}
	}
	return model.Step{}, false
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func runsAs(r model.Response) *string {
	switch r.Pattern {
	case model.PatternReviewLoop:
		c := r.Coordinator
		return model.Ptr(fmt.Sprintf(runsAsFormat, c.Persona, orDash(modelEffort(&c.ModelFamily, &c.Effort)), r.ID))
	case model.PatternDecompose:
		return model.Ptr(fmt.Sprintf(runsAsFormat, subCoordinator, orDash(blockModel(r)), r.ID))
	case model.PatternSingle, model.PatternRefineSpec, model.PatternHuman:
	}
	return blockModel(r)
}

// blockModel is the block's own "family / effort", noting the family a target mapped it from.
func blockModel(r model.Response) *string {
	pair := modelEffort(r.ModelFamily, r.Effort)
	if pair == nil {
		return nil
	}
	return model.Ptr(*pair + fromFamily(r.SelectedFamily))
}

func blockEntry(e Entry) Block {
	d, r := e.Descriptor, e.Response
	var section *string
	if r.Pattern == model.PatternReviewLoop || r.Pattern == model.PatternDecompose {
		section = &r.ID
	}
	return Block{
		ID: r.ID, Title: optional(d.Title), Unit: r.Unit, Location: r.ExecutionLocation, Pattern: r.Pattern,
		RunsAs: runsAs(r), Rule: r.Rule, PRTarget: prTarget(r), Deps: append([]string{}, d.DependsOn...),
		Section: section,
	}
}

func childrenOf(parent string, entries []Entry) []Child {
	children := []Child{}
	for _, e := range entries {
		// An empty Parent means no parent, even for a block whose id is empty.
		if e.Descriptor.Parent == "" || e.Descriptor.Parent != parent {
			continue
		}
		b := blockEntry(e)
		children = append(children, Child{
			ID: b.ID, Title: b.Title, Unit: b.Unit, Location: b.Location, Pattern: b.Pattern,
			RunsAs: b.RunsAs, Rule: b.Rule, PRTarget: b.PRTarget,
		})
	}
	return children
}

// branchSpec is the Branch row: the descriptor's branch, or one named after the block id.
func branchSpec(d model.Descriptor, id string) string {
	branch := d.Branch
	if branch == "" {
		branch = strings.ToLower(id)
	}
	return codeQuote + branch + fromBranch
}

func riskSpec(d model.Descriptor) string {
	if len(d.RiskDomains) == 0 {
		return dash
	}
	return strings.Join(model.EnumStrings(d.RiskDomains), listSep)
}

// commonSpec holds the rows every section starts with.
func commonSpec(e Entry, persona, modelAndEffort string) [][2]string {
	return [][2]string{
		{specPersona, codeQuote + persona + codeQuote},
		{colModel, modelAndEffort},
		{specBranch, branchSpec(e.Descriptor, e.Response.ID)},
		{colPRTarget, codeQuote + prTarget(e.Response) + codeQuote},
	}
}

func loopSection(e Entry) Section {
	d, r := e.Descriptor, e.Response
	c := r.Coordinator
	pattern := fmt.Sprintf("%s, max %d fix cycles", model.PatternReviewLoop, *r.MaxCycles)
	if *r.ClosingReview {
		pattern += " plus closing review"
	}
	spec := append(commonSpec(e, c.Persona, orDash(modelEffort(&c.ModelFamily, &c.Effort))),
		[2]string{colPattern, pattern},
		[2]string{specExit, exitText(r)},
		[2]string{specRisk, riskSpec(d)})
	steps := make([]Step, len(r.Steps))
	for i, s := range r.Steps {
		steps[i] = stepEntry(i+1, s, e)
	}
	return Section{ID: r.ID, Kind: model.PatternReviewLoop, Title: optional(d.Title), Spec: spec, Steps: steps}
}

func decomposeSection(e Entry, children []Child) Section {
	d, r := e.Descriptor, e.Response
	spec := append(commonSpec(e, coordinatorPersona, orDash(blockModel(r))),
		[2]string{colPattern, string(model.PatternDecompose) + ", one descriptor per child at depth 1"},
		[2]string{specRisk, riskSpec(d)})
	return Section{ID: r.ID, Kind: model.PatternDecompose, Title: optional(d.Title), Spec: spec, Children: children}
}

func exitText(r model.Response) string {
	reviewer, _ := reviewStep(r.Steps)
	return fmt.Sprintf("accepted by %s (%s) → open PR. Exhausted → report open findings to parent → %s.",
		capitalise(string(reviewer.ModelFamily)), reviewer.Effort, *r.OnExhausted)
}

// capitalise upper-cases the first letter of an ASCII word.
func capitalise(word string) string {
	if word == "" {
		return word
	}
	return strings.ToUpper(word[:1]) + word[1:]
}

// stepIO is what a step reads and writes.
func stepIO(kind model.StepKind) (input, output string) {
	switch kind {
	case model.StepImplement:
		return "brief", "commits"
	case model.StepReview:
		return "diff + brief", stepFindings
	case model.StepFix:
		return stepFindings, "fixups"
	}
	return dash, dash
}

func stepRepeats(kind model.StepKind, cycles int, closingReview bool) string {
	switch kind {
	case model.StepImplement:
		return onceRepeat
	case model.StepReview:
		if closingReview {
			cycles++
		}
	case model.StepFix:
	}
	return fmt.Sprintf("%s%d", atMostPrefix, cycles)
}

func stepEntry(n int, s model.Step, e Entry) Step {
	label := orDash(modelEffort(&s.ModelFamily, &s.Effort))
	if s.Step == model.StepImplement && e.Descriptor.Novelty == model.NoveltyNovel {
		label += novelSuffix
	}
	unit := string(s.Unit)
	if s.Agent != "" {
		unit += " (" + codeQuote + s.Agent + codeQuote + ")"
	}
	input, output := stepIO(s.Step)
	return Step{
		N: n, Step: capitalise(string(s.Step)), Unit: unit, ModelEffort: label, Input: input, Output: output,
		Repeats: stepRepeats(s.Step, *e.Response.MaxCycles, *e.Response.ClosingReview),
	}
}
