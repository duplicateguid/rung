package claude

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/duplicateguid/rung/projects/rung/internal/audit"
	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

const (
	fixtureDir     = "../../../testdata/claude"
	coordinatorID  = "11111111-1111-4111-8111-111111111111"
	childDesktopID = "local_aaaaaaaa-0000-4000-8000-000000000001"
	coordDesktopID = "local_aaaaaaaa-0000-4000-8000-000000000002"
	lostDesktopID  = "local_aaaaaaaa-0000-4000-8000-000000000009"
	agentOne       = "aaa111"
	callAsync      = "toolu_async"
	callChild      = "toolu_child"
	fixtureProject = "-work-demo"
	brokenJSON     = "{"
	errWant        = "error = %v, want %v"
)

func fixtureReader() *Reader {
	return New(Options{
		ProjectsDir: filepath.Join(fixtureDir, projectsDirName),
		SessionsDir: filepath.Join(fixtureDir, "desktop"),
	})
}

func at(second int) time.Time { return time.Date(2030, 1, 2, 10, 0, second, 0, time.UTC) }

func spawnsByCall(t *testing.T, r *Reader) (map[string]audit.SpawnRecord, []audit.SpawnRecord) {
	t.Helper()
	spawns, skipped, err := r.Spawns(audit.Coordinator{ID: coordinatorID})
	if err != nil || len(skipped) != 0 {
		t.Fatalf("Spawns() = skipped %v, error %v", skipped, err)
	}
	byCall := map[string]audit.SpawnRecord{}
	for _, s := range spawns {
		byCall[s.ToolCallID] = s
	}
	return byCall, spawns
}

func TestCoordinator(t *testing.T) {
	want := audit.Coordinator{Source: audit.SourceClaude, CreatedAt: at(1), Cwd: "/work/demo"}
	for _, id := range []string{coordinatorID, coordDesktopID} {
		want.ID, want.Summary = id, "Demo run"
		if id == coordDesktopID {
			want.Summary = "Demo desktop run"
		}
		got, err := fixtureReader().Coordinator(id)
		if err != nil || got != want {
			t.Errorf("Coordinator(%s) = %+v, %v; want %+v", id, got, err, want)
		}
	}
}

func TestSessionNotFound(t *testing.T) {
	for _, id := range []string{"missing", "../escape", "*", "", lostDesktopID} {
		r := fixtureReader()
		_, err := r.Coordinator(id)
		if !errors.Is(err, ErrSessionNotFound) {
			t.Errorf("Coordinator(%q) "+errWant, id, err, ErrSessionNotFound)
		}
		if _, _, err := r.Spawns(audit.Coordinator{ID: id}); !errors.Is(err, ErrSessionNotFound) {
			t.Errorf("Spawns(%q) "+errWant, id, err, ErrSessionNotFound)
		}
		if _, _, err := r.CoordinatorUsage(id); !errors.Is(err, ErrSessionNotFound) {
			t.Errorf("CoordinatorUsage(%q) "+errWant, id, err, ErrSessionNotFound)
		}
	}
}

