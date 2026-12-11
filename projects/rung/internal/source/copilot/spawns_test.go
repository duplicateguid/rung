package copilot

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/duplicateguid/rung/projects/rung/internal/audit"
	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

func fixtureCoordinator() audit.Coordinator {
	return audit.Coordinator{ID: coordID, Source: audit.SourceCopilot, CreatedAt: at(0)}
}

func fromEvents(spawn audit.SpawnRecord) audit.SpawnRecord {
	spawn.Source, spawn.ParentSessionID, spawn.Discovery = audit.SourceCopilot, coordID, audit.DiscoveredEvents
	return spawn
}

func fromHeuristic(id, block, prompt string, created time.Time) audit.SpawnRecord {
	return audit.SpawnRecord{
		Source: audit.SourceCopilot, Kind: audit.KindSession, SessionID: id, ParentSessionID: coordID, BlockID: block,
		BlockSource: audit.BlockFromKickoff, CreatedAt: created, PromptExcerpt: prompt,
		Discovery: audit.DiscoveredHeuristic,
	}
}

func eventFixtureSpawns() []audit.SpawnRecord {
	noPair := []audit.SpawnFinding{audit.FindingModelNotPassed, audit.FindingEffortNotPassed}
	return []audit.SpawnRecord{
		fromEvents(audit.SpawnRecord{
			Kind: audit.KindCreateSession, SessionID: child1, ToolCallID: "c1", BlockID: "B1",
			BlockSource: audit.BlockFromKickoff, CreatedAt: at(2), PromptExcerpt: "Block B1\n\nbody",
			ModelPassed: sonnetModel, EffortPassed: "medium", ExecutionLocation: model.LocationLocal, Archived: true,
		}),
		fromEvents(audit.SpawnRecord{
			Kind: audit.KindOpenPRSession, SessionID: child2, ToolCallID: "c2", BlockID: "L1",
			BlockSource: audit.BlockFromLegacy, CreatedAt: at(3), PromptExcerpt: "You own block L1.", ModelPassed: "m",
			EffortPassed: "low", ExecutionLocation: model.LocationCloud, Archived: true,
		}),
		fromEvents(audit.SpawnRecord{
			Kind: audit.KindOpenIssueSession, ToolCallID: "c3", BlockID: "F1", BlockSource: audit.BlockFromKickoff,
			CreatedAt: at(4), PromptExcerpt: "Block F1", ExecutionLocation: model.LocationLocal, Failed: true,
			Findings: noPair,
		}),
		fromEvents(audit.SpawnRecord{
			Kind: audit.KindTask, SessionID: "t1", ToolCallID: "t1", AgentID: agent3, SubagentType: "explore",
			BlockID: "B3-probe", BlockSource: audit.BlockFromKickoff, CreatedAt: at(5),
			PromptExcerpt: "Block B3-probe\nlook", ModelPassed: haikuModel, EffortPassed: "low",
			ExecutionLocation: model.LocationLocal,
		}),
		fromEvents(audit.SpawnRecord{
			Kind: audit.KindTask, SessionID: "t2", ToolCallID: "t2", BlockID: "scout-1", BlockSource: audit.BlockFromName,
			CreatedAt: at(6), PromptExcerpt: "look around", ExecutionLocation: model.LocationLocal, Findings: noPair,
		}),
	}
}

func TestSpawns(t *testing.T) {
	stateOnly := fromHeuristic("state-only", "S1",
		"Block S1\ncreator_chat_session_id: "+coordID, at(40))
	tests := []struct {
		name, state, store string
		want               []audit.SpawnRecord
		skipped            []string
	}{
		{
			name: "events and state directory", state: fixtureState(),
			want: append(eventFixtureSpawns(), stateOnly), skipped: []string{"other-coord"},
		},
		{
			name: "events, store and state directory", state: fixtureState(), store: fixtureStore(t),
			want:    append(eventFixtureSpawns(), fromHeuristic(storedOnly, "S0", "Block S0\nbody", at(30)), stateOnly),
			skipped: []string{"other-coord"},
		},
		{
			name: "store only", store: fixtureStore(t),
			want: []audit.SpawnRecord{
				fromHeuristic(child1, "B1", "Block B1\nbody", at(2)),
				fromHeuristic(storedOnly, "S0", "Block S0\nbody", at(30)),
			},
		},
		{name: "store without a turns table", store: newStore(t, "CREATE TABLE sessions (id TEXT, created_at TEXT)")},
		{name: "missing state directory", state: filepath.Join(t.TempDir(), "none")},
		{name: "nothing"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spawns, skipped, err := newReader(t, tt.state, tt.store).Spawns(fixtureCoordinator())
			if err != nil {
				t.Fatal(err)
			}
			for i := range spawns {
				spawns[i].PromptExcerpt = strings.TrimRight(spawns[i].PromptExcerpt, "\n")
			}
			if !reflect.DeepEqual(spawns, tt.want) {
				t.Errorf("spawns:\ngot  %+v\nwant %+v", spawns, tt.want)
			}
			if !reflect.DeepEqual(skipped, tt.skipped) {
				t.Errorf("skipped = %v, want %v", skipped, tt.skipped)
			}
		})
	}
}

