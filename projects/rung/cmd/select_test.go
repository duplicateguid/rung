package cmd

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

type vector struct {
	Name       string          `json:"name"`
	Descriptor json.RawMessage `json:"descriptor"`
}

func TestSelectVectors(t *testing.T) {
	sandbox(t)
	vectors := decode[[]vector](t, read(t, filepath.Join(testdataDir, "vectors.json")))
	descs := make([]json.RawMessage, len(vectors))
	for i, v := range vectors {
		descs[i] = v.Descriptor
	}
	blocks, err := json.Marshal(descs)
	if err != nil {
		t.Fatal(err)
	}
	// The full responses of the Python selector, in vector order.
	want := decode[[]map[string]any](t, read(t, filepath.Join(testdataDir, "responses.json")))
	got := runCLI("", "select", "--file", writeTemp(t, "blocks.json", string(blocks)))
	assertResult(t, got, 0)
	responses := decode[[]map[string]any](t, got.out)
	if len(responses) != len(vectors) {
		t.Fatalf("%d responses, want %d", len(responses), len(vectors))
	}
	for i, v := range vectors {
		if !reflect.DeepEqual(responses[i], want[i]) {
			t.Errorf("%s: response = %v, want %v", v.Name, responses[i], want[i])
		}
	}
}

func TestSelectOutput(t *testing.T) {
	sandbox(t)
	one := runCLI(exploreBlock, "select")
	assertResult(t, one, 0)
	if !strings.HasPrefix(one.out, "{\n  \"id\": \"X1\"") || !strings.HasSuffix(one.out, "}\n") {
		t.Errorf("single response = %q", one.out)
	}
	if got := runCLI(exploreBlock, "select", "--json"); got.out != one.out {
		t.Errorf("--json changed the output: %q", got.out)
	}
	list := runCLI("["+exploreBlock+"]", "select")
	if !strings.HasPrefix(list.out, "[\n  {") {
		t.Errorf("list response = %q", list.out)
	}
	fields := runCLI(exploreBlock, "select", "--fields", "rule,profile")
	if want := `{"rule":"R3.5","profile":"P0"}` + "\n"; fields.out != want {
		t.Errorf("--fields = %q, want %q", fields.out, want)
	}
	listFields := runCLI("["+exploreBlock+"]", "select", "--fields", "id")
	if want := `[{"id":"X1"}]` + "\n"; listFields.out != want {
		t.Errorf("--fields on a list = %q, want %q", listFields.out, want)
	}
	assertResult(t, runCLI(exploreBlock, "select", "--fields", "nope"), 2, "unknown field")
}

// edit returns exploreBlock with the given keys changed; a nil value drops the key.
func edit(t *testing.T, changes map[string]any) string {
	t.Helper()
	d := decode[map[string]any](t, exploreBlock)
	for k, v := range changes {
		if v == nil {
			delete(d, k)
			continue
		}
		d[k] = v
	}
	data, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestSelectInvalidInput(t *testing.T) {
	sandbox(t)
	offLadder := edit(t, map[string]any{"user_override": map[string]any{"profile": "P1"}})
	// The default rules without the P1 profile.
	short := writeTemp(t, "rules.yaml", strings.NewReplacer(
		"[P0, P1, P2L,", "[P0, P2L,",
		"  P1: {name: Mechanical, model_family: mai, effort: low, escalates_to: P2L}\n", "",
		"[P1, P2L, P2]", "[P2L, P2]",
		"profile: P1}", "profile: P2L}",
	).Replace(string(rules.DefaultYAML())))
	tests := []struct {
		name  string
		stdin string
		args  []string
		want  string
	}{
		{name: "bad JSON", stdin: "{not json", want: "$"},
		{name: "missing field", stdin: edit(t, map[string]any{"verifier": nil}), want: "verifier"},
		{name: "bad enum", stdin: edit(t, map[string]any{"work_kind": "nope"}), want: "work_kind"},
		{name: "string for number", stdin: edit(t, map[string]any{"depth": "0"}), want: "depth"},
		{name: "number for bool", stdin: edit(t, map[string]any{"writes_code": 1}), want: "writes_code"},
		{name: "zero seams", stdin: edit(t, map[string]any{"independent_seams": 0}), want: "independent_seams"},
		{name: "unknown override key", stdin: edit(t, map[string]any{"user_override": map[string]any{"x": 1}}), want: "x"},
		{
			name:  "repeated risk domain",
			stdin: edit(t, map[string]any{"risk_domains": []string{"auth", "auth"}}), want: "risk_domains",
		},
		{name: "branch not a string", stdin: edit(t, map[string]any{"integration_branch": 3}), want: "integration_branch"},
		{name: "second item", stdin: "[" + exploreBlock + ",{}]", want: "$[1]"},
		{name: "missing file", args: []string{"--file", "nope.json"}, want: "read the descriptors"},
		{
			name: "file is not an array",
			args: []string{"--file", writeTemp(t, "one.json", exploreBlock)}, want: "--file must be a JSON array",
		},
		{name: "missing rules", stdin: exploreBlock, args: []string{"--rules", "nope.yaml"}, want: "read rules"},
		{
			name: "invalid rules", stdin: exploreBlock,
			args: []string{"--rules", writeTemp(t, "bad.yaml", "nope: 1\n")}, want: "nope",
		},
		{
			name:  "override off the ladder in a list",
			stdin: "[" + exploreBlock + "," + offLadder + "]",
			args:  []string{"--rules", short}, want: "$[1].user_override.profile",
		},
		{
			name: "override off the ladder", stdin: offLadder, args: []string{"--rules", short},
			want: "$.user_override.profile",
		},
		{
			name: "no rule matches", stdin: exploreBlock,
			args: []string{"--rules", writeTemp(t, "none.yaml", noMatchRules)}, want: "catch-all",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertResult(t, runCLI(tt.stdin, append([]string{"select"}, tt.args...)...), 2, tt.want)
		})
	}
}