func TestSpawns(t *testing.T) {
	type want struct {
		call, session, agent, subagent, block string
		source                                audit.BlockSource
		kind                                  audit.SpawnKind
		model, effort, resolved               string
		location                              model.Location
		failed, archived                      bool
	}
	local, cloud := model.LocationLocal, model.LocationCloud
	agent, start := audit.KindAgent, audit.KindStartSession
	kick, legacy, desc := audit.BlockFromKickoff, audit.BlockFromLegacy, audit.BlockFromDescription
	tests := []want{
		{callAsync, callAsync, agentOne, "fleet-worker", "B1", kick, agent,
			"sonnet", "medium", "claude-sonnet-9", local, false, false},
		{"toolu_sync", "toolu_sync", "bbb222", "general-purpose", "B2", desc, agent,
			"", "", "claude-haiku-9", local, false, false},
		{"toolu_failed", "toolu_failed", "", "fleet-worker", "add-docs", desc, agent,
			"opus", "", "", local, true, false},
		{"toolu_running", "toolu_running", "ccc333", "Explore", "C7", legacy, agent,
			"", "", "", local, false, false},
		{"toolu_remote", "toolu_remote", "", "", "B5", desc, agent, "", "", "", cloud, false, false},
		{callChild, childDesktopID, "", "", "B3", desc, start,
			"claude-opus-9", "high", "claude-opus-9", local, false, true},
		{"toolu_nometa", lostDesktopID, "", "", "B4", kick, start, "", "", "", local, false, false},
		{"toolu_childerr", "", "", "", "B6", desc, start, "", "", "", local, true, false},
		{"toolu_offer", "", "", "", "B7", desc, start, "", "", "", local, true, false},
	}
	byCall, ordered := spawnsByCall(t, fixtureReader())
	if len(ordered) != len(tests) {
		t.Fatalf("got %d spawns, want %d: %+v", len(ordered), len(tests), ordered)
	}
	for i, tt := range tests {
		t.Run(tt.call, func(t *testing.T) {
			s := byCall[tt.call]
			got := want{s.ToolCallID, s.SessionID, s.AgentID, s.SubagentType, s.BlockID, s.BlockSource, s.Kind,
				s.ModelPassed, s.EffortPassed, s.ResolvedModel, s.ExecutionLocation, s.Failed, s.Archived}
			if got != tt {
				t.Errorf("spawn = %+v, want %+v", got, tt)
			}
			if ordered[i].ToolCallID != tt.call {
				t.Errorf("spawn %d is %s, want %s", i, ordered[i].ToolCallID, tt.call)
			}
			if s.Source != audit.SourceClaude || s.ParentSessionID != coordinatorID ||
				s.Discovery != audit.DiscoveredEvents || s.CreatedAt.IsZero() || s.PromptExcerpt == "" {
				t.Errorf("common fields wrong: %+v", s)
			}
		})
	}
}

func TestAgentUsage(t *testing.T) {
	r := fixtureReader()
	byCall, _ := spawnsByCall(t, r)
	got, origin, err := r.Usage(byCall[callAsync])
	if err != nil || origin != audit.UsageFromEvents {
		t.Fatalf("Usage() = %s, %v", origin, err)
	}
	base := audit.UsageRecord{
		Source: audit.SourceClaude, SessionID: coordinatorID, Model: "claude-sonnet-9", AgentID: agentOne,
		ParentToolCallID: callAsync, Subagent: true, InputTokens: 55, CacheReadTokens: 50,
	}
	first, second, third := base, base, base
	first.Timestamp, first.Effort = at(4), "medium"
	first.CacheWrite5mTokens, first.OutputTokens, first.ThinkingTokens = 7, 9, 3
	first.Speed, first.InferenceGeo = "standard", "global"
	second.Speed, second.InferenceGeo = "fast", "global"
	second.Timestamp, second.Effort, second.InputTokens, second.CacheReadTokens = at(6), "low", 110, 100
	second.CacheWrite5mTokens, second.OutputTokens, second.ThinkingTokens = 30, 20, 5
	third.Timestamp, third.InputTokens, third.CacheReadTokens = at(7), 110, 100
	third.CacheWrite1hTokens, third.OutputTokens, third.ThinkingTokens = 30, 20, 5
	if want := []audit.UsageRecord{first, second, third}; !slices.Equal(got, want) {
		t.Errorf("Usage() =\n%+v\nwant\n%+v", got, want)
	}
}

func TestChildUsage(t *testing.T) {
	r := fixtureReader()
	byCall, _ := spawnsByCall(t, r)
	got, origin, err := r.Usage(byCall[callChild])
	if err != nil || origin != audit.UsageFromEvents {
		t.Fatalf("Usage() = %s, %v", origin, err)
	}
	var outputs []int64
	for _, u := range got {
		if u.SessionID != childDesktopID {
			t.Errorf("SessionID = %q, want %q", u.SessionID, childDesktopID)
		}
		outputs = append(outputs, u.OutputTokens)
	}
	// The child's first transcript, the resumed one without the repeated message, then the sub-agent.
	if want := []int64{11, 13, 12}; !slices.Equal(outputs, want) {
		t.Fatalf("outputs = %v, want %v", outputs, want)
	}
	if !got[2].Subagent || got[2].AgentID != "ddd444" || got[2].ParentToolCallID != "toolu_inner" || got[0].Subagent {
		t.Errorf("sub-agent fields wrong: %+v", got)
	}
}