// TestSpawnsWithoutCoordinatorTime keeps every candidate when the coordinator's start is unknown.
func TestSpawnsWithoutCoordinatorTime(t *testing.T) {
	spawns, _, err := newReader(t, "", fixtureStore(t)).Spawns(audit.Coordinator{ID: coordID})
	if err != nil {
		t.Fatal(err)
	}
	var blocks []string
	for _, spawn := range spawns {
		blocks = append(blocks, spawn.BlockID)
	}
	if want := []string{"OLDER", "OLD", "B1", "S0"}; !reflect.DeepEqual(blocks, want) {
		t.Errorf("blocks = %v, want %v", blocks, want)
	}
}

func TestArchivedTask(t *testing.T) {
	task := `{"type":"tool.execution_start","data":{"toolCallId":"t","toolName":"task",` +
		`"arguments":{"name":"B1"}}}` + "\n"
	done := `{"type":"tool.execution_complete","data":{"toolCallId":"t","result":{"content":"agent_id: ` +
		agent3 + `"}}}` + "\n"
	archive := func(id string) string {
		return `{"type":"tool.execution_start","data":{"toolName":"archive_session","arguments":{"id":"` + id + `"}}}`
	}
	tests := []struct {
		name, log string
		want      bool
	}{
		{"by agent id", task + done + archive(agent3), true},
		{"by call id", task + done + archive("t"), true},
		{"another session", task + done + archive(child1), false},
		{"empty id without an agent id", task + archive(""), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			state := t.TempDir()
			writeFile(t, filepath.Join(state, coordID, eventsFile), tt.log)
			spawns, _, err := newReader(t, state, "").Spawns(fixtureCoordinator())
			if err != nil {
				t.Fatal(err)
			}
			if len(spawns) != 1 || spawns[0].Archived != tt.want {
				t.Errorf("spawns = %+v, want archived %v", spawns, tt.want)
			}
		})
	}
}

func TestResultID(t *testing.T) {
	done := func(content string, success any) object {
		return object{"success": success, "result": object{keyContent: content}}
	}
	tests := []struct {
		name     string
		kind     audit.SpawnKind
		complete object
		want     string
	}{
		{"not completed", audit.KindCreateSession, nil, ""},
		{"failed", audit.KindCreateSession, done("id: "+child1, false), ""},
		{"success unstated", audit.KindCreateSession, done("id: "+child1, nil), child1},
		{"no id", audit.KindCreateSession, done("done", true), ""},
		{"no result", audit.KindCreateSession, object{}, ""},
		{"session ignores agent_id", audit.KindCreateSession, done("agent_id: "+agent3, true), ""},
		{"task", audit.KindTask, done("agent_id: "+agent3, true), agent3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			call := &spawnCall{kind: tt.kind, complete: tt.complete}
			if got := call.resultID(); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRepeatedStartAndLongLine(t *testing.T) {
	state := t.TempDir()
	long := strings.Repeat("é", audit.PromptExcerptChars*100)
	start := func(prompt string) string {
		return `{"type":"tool.execution_start","data":{"toolCallId":"c","toolName":"create_session",` +
			`"arguments":{"kickoff":{"prompt":"` + prompt + `","model":5}}}}`
	}
	writeFile(t, filepath.Join(state, coordID, eventsFile), start("Block A")+"\n"+start(`Block B\n`+long))
	spawns, _, err := newReader(t, state, "").Spawns(fixtureCoordinator())
	if err != nil {
		t.Fatal(err)
	}
	if len(spawns) != 1 || spawns[0].BlockID != "B" || spawns[0].ModelPassed != "" {
		t.Fatalf("spawns = %+v", spawns)
	}
	if got := len([]rune(spawns[0].PromptExcerpt)); got != audit.PromptExcerptChars {
		t.Errorf("excerpt length = %d", got)
	}
}

func TestWorkspaceAndTimes(t *testing.T) {
	got := newReader(t, fixtureState(), "").readWorkspace(coordID)
	want := map[string]string{
		keyID: coordID, keyRepository: "example/app", keyCwd: "/work/app", "summary": "Fix: the thing",
		keyCreatedAt: "2026-01-15T10:00:00.000Z",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("workspace = %v", got)
	}
	for text, expected := range map[string]time.Time{
		"2026-01-15T10:00:00Z":      at(0),
		"2026-01-15T11:00:00+01:00": at(0),
		"2026-01-15T10:00:00":       at(0),
		"2026-01-15 10:00:00":       at(0),
		"2026-01-15 10:00:00+00:00": at(0),
		"2026-01-15":                time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC),
		"soon":                      {},
		"":                          {},
	} {
		if parsed := parseTime(text); !parsed.Equal(expected) {
			t.Errorf("parseTime(%q) = %v, want %v", text, parsed, expected)
		}
	}
}