// noMatchRules keeps the rules the override section names, none of which matches exploreBlock.
const noMatchRules = `override: {rule: U0, profile_note: "{profile}", single_skips: [R1], decompose_rule: R1,
  decompose_why: w}
rules:
  - id: R1
    when: {field: work_kind, op: eq, value: plan}
    then: {pattern: decompose}
    why: w
`

func TestSelectUserConfig(t *testing.T) {
	home := sandbox(t)
	config := filepath.Join(home, ".config", "rung", "config.yaml")
	writeAt(t, config, "loop_cap: 7\n")
	got := runCLI(exploreBlock, "select", "--fields", "loop_cap")
	if want := `{"loop_cap":7}` + "\n"; got.out != want {
		t.Errorf("user config: %q, want %q (%s)", got.out, want, got.errOut)
	}
	// An explicit rules file replaces the user config.
	got = runCLI(exploreBlock, "select", "--fields", "loop_cap", "--rules", writeTemp(t, "r.yaml", "loop_cap: 3\n"))
	if want := `{"loop_cap":3}` + "\n"; got.out != want {
		t.Errorf("--rules: %q, want %q", got.out, want)
	}
	writeAt(t, config, "loop_cap: nope\n")
	assertResult(t, runCLI(exploreBlock, "select"), 2, config)
}

func TestTable(t *testing.T) {
	sandbox(t)
	for _, set := range []string{"example", "edge"} {
		t.Run(set, func(t *testing.T) {
			got := runCLI("", "table", "--file", filepath.Join(goldenDir, "blocks-"+set+".json"))
			assertResult(t, got, 0)
			if want := read(t, filepath.Join(goldenDir, "table-"+set+".md")); got.out != want {
				t.Errorf("table = %q, want %q", got.out, want)
			}
		})
	}
	file := writeTemp(t, "blocks.json", "["+exploreBlock+"]")
	asJSON := runCLI("", "table", "--file", file, "--json")
	if rows := decode[[]map[string]any](t, asJSON.out); len(rows) != 1 || rows[0]["rule"] != "R3.5" {
		t.Errorf("--json = %q", asJSON.out)
	}
	plain := runCLI("", "table", "--file", file, "--fields", "id,profile")
	if want := "ID  PROFILE\nX1  P0\n"; plain.out != want {
		t.Errorf("--fields = %q, want %q", plain.out, want)
	}
	projected := runCLI("", "table", "--file", file, "--fields", "id", "--json")
	if want := `[{"id":"X1"}]` + "\n"; projected.out != want {
		t.Errorf("--fields --json = %q, want %q", projected.out, want)
	}
	assertResult(t, runCLI("", "table"), 2, `"file" not set`)
	asFormat := runCLI("", "table", "--file", file, "--format", "json")
	if asFormat.out != asJSON.out {
		t.Errorf("--format json = %q, want %q", asFormat.out, asJSON.out)
	}
	assertResult(t, runCLI("", "table", "--file", file, "--format", "markdown", "--json"), 2, "conflicts")
	assertResult(t, runCLI("", "table", "--file", file, "--format", "yaml"), 2, "must be one of auto, markdown, json")
	assertResult(t, runCLI("", "table", "--file", "nope.json"), 2, "read the descriptors")
}

func TestPlan(t *testing.T) {
	sandbox(t)
	for _, set := range []string{"example", "edge"} {
		blocks := filepath.Join(goldenDir, "blocks-"+set+".json")
		for name, args := range map[string][]string{
			"plan-" + set + ".md":   nil,
			"plan-" + set + ".json": {"--format", "json"},
		} {
			t.Run(name, func(t *testing.T) {
				got := runCLI("", append([]string{"plan", "--file", blocks}, args...)...)
				assertResult(t, got, 0)
				if want := read(t, filepath.Join(goldenDir, name)); got.out != want {
					t.Errorf("plan = %q, want %q", got.out, want)
				}
			})
		}
	}
	file := filepath.Join(goldenDir, "blocks-example.json")
	if got := runCLI("", "plan", "--file", file, "--json"); got.out != read(t, filepath.Join(goldenDir, "plan-example.json")) {
		t.Errorf("--json = %q", got.out)
	}
	fields := runCLI("", "plan", "--file", file, "--fields", "sections")
	if !strings.HasPrefix(fields.out, `{"sections":[`) {
		t.Errorf("--fields = %q", fields.out)
	}
	assertResult(t, runCLI("", "plan"), 2, `"file" not set`)
	assertResult(t, runCLI("", "plan", "--file", file, "--format", "markdown", "--json"), 2, "conflicts")
	assertResult(t, runCLI("", "plan", "--file", "nope.json"), 2, "read the descriptors")
}