func TestUsageOrigins(t *testing.T) {
	r := fixtureReader()
	byCall, _ := spawnsByCall(t, r)
	tests := []struct {
		name   string
		spawn  audit.SpawnRecord
		origin audit.UsageOrigin
	}{
		{"failed agent", byCall["toolu_failed"], audit.UsageMissing},
		{"remote agent", byCall["toolu_remote"], audit.UsageCloud},
		{"child without metadata", byCall["toolu_nometa"], audit.UsageMissing},
		{"failed child", byCall["toolu_childerr"], audit.UsageMissing},
		{"agent without transcript", audit.SpawnRecord{Kind: audit.KindAgent, ParentSessionID: coordinatorID,
			AgentID: "none"}, audit.UsageMissing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, origin, err := r.Usage(tt.spawn)
			if err != nil || origin != tt.origin || len(got) != 0 {
				t.Errorf("Usage() = %v, %s, %v; want %s", got, origin, err, tt.origin)
			}
		})
	}
}

func TestUsageErrors(t *testing.T) {
	tests := []struct {
		name  string
		spawn audit.SpawnRecord
	}{
		{"copilot kind", audit.SpawnRecord{Kind: audit.KindTask}},
		{"bad agent id", audit.SpawnRecord{Kind: audit.KindAgent, ParentSessionID: coordinatorID, AgentID: "../x"}},
		{"bad parent id", audit.SpawnRecord{Kind: audit.KindAgent, ParentSessionID: "..", AgentID: agentOne}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, _, err := fixtureReader().Usage(tt.spawn); err == nil {
				t.Error("Usage() succeeded, want an error")
			}
		})
	}
}

func TestCoordinatorUsage(t *testing.T) {
	got, origin, err := fixtureReader().CoordinatorUsage(coordDesktopID)
	if err != nil || origin != audit.UsageFromEvents {
		t.Fatalf("CoordinatorUsage() = %s, %v", origin, err)
	}
	own, sub := 0, map[string]int{}
	for _, u := range got {
		if u.SessionID != coordDesktopID {
			t.Errorf("SessionID = %q, want %q", u.SessionID, coordDesktopID)
		}
		if u.Subagent {
			sub[u.ParentToolCallID]++
			continue
		}
		own++
	}
	// Nine messages: the split message counts once and the synthetic one not at all.
	if own != 9 || sub[callAsync] != 3 || sub["toolu_sync"] != 1 || sub["toolu_running"] != 1 {
		t.Errorf("own = %d, sub = %v", own, sub)
	}
	if got[0].OutputTokens != 40 || got[0].Timestamp != at(2) || got[0].Effort != "high" {
		t.Errorf("split message = %+v, want final counts at the first line's time", got[0])
	}
}

// writeFile creates a file under root, with its directories.
func writeFile(t *testing.T, root, content string, elem ...string) {
	t.Helper()
	path := filepath.Join(append([]string{root}, elem...)...)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestEmptySession(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "", fixtureProject, coordinatorID+transcriptExt)
	r := New(Options{ProjectsDir: root})
	got, origin, err := r.CoordinatorUsage(coordinatorID)
	if err != nil || origin != audit.UsageMissing || got != nil {
		t.Errorf("CoordinatorUsage() = %v, %s, %v", got, origin, err)
	}
	if coord, err := r.Coordinator(coordinatorID); err != nil || !coord.CreatedAt.IsZero() {
		t.Errorf("Coordinator() = %+v, %v", coord, err)
	}
	// Without a sessions directory a desktop id cannot be resolved.
	if _, err := r.Coordinator(coordDesktopID); !errors.Is(err, ErrSessionNotFound) {
		t.Errorf(errWant, err, ErrSessionNotFound)
	}
}

