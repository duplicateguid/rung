package audit

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

func TestSpawnKindUnit(t *testing.T) {
	for _, k := range spawnKinds {
		want := model.UnitChildSession
		if k == KindTask || k == KindAgent {
			want = model.UnitTaskAgent
		}
		if got := (SpawnRecord{Kind: k}).Unit(); got != want {
			t.Errorf("%s.Unit() = %s, want %s", k, got, want)
		}
	}
	if SpawnKind("bogus").Unit() != model.UnitChildSession {
		t.Fatal("unknown kind is not a child session")
	}
}

func TestEnumsValid(t *testing.T) {
	tests := []struct {
		name   string
		values []string
		valid  func(string) bool
	}{
		{"Source", Source("").EnumValues(), func(s string) bool { return Source(s).Valid() }},
		{"SpawnKind", SpawnKind("").EnumValues(), func(s string) bool { return SpawnKind(s).Valid() }},
		{"BlockSource", BlockSource("").EnumValues(), func(s string) bool { return BlockSource(s).Valid() }},
		{"Discovery", Discovery("").EnumValues(), func(s string) bool { return Discovery(s).Valid() }},
		{"Verdict", Verdict("").EnumValues(), func(s string) bool { return Verdict(s).Valid() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if len(tt.values) == 0 {
				t.Fatal("no values")
			}
			for _, v := range tt.values {
				if !tt.valid(v) {
					t.Errorf("%q not valid", v)
				}
			}
			if tt.valid("bogus") {
				t.Error("bogus is valid")
			}
		})
	}
}

func TestCallFindings(t *testing.T) {
	tests := []struct {
		model, effort string
		want          []SpawnFinding
	}{
		{"claude-opus", "high", nil},
		{"", "high", []SpawnFinding{FindingModelNotPassed}},
		{"claude-opus", "", []SpawnFinding{FindingEffortNotPassed}},
		{"", "", []SpawnFinding{FindingModelNotPassed, FindingEffortNotPassed}},
	}
	for _, tt := range tests {
		got := SpawnRecord{ModelPassed: tt.model, EffortPassed: tt.effort}.CallFindings()
		if !slices.Equal(got, tt.want) {
			t.Errorf("CallFindings(%q, %q) = %v, want %v", tt.model, tt.effort, got, tt.want)
		}
	}
	if !(SpawnRecord{BlockSource: BlockFromLegacy}).LegacyFormat() || (SpawnRecord{}).LegacyFormat() {
		t.Fatal("LegacyFormat")
	}
}

func TestUsageRecordHelpers(t *testing.T) {
	u := UsageRecord{}
	if u.EffortRecorded() || u.Billed() {
		t.Fatal("empty record reports effort or billing")
	}
	u.Effort, u.BilledUSD = "high", model.Ptr(0.25)
	if !u.EffortRecorded() || !u.Billed() {
		t.Fatal("recorded effort or billing not reported")
	}
}

func TestClassify(t *testing.T) {
	expected := []Pair{{Family: "opus", Effort: "high"}, {Family: "sonnet", Effort: "medium"}}
	tests := []struct {
		used Pair
		want Verdict
	}{
		{Pair{"opus", "high"}, VerdictOK},
		{Pair{"opus", "low"}, VerdictMismatch},
		{Pair{"opus", ""}, VerdictEffortNotRecorded},
		{Pair{"haiku", ""}, VerdictMismatch},
		{Pair{"haiku", "low"}, VerdictMismatch},
	}
	for _, tt := range tests {
		if got := Classify(tt.used, expected); got != tt.want {
			t.Errorf("Classify(%+v) = %s, want %s", tt.used, got, tt.want)
		}
	}
}

func TestRecordJSONOmitsUnset(t *testing.T) {
	out, err := json.Marshal(SpawnRecord{Source: SourceClaude, Kind: KindAgent,
		ExecutionLocation: model.LocationLocal, Discovery: DiscoveredEvents})
	if err != nil {
		t.Fatal(err)
	}
	for _, absent := range []string{"created_at", "model_passed", "effort_passed", "findings"} {
		if strings.Contains(string(out), absent) {
			t.Errorf("%s present in %s", absent, out)
		}
	}
	out, err = json.Marshal(UsageRecord{Source: SourceCopilot})
	if err != nil {
		t.Fatal(err)
	}
	for _, absent := range []string{"billed_usd", "timestamp", "speed", "inference_geo"} {
		if strings.Contains(string(out), absent) {
			t.Errorf("usage JSON %s carries %s", out, absent)
		}
	}
	out, err = json.Marshal(UsageRecord{Source: SourceClaude, Speed: "fast", InferenceGeo: "us"})
	if err != nil || !strings.Contains(string(out), `"speed":"fast"`) ||
		!strings.Contains(string(out), `"inference_geo":"us"`) {
		t.Fatalf("usage JSON = %s, %v", out, err)
	}
}
