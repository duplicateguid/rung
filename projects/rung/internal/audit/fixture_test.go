package audit

import (
	"encoding/json"
	"errors"
	"maps"
	"testing"
	"time"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

// Synthetic fixture values.
const (
	fxCoord   = "coord-0000-aaaa"
	fxSonnet  = "claude-sonnet-5.5"
	fxOpus    = "claude-opus-5.5"
	fxHaiku   = "claude-haiku-5.5"
	fxFlash   = "mai-code-1.1-flash"
	fxCode2   = "mai-code-2"
	fxGPT     = "gpt-5.5"
	fxLow     = "low"
	fxMedium  = "medium"
	fxHigh    = "high"
	fxB1      = "B1-std"
	fxB2      = "B2-mech"
	fxB3      = "B3-probe"
	fxB4      = "B4-r4b"
	fxB5      = "B5-loop"
	fxRFix    = "R1-review-fixes"
	fxPRRef   = "o/r#42"
	fxPRNum   = 42
	fxMillion = 1_000_000
)

var errFixture = errors.New("fixture failure")

// fxBase is a plain implementation descriptor; fxBlock overrides its fields.
var fxBase = map[string]any{
	"work_kind": "implement", "writes_code": true, "verifier": "unit_tests", "spec_precision": "clear",
	"novelty": "adapt_pattern", "risk_domains": []string{}, "independent_seams": 1, "est_context_tokens": 40000,
	"depth": 0, "attempt": 0,
}

func fxBlock(id string, over map[string]any) map[string]any {
	d := maps.Clone(fxBase)
	maps.Copy(d, over)
	d["id"] = id
	return d
}

var fxPlan = []map[string]any{
	fxBlock(fxB1, nil),
	fxBlock(fxB2, map[string]any{"work_kind": "mechanical_edit", "needs_code_understanding": false,
		"verifier": "lint_build", "spec_precision": "exact", "novelty": "pattern_exists"}),
	fxBlock(fxB3, map[string]any{"work_kind": "explore", "writes_code": false, "verifier": "human_read"}),
	fxBlock(fxB4, map[string]any{"risk_domains": []string{"billing"}, "verifier": "integration_tests",
		"spec_precision": "exact", "novelty": "pattern_exists"}),
	fxBlock(fxB5, map[string]any{"risk_domains": []string{"auth"}}),
}

// fxDescs decodes descriptors through the blocks-file decoder.
func fxDescs(t *testing.T, blocks ...map[string]any) []model.Descriptor {
	t.Helper()
	data, err := json.Marshal(blocks)
	if err != nil {
		t.Fatal(err)
	}
	descs, err := ParseBlocks(data)
	if err != nil {
		t.Fatal(err)
	}
	return descs
}

func fxRules(t *testing.T) *rules.Rules {
	t.Helper()
	r, err := rules.Load("")
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// fakeReader serves fixed spawns and usage. Usage is keyed by the spawn's session id.
type fakeReader struct {
	spawns      []SpawnRecord
	skipped     []string
	usage       map[string][]UsageRecord
	coordUsage  []UsageRecord
	spawnsErr   error
	usageErr    error
	coordErr    error
	usageCalled int
}

func (f *fakeReader) Coordinator(id string) (Coordinator, error) { return Coordinator{ID: id}, nil }

func (f *fakeReader) Spawns(Coordinator) ([]SpawnRecord, []string, error) {
	return f.spawns, f.skipped, f.spawnsErr
}

func (f *fakeReader) Usage(s SpawnRecord) ([]UsageRecord, UsageOrigin, error) {
	f.usageCalled++
	if f.usageErr != nil {
		return nil, "", f.usageErr
	}
	if records := f.usage[s.SessionID]; len(records) > 0 {
		return records, UsageFromEvents, nil
	}
	if s.ExecutionLocation == model.LocationCloud {
		return nil, UsageCloud, nil
	}
	return nil, UsageMissing, nil
}

func (f *fakeReader) CoordinatorUsage(string) ([]UsageRecord, UsageOrigin, error) {
	if f.coordErr != nil {
		return nil, "", f.coordErr
	}
	if len(f.coordUsage) == 0 {
		return nil, UsageMissing, nil
	}
	return f.coordUsage, UsageFromEvents, nil
}

func (f *fakeReader) addUsage(sessionID string, records ...UsageRecord) {
	if f.usage == nil {
		f.usage = map[string][]UsageRecord{}
	}
	f.usage[sessionID] = append(f.usage[sessionID], records...)
}

// fxCalls is n calls of one model and effort with one million input tokens each.
func fxCalls(n int, modelID, effort string) []UsageRecord {
	out := make([]UsageRecord, n)
	for i := range out {
		out[i] = UsageRecord{Model: modelID, Effort: effort, InputTokens: fxMillion}
	}
	return out
}

// fxChild is a child session spawned with an explicit model and effort.
func fxChild(sessionID, block string) SpawnRecord {
	return SpawnRecord{
		Kind: KindCreateSession, SessionID: sessionID, ToolCallID: "call-" + sessionID, BlockID: block,
		BlockSource: BlockFromKickoff, ModelPassed: fxSonnet, EffortPassed: fxMedium, Discovery: DiscoveredEvents,
		ParentSessionID: fxCoord, PromptExcerpt: "Block " + block + "\n\nbody",
	}
}

// fxHeuristic is a child found heuristically: no call, so no call findings.
func fxHeuristic(sessionID, block string) SpawnRecord {
	s := fxChild(sessionID, block)
	s.Kind, s.Discovery, s.ModelPassed, s.EffortPassed, s.ToolCallID = KindSession, DiscoveredHeuristic, "", "", ""
	return s
}

// fxTask is an in-process task agent whose usage is keyed by its call id.
func fxTask(callID, block string, source BlockSource) SpawnRecord {
	return SpawnRecord{
		Kind: KindTask, SessionID: callID, ToolCallID: callID, BlockID: block, BlockSource: source,
		ModelPassed: fxHaiku, EffortPassed: fxLow, Discovery: DiscoveredEvents, ParentSessionID: fxCoord,
	}
}

func fxAt(text string) time.Time {
	t, err := time.Parse(time.RFC3339, text)
	if err != nil {
		panic(err)
	}
	return t
}

// fxReport builds a report and fails the test on error.
func fxReport(t *testing.T, reader Reader, blocks []model.Descriptor, mutate ...func(*Input)) *Report {
	t.Helper()
	in := Input{Reader: reader, Coordinator: Coordinator{ID: fxCoord}, Blocks: blocks, Rules: fxRules(t)}
	for _, m := range mutate {
		m(&in)
	}
	rep, err := BuildReport(in)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func blockByID(t *testing.T, rep *Report, id string) BlockEntry {
	t.Helper()
	for _, e := range rep.Blocks {
		if e.ID == id {
			return e
		}
	}
	t.Fatalf("no block %s", id)
	return BlockEntry{}
}

func roleTally(rep *Report, role string) Tally {
	for _, r := range rep.Totals.ByRole {
		if r.Role == role {
			return r.Tally
		}
	}
	return Tally{}
}