func TestUnreadableFiles(t *testing.T) {
	projects, sessions := t.TempDir(), t.TempDir()
	transcript := coordinatorID + transcriptExt
	childCall := `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1",` +
		`"name":"` + toolStartSession + `","input":{}}]}}` + "\n" +
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1",` +
		`"content":"session_id: ` + childDesktopID + `"}]}}` + "\n"
	writeFile(t, projects, childCall, fixtureProject, transcript)
	writeFile(t, sessions, brokenJSON, "a", "o", childDesktopID+".json")
	r := New(Options{ProjectsDir: projects, SessionsDir: sessions})
	coord := audit.Coordinator{ID: coordinatorID}
	child := audit.SpawnRecord{Kind: audit.KindStartSession, SessionID: childDesktopID}

	if _, _, err := r.Spawns(coord); err == nil {
		t.Error("Spawns() ignored broken desktop metadata")
	}
	if _, _, err := r.Usage(child); err == nil {
		t.Error("Usage() ignored broken desktop metadata")
	}
	if _, err := r.Coordinator(childDesktopID); err == nil {
		t.Error("Coordinator() ignored broken desktop metadata")
	}

	writeFile(t, projects, brokenJSON, fixtureProject, coordinatorID, subagentsDirName,
		agentFilePrefix+agentOne+metaExt)
	if _, _, err := r.Spawns(coord); err == nil {
		t.Error("Spawns() ignored broken agent metadata")
	}
	if _, _, err := r.CoordinatorUsage(coordinatorID); err == nil {
		t.Error("CoordinatorUsage() ignored broken agent metadata")
	}
}

func TestUnreadableTranscript(t *testing.T) {
	root := t.TempDir()
	// A directory where a transcript should be cannot be read.
	writeFile(t, root, "", fixtureProject, coordinatorID+transcriptExt, "entry")
	r := New(Options{ProjectsDir: root})
	if _, err := r.Coordinator(coordinatorID); err == nil || errors.Is(err, ErrSessionNotFound) {
		t.Errorf("Coordinator() error = %v, want a read error", err)
	}
}

func TestDescriptionID(t *testing.T) {
	tests := []struct {
		description, id string
		ok              bool
	}{
		{"B2 Defining types", "B2", true},
		{"B4a: fix", "B4a", true},
		{"add-auth: middleware", "add-auth", true},
		{"add-auth middleware", "", false},
		{"Review: the diff", "", false},
		{"Pre-PR review of B2", "", false},
		{"(B2) review", "", false},
		{"B2. Defining types", "B2", true},
		{"B3_: engine", "B3", true},
		{"add-auth-: middleware", "add-auth", true},
		{"", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			id, source := blockID("Do the work.", tt.description)
			if got := source == audit.BlockFromDescription; got != tt.ok || (tt.ok && id != tt.id) {
				t.Errorf("blockID() = %q, %q; want %q, %v", id, source, tt.id, tt.ok)
			}
		})
	}
}

func TestResultText(t *testing.T) {
	tests := []struct{ content, want string }{
		{`"plain"`, "plain"},
		{`[{"type":"text","text":"a"},{"type":"image"},{"type":"text","text":"b"}]`, "ab"},
		{`7`, ""},
	}
	for _, tt := range tests {
		if got := resultText([]byte(tt.content)); got != tt.want {
			t.Errorf("resultText(%s) = %q, want %q", tt.content, got, tt.want)
		}
	}
}

func TestDecodeRecordsSkipsAndPropagates(t *testing.T) {
	records, err := decodeRecords(strings.NewReader("junk\n{\"type\":\"mode\"}\n{\"type\":\"user\"}"))
	if err != nil || len(records) != 1 {
		t.Errorf("decodeRecords() = %d records, %v", len(records), err)
	}
	if _, err := decodeRecords(failingReader{}); !errors.Is(err, errRead) {
		t.Errorf(errWant, err, errRead)
	}
}

var errRead = errors.New("read failed")

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errRead }

func TestDefaultOptions(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	got, err := DefaultOptions()
	want := Options{
		ProjectsDir: filepath.Join(home, claudeDirName, projectsDirName),
		SessionsDir: filepath.Join(home, "cfg", desktopAppDirName, sessionsDirName),
	}
	if err != nil || got != want {
		t.Errorf("DefaultOptions() = %+v, %v; want %+v", got, err, want)
	}
	t.Setenv("HOME", "")
	if _, err := DefaultOptions(); err == nil {
		t.Error("DefaultOptions() without a home directory succeeded")
	}
}

const (
	olderID      = "44444444-4444-4444-8444-444444444444"
	newerID      = "55555555-5555-4555-8555-555555555555"
	otherProject = "-work-another"
	olderLine    = `{"type":"assistant","timestamp":"2030-01-02T10:00:01Z","cwd":"/work/first",` +
		`"message":{"id":"m1","usage":{"output_tokens":1}}}` + "\n"
	newerLine = `{"type":"assistant","timestamp":"2030-01-02T10:00:09Z","cwd":"/work/second",` +
		`"message":{"id":"m2","usage":{"output_tokens":2}}}` + "\n"
)

