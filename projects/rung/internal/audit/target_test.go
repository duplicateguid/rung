package audit

import (
	"slices"
	"testing"
)

// TestExpectationFollowsTheSourceTarget checks that a block's expected family is mapped by the target named after
// the session's source: Claude Code cannot spawn mai, so its haiku spawn for a mechanical (P1) block is no mismatch.
func TestExpectationFollowsTheSourceTarget(t *testing.T) {
	haikuLow := Pair{Family: "haiku", Effort: fxLow}
	maiLow := Pair{Family: "mai", Effort: fxLow}
	tests := []struct {
		name   string
		source Source
		want   BlockStatus
		expect Pair
	}{
		{"claude maps mai to haiku", SourceClaude, StatusOK, haikuLow},
		{"copilot keeps mai", SourceCopilot, StatusMismatch, maiLow},
		{"no source keeps mai", "", StatusMismatch, maiLow},
	}
	const agentID = "agent-p1"
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spawn := SpawnRecord{
				Kind: KindAgent, SessionID: agentID, ToolCallID: "call-p1", AgentID: agentID, BlockID: fxB2,
				BlockSource: BlockFromDescription, ModelPassed: fxHaiku, EffortPassed: fxLow,
				Discovery: DiscoveredEvents, ParentSessionID: fxCoord,
			}
			reader := &fakeReader{spawns: []SpawnRecord{spawn}}
			reader.addUsage(spawn.SessionID, fxCalls(1, fxHaiku, fxLow)...)
			rep := fxReport(t, reader, fxDescs(t, fxPlan[1]), func(in *Input) {
				in.Coordinator.Source = tt.source
			})
			entry := blockByID(t, rep, fxB2)
			if entry.Status != tt.want {
				t.Errorf("status = %s, want %s; mismatches %+v", entry.Status, tt.want, entry.Mismatches)
			}
			if !slices.ContainsFunc(entry.Expect, func(p ExpectedPair) bool { return p.Pair == tt.expect }) {
				t.Errorf("expected pairs %+v lack %+v", entry.Expect, tt.expect)
			}
		})
	}
}

func TestSourceTarget(t *testing.T) {
	r := fxRules(t)
	tests := []struct {
		name   string
		source Source
		drop   bool
		want   string
	}{
		{"claude", SourceClaude, false, string(SourceClaude)},
		{"copilot", SourceCopilot, false, string(SourceCopilot)},
		{"no source", "", false, ""},
		{"no target for the source", SourceClaude, true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rs := *r
			if tt.drop {
				rs.Targets = nil
			}
			if got := sourceTarget(tt.source, &rs); got != tt.want {
				t.Errorf("sourceTarget(%q) = %q, want %q", tt.source, got, tt.want)
			}
		})
	}
}
