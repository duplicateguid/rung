package audit

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

func TestParseKickoff(t *testing.T) {
	tests := []struct {
		prompt string
		id     string
		source BlockSource
		ok     bool
	}{
		{"Block: B2\nDo the thing.", "B2", BlockFromKickoff, true},
		{"\n\n  Block B4.1-\nmore", "B4.1", BlockFromKickoff, true},
		{"Block: C3_x.", "C3_x", BlockFromKickoff, true},
		{"You own block A1: extract the library", "A1", BlockFromLegacy, true},
		{"you own the block: D1", "D1", BlockFromLegacy, true},
		{"YOU OWN ONE BLOCK E2", "E2", BlockFromLegacy, true},
		{"block: B2", "", "", false},
		{"Please do this.\nBlock: B2", "", "", false},
		{"Block: -x", "", "", false},
		{"", "", "", false},
		{"   \n\t\n", "", "", false},
	}
	for _, tt := range tests {
		id, source, ok := ParseKickoff(tt.prompt)
		if id != tt.id || source != tt.source || ok != tt.ok {
			t.Errorf("ParseKickoff(%q) = %q, %q, %v; want %q, %q, %v", tt.prompt, id, source, ok, tt.id, tt.source, tt.ok)
		}
	}
}

func TestExcerpt(t *testing.T) {
	short := "Block: B1"
	if Excerpt(short) != short {
		t.Fatal("short prompt changed")
	}
	long := strings.Repeat("é", PromptExcerptChars+5)
	got := Excerpt(long)
	if len([]rune(got)) != PromptExcerptChars || !strings.HasPrefix(long, got) {
		t.Fatalf("Excerpt kept %d runes", len([]rune(got)))
	}
}

func TestUsageOrigin(t *testing.T) {
	values := UsageOrigin("").EnumValues()
	if len(values) != 4 {
		t.Fatalf("EnumValues = %v", values)
	}
	for _, v := range values {
		if !UsageOrigin(v).Valid() {
			t.Errorf("%q not valid", v)
		}
	}
	if UsageOrigin("disk").Valid() {
		t.Fatal("unknown origin valid")
	}
}

func TestHeuristicSpawnHasNoCallFindings(t *testing.T) {
	s := SpawnRecord{Discovery: DiscoveredHeuristic}
	if got := s.CallFindings(); got != nil {
		t.Fatalf("CallFindings = %v", got)
	}
	s.Discovery = DiscoveredEvents
	if got := s.CallFindings(); len(got) != 2 {
		t.Fatalf("CallFindings = %v", got)
	}
}

func TestExecutionLocationRoundTrip(t *testing.T) {
	for _, loc := range []model.Location{"", model.LocationCloud} {
		in := SpawnRecord{Source: SourceCopilot, Kind: KindCreateSession, ExecutionLocation: loc,
			Discovery: DiscoveredEvents}
		out, err := json.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		var back SpawnRecord
		if err := json.Unmarshal(out, &back); err != nil {
			t.Fatalf("%s does not decode: %v", out, err)
		}
		if back.ExecutionLocation != loc {
			t.Fatalf("location %q came back as %q", loc, back.ExecutionLocation)
		}
	}
	coord, err := json.Marshal(Coordinator{ID: "c1", Source: SourceClaude})
	if err != nil || string(coord) != `{"id":"c1","source":"claude"}` {
		t.Fatalf("Coordinator JSON = %s, %v", coord, err)
	}
}