func outputs(records []audit.UsageRecord) []int64 {
	var out []int64
	for _, u := range records {
		out = append(out, u.OutputTokens)
	}
	return out
}

func TestDesktopCoordinatorWithTwoTranscripts(t *testing.T) {
	projects, sessions := t.TempDir(), t.TempDir()
	spawnLine := `{"type":"assistant","timestamp":"2030-01-02T10:00:02Z","message":{"id":"m3",` +
		`"content":[{"type":"tool_use","id":"t1","name":"Agent","input":{}}],"usage":{"output_tokens":3}}}` + "\n"
	agentLine := `{"type":"assistant","message":{"id":"m4","usage":{"output_tokens":4}}}` + "\n"
	writeFile(t, projects, olderLine+spawnLine, fixtureProject, olderID+transcriptExt)
	// The newer transcript repeats the older one's spawn.
	writeFile(t, projects, spawnLine+newerLine, fixtureProject, newerID+transcriptExt)
	writeFile(t, projects, agentLine, fixtureProject, olderID, subagentsDirName, agentFilePrefix+agentOne+transcriptExt)
	writeFile(t, projects, `{"toolUseId":"t1"}`, fixtureProject, olderID, subagentsDirName,
		agentFilePrefix+agentOne+metaExt)
	writeFile(t, sessions, `{"cliSessionId":"`+newerID+`","lastAssistantCliSessionId":"`+olderID+`"}`,
		"a", "o", coordDesktopID+".json")
	r := New(Options{ProjectsDir: projects, SessionsDir: sessions})

	coord, err := r.Coordinator(coordDesktopID)
	if err != nil || coord.CreatedAt != at(1) || coord.Cwd != "/work/first" {
		t.Fatalf("Coordinator() = %+v, %v", coord, err)
	}
	spawns, _, err := r.Spawns(coord)
	if err != nil || len(spawns) != 1 || spawns[0].AgentID != agentOne {
		t.Fatalf("Spawns() = %+v, %v", spawns, err)
	}
	got, _, err := r.Usage(spawns[0])
	if err != nil || !slices.Equal(outputs(got), []int64{4}) {
		t.Errorf("Usage() = %v, %v", outputs(got), err)
	}
	got, _, err = r.CoordinatorUsage(coordDesktopID)
	if want := []int64{3, 2, 1, 4}; err != nil || !slices.Equal(outputs(got), want) {
		t.Errorf("CoordinatorUsage() = %v, %v; want %v", outputs(got), err, want)
	}
}

func TestSessionInTwoProjects(t *testing.T) {
	root := t.TempDir()
	// The project sorting first holds the later records.
	writeFile(t, root, newerLine, otherProject, coordinatorID+transcriptExt)
	writeFile(t, root, olderLine, fixtureProject, coordinatorID+transcriptExt)
	r := New(Options{ProjectsDir: root})
	coord, err := r.Coordinator(coordinatorID)
	if err != nil || coord.CreatedAt != at(1) || coord.Cwd != "/work/first" {
		t.Errorf("Coordinator() = %+v, %v", coord, err)
	}
	got, _, err := r.CoordinatorUsage(coordinatorID)
	if want := []int64{2, 1}; err != nil || !slices.Equal(outputs(got), want) {
		t.Errorf("CoordinatorUsage() = %v, %v; want %v", outputs(got), err, want)
	}
}

func TestWorkflowSubagents(t *testing.T) {
	root := t.TempDir()
	run := []string{fixtureProject, coordinatorID, subagentsDirName, workflowsDirName, "run1"}
	writeFile(t, root, olderLine, fixtureProject, coordinatorID+transcriptExt)
	writeFile(t, root, newerLine, append(run, agentFilePrefix+agentOne+transcriptExt)...)
	writeFile(t, root, `{"toolUseId":"t1"}`, append(run, agentFilePrefix+agentOne+metaExt)...)
	r := New(Options{ProjectsDir: root})
	got, _, err := r.CoordinatorUsage(coordinatorID)
	if err != nil || len(got) != 2 || got[1].ParentToolCallID != "t1" || got[1].AgentID != agentOne {
		t.Errorf("CoordinatorUsage() = %+v, %v", got, err)
	}
	spawn := audit.SpawnRecord{Kind: audit.KindAgent, ParentSessionID: coordinatorID, AgentID: agentOne}
	if got, _, err := r.Usage(spawn); err != nil || !slices.Equal(outputs(got), []int64{2}) {
		t.Errorf("Usage() = %v, %v", outputs(got), err)
	}
}

