package render

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

const goldenDir = "../../testdata/golden"

func readFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(goldenDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// loadEntries pairs the descriptors of blocks-<set>.json with the Python selector's responses to them.
func loadEntries(t *testing.T, set string) ([]Entry, []model.Response) {
	t.Helper()
	descs, _, err := model.DecodeDescriptors(readFile(t, "blocks-"+set+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var responses []model.Response
	if err := json.Unmarshal(readFile(t, "responses-"+set+".json"), &responses); err != nil {
		t.Fatal(err)
	}
	if len(descs) != len(responses) {
		t.Fatalf("%d descriptors, %d responses", len(descs), len(responses))
	}
	entries := make([]Entry, len(descs))
	for i := range descs {
		entries[i] = Entry{Descriptor: descs[i], Response: responses[i]}
	}
	return entries, responses
}

func assertGolden(t *testing.T, name, got string) {
	t.Helper()
	// The goldens carry the newline the CLI prints after the rendered text.
	want := string(readFile(t, name))
	if got+"\n" == want {
		return
	}
	gotLines, wantLines := strings.Split(got+"\n", "\n"), strings.Split(want, "\n")
	for i, line := range gotLines {
		if i >= len(wantLines) || line != wantLines[i] {
			t.Fatalf("%s differs at line %d: got %q", name, i+1, line)
		}
	}
	t.Fatalf("%s: output is shorter than the golden", name)
}

func TestGolden(t *testing.T) {
	// "example" covers a whole plan; "edge" covers escaping, non-ASCII text, unset values and an empty section.
	for _, set := range []string{"example", "edge"} {
		t.Run(set, func(t *testing.T) {
			entries, responses := loadEntries(t, set)
			plan, err := BuildPlan(entries)
			if err != nil {
				t.Fatal(err)
			}
			data, err := plan.JSON()
			if err != nil {
				t.Fatal(err)
			}
			assertGolden(t, "table-"+set+".md", Table(responses))
			assertGolden(t, "plan-"+set+".md", plan.Markdown())
			assertGolden(t, "plan-"+set+".json", string(data))
		})
	}
}

func TestEmptyInput(t *testing.T) {
	plan, err := BuildPlan(nil)
	if err != nil {
		t.Fatal(err)
	}
	data, err := plan.JSON()
	if err != nil {
		t.Fatal(err)
	}
	if want := "{\n  \"blocks\": [],\n  \"sections\": []\n}"; string(data) != want {
		t.Errorf("JSON = %q, want %q", data, want)
	}
	if got := plan.Markdown(); strings.Contains(got, "Level 2") {
		t.Errorf("unexpected sections in %q", got)
	}
	if got := Table(nil); strings.Count(got, "\n") != 1 {
		t.Errorf("Table(nil) = %q, want the header only", got)
	}
}

func TestBuildPlanRejectsIncompleteLoop(t *testing.T) {
	complete := func() model.Response {
		return model.Response{
			ID: "B1", Pattern: model.PatternReviewLoop, Coordinator: &model.Coordinator{},
			Steps: []model.Step{{Step: model.StepReview}}, MaxCycles: model.Ptr(1),
			ClosingReview: model.Ptr(false), OnExhausted: model.Ptr(model.PatternHuman),
		}
	}
	tests := []struct {
		name   string
		mutate func(*model.Response)
		wantOK bool
	}{
		{"complete", func(*model.Response) {}, true},
		{"no coordinator", func(r *model.Response) { r.Coordinator = nil }, false},
		{"no max cycles", func(r *model.Response) { r.MaxCycles = nil }, false},
		{"no closing review", func(r *model.Response) { r.ClosingReview = nil }, false},
		{"no exhausted pattern", func(r *model.Response) { r.OnExhausted = nil }, false},
		{"no review step", func(r *model.Response) { r.Steps = []model.Step{{Step: model.StepFix}} }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := complete()
			tt.mutate(&resp)
			_, err := BuildPlan([]Entry{{Response: resp}})
			if tt.wantOK != (err == nil) || (err != nil && !errors.Is(err, errIncompleteLoop)) {
				t.Errorf("BuildPlan error = %v, wantOK %v", err, tt.wantOK)
			}
		})
	}
}

func TestChildrenOf(t *testing.T) {
	entry := func(id, parent string) Entry {
		return Entry{Descriptor: model.Descriptor{Parent: parent}, Response: model.Response{ID: id}}
	}
	entries := []Entry{entry("top", ""), entry("kid", "P"), entry("other", "Q")}
	tests := []struct {
		name, parent string
		want         []string
	}{
		{"matching parent", "P", []string{"kid"}},
		{"no children", "R", nil},
		{"empty id collects no parentless block", "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, c := range childrenOf(tt.parent, entries) {
				got = append(got, c.ID)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("childrenOf(%q) = %v, want %v", tt.parent, got, tt.want)
			}
		})
	}
}

func TestStepRepeats(t *testing.T) {
	tests := []struct {
		kind    model.StepKind
		closing bool
		want    string
	}{
		{model.StepImplement, true, "once"},
		{model.StepReview, true, "≤ 3"},
		{model.StepReview, false, "≤ 2"},
		{model.StepFix, true, "≤ 2"},
	}
	for _, tt := range tests {
		if got := stepRepeats(tt.kind, 2, tt.closing); got != tt.want {
			t.Errorf("stepRepeats(%s, 2, %v) = %q, want %q", tt.kind, tt.closing, got, tt.want)
		}
	}
}

func TestUnsetValues(t *testing.T) {
	if got := orDash((*model.Unit)(nil)); got != dash {
		t.Errorf("orDash(nil) = %q", got)
	}
	if got := modelEffort(nil, nil); got != nil {
		t.Errorf("modelEffort(nil) = %q", *got)
	}
	if got := capitalise(""); got != "" {
		t.Errorf("capitalise(\"\") = %q", got)
	}
	if in, out := stepIO(""); in != dash || out != dash {
		t.Errorf("stepIO(unknown) = %q, %q", in, out)
	}
}

func TestRawLineSeparators(t *testing.T) {
	const escaped = "\\u2028"
	line, paragraph := string(rune(0x2028)), string(rune(0x2029))
	tests := []struct{ in, want string }{
		{`plain`, `plain`},
		{"a" + escaped + "b\\u2029", "a" + line + "b" + paragraph},
		{"\\" + escaped, "\\" + escaped},
		{"\\\\" + escaped, "\\\\" + line},
		{`\n\"\u0001`, `\n\"\u0001`},
	}
	for _, tt := range tests {
		if got := string(rawLineSeparators([]byte(tt.in))); got != tt.want {
			t.Errorf("rawLineSeparators(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