func TestChangedFieldTypesKeepTheLine(t *testing.T) {
	line := `{"type":"assistant","cwd":7,"effort":{"level":"high"},"perTurnEffort":"low",` +
		`"message":{"id":"m1","usage":{"output_tokens":1}}}`
	records, err := decodeRecords(strings.NewReader(line))
	if err != nil || len(records) != 1 || effortOf(records[0]) != "low" || rawString(records[0].Cwd) != "" {
		t.Errorf("decodeRecords() = %+v, %v", records, err)
	}
}

func TestCacheWritesAndMissingIDs(t *testing.T) {
	zeroSplit := `{"type":"assistant","message":{"usage":{"output_tokens":1,"cache_creation_input_tokens":8,` +
		`"cache_creation":{}}}}` + "\n"
	records, err := decodeRecords(strings.NewReader(zeroSplit + zeroSplit))
	if err != nil {
		t.Fatal(err)
	}
	got := usageRecords(records, audit.UsageRecord{}, map[string]bool{})
	if len(got) != 2 || got[0].CacheWrite5mTokens != 8 || got[0].CacheWrite1hTokens != 0 {
		t.Errorf("usageRecords() = %+v, want two records with 8 five-minute writes", got)
	}
}

func TestErroredAgentThatRanIsNotFailed(t *testing.T) {
	root := t.TempDir()
	call := `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Agent","input":{}}]}}` +
		"\n" + `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","is_error":true,` +
		`"content":"stopped"}]},"toolUseResult":"Error: stopped"}` + "\n"
	writeFile(t, root, call, fixtureProject, coordinatorID+transcriptExt)
	writeFile(t, root, newerLine, fixtureProject, coordinatorID, subagentsDirName,
		agentFilePrefix+agentOne+transcriptExt)
	writeFile(t, root, `{"toolUseId":"t1"}`, fixtureProject, coordinatorID, subagentsDirName,
		agentFilePrefix+agentOne+metaExt)
	r := New(Options{ProjectsDir: root})
	spawns, _, err := r.Spawns(audit.Coordinator{ID: coordinatorID})
	if err != nil || len(spawns) != 1 || spawns[0].Failed || spawns[0].AgentID != agentOne {
		t.Fatalf("Spawns() = %+v, %v; want one spawn that is not failed", spawns, err)
	}
	if got, _, err := r.Usage(spawns[0]); err != nil || !slices.Equal(outputs(got), []int64{2}) {
		t.Errorf("Usage() = %v, %v", outputs(got), err)
	}
}

func TestUsageGeography(t *testing.T) {
	r := fixtureReader()
	byCall, _ := spawnsByCall(t, r)
	got, _, err := r.Usage(byCall["toolu_sync"])
	if err != nil || len(got) != 1 || got[0].Speed != "standard" || got[0].InferenceGeo != "us" {
		t.Errorf("Usage() = %+v, %v; want a standard call served in us", got, err)
	}
}

func TestSummary(t *testing.T) {
	generated := record{Type: recordAITitle, AITitle: []byte(`"Generated"`)}
	given := record{Type: recordCustomTitle, CustomTitle: []byte(`"Given"`)}
	retyped := record{Type: recordCustomTitle, CustomTitle: []byte(`7`)}
	tests := []struct {
		name, desktop, want string
		records             []record
	}{
		{"none", "", "", nil},
		{"generated", "", "Generated", []record{generated}},
		{"given over generated", "", "Given", []record{given, generated}},
		{"unreadable keeps the earlier", "", "Given", []record{given, retyped}},
		{"desktop over transcript", "Desktop", "Desktop", []record{given}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := summary(desktopSession{Title: tt.desktop}, tt.records); got != tt.want {
				t.Errorf("summary() = %q, want %q", got, tt.want)
			}
		})
	}
}
