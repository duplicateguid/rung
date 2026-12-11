package copilot

import (
	"reflect"
	"testing"
	"time"

	"github.com/duplicateguid/rung/projects/rung/internal/audit"
	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

func record(session, modelID, effort string, input int64) audit.UsageRecord {
	return audit.UsageRecord{
		Source: audit.SourceCopilot, SessionID: session, Model: modelID, Effort: effort, InputTokens: input,
	}
}

func logRecords(session string) []audit.UsageRecord {
	usd := func(v float64) *float64 { return &v }
	stamp := time.Date(2026, 1, 15, 10, 30, 0, 0, time.UTC)
	if session == child1 {
		first := record(child1, sonnetModel, "medium", 1000)
		first.Timestamp, first.BilledUSD, first.Premium = stamp, usd(1), 1
		return []audit.UsageRecord{first, record(child1, sonnetModel, "", 0)}
	}
	own := record(coordID, opusModel, "medium", 2000)
	own.Timestamp, own.BilledUSD, own.Premium, own.CacheReadTokens, own.OutputTokens = stamp, usd(3), 1, 500, 100
	task := record(coordID, haikuModel, "low", 1000)
	task.Timestamp, task.Premium, task.Subagent, task.ParentToolCallID = stamp, 1, true, "t1"
	sub := record(coordID, haikuModel, "", 1000)
	sub.Timestamp, sub.Premium, sub.Subagent = stamp, 1, true
	return []audit.UsageRecord{own, task, sub}
}

func storedRecords() []audit.UsageRecord {
	usd := 2.0
	first := record(storedOnly, sonnetModel, "high", 1000)
	first.CacheReadTokens, first.OutputTokens, first.BilledUSD, first.Premium = 400, 50, &usd, 1.5
	second := record(storedOnly, opusModel, "", 0)
	second.Subagent = true
	return []audit.UsageRecord{first, second}
}

func storedTask() []audit.UsageRecord {
	task := record(coordID, haikuModel, "low", 70)
	task.Subagent, task.ParentToolCallID = true, "t2"
	return []audit.UsageRecord{task}
}

// near compares records, allowing for the rounding of billed amounts.
func near(got, want []audit.UsageRecord) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		a, b := got[i], want[i]
		if a.Billed() != b.Billed() || (a.Billed() && (*a.BilledUSD-*b.BilledUSD)*(*a.BilledUSD-*b.BilledUSD) > 1e-18) {
			return false
		}
		a.BilledUSD, b.BilledUSD = nil, nil
		if !reflect.DeepEqual(a, b) {
			return false
		}
	}
	return true
}

func TestUsage(t *testing.T) {
	session := func(id string, location model.Location) audit.SpawnRecord {
		return audit.SpawnRecord{
			Kind: audit.KindCreateSession, SessionID: id, ParentSessionID: coordID, ExecutionLocation: location,
		}
	}
	task := func(call string) audit.SpawnRecord {
		return audit.SpawnRecord{Kind: audit.KindTask, SessionID: call, ToolCallID: call, ParentSessionID: coordID}
	}
	tests := []struct {
		name   string
		spawn  audit.SpawnRecord
		want   []audit.UsageRecord
		origin audit.UsageOrigin
	}{
		{"log preferred over store", session(child1, ""), logRecords(child1), audit.UsageFromEvents},
		{"store fallback", session(storedOnly, ""), storedRecords(), audit.UsageFromStore},
		{"missing", session(child2, model.LocationLocal), nil, audit.UsageMissing},
		{"cloud", session(child2, model.LocationCloud), nil, audit.UsageCloud},
		{"cloud with usage", session(storedOnly, model.LocationCloud), storedRecords(), audit.UsageFromStore},
		{"failed spawn", session("", ""), nil, audit.UsageMissing},
		{"task from the coordinator log", task("t1"), logRecords(coordID)[1:2], audit.UsageFromEvents},
		{"task from the store", task("t2"), storedTask(), audit.UsageFromStore},
		{"task missing", task("t9"), nil, audit.UsageMissing},
		{"task without a call id", task(""), nil, audit.UsageMissing},
	}
	reader := newReader(t, fixtureState(), fixtureStore(t))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, origin, err := reader.Usage(tt.spawn)
			if err != nil {
				t.Fatal(err)
			}
			if origin != tt.origin {
				t.Errorf("origin = %q, want %q", origin, tt.origin)
			}
			if !near(got, tt.want) {
				t.Errorf("records:\ngot  %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

func TestCoordinatorUsage(t *testing.T) {
	tests := []struct {
		name, state, store string
		want               []audit.UsageRecord
		origin             audit.UsageOrigin
	}{
		{"log", fixtureState(), fixtureStore(t), logRecords(coordID), audit.UsageFromEvents},
		{"store", "", fixtureStore(t), storedTask(), audit.UsageFromStore},
		{"store lacking the table", "", newStore(t, "CREATE TABLE sessions (id TEXT)"), nil, audit.UsageMissing},
		{"store lacking a column", "", newStore(t, "CREATE TABLE assistant_usage_events (id INTEGER)"), nil,
			audit.UsageMissing},
		{"nothing", "", "", nil, audit.UsageMissing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reader := newReader(t, tt.state, tt.store)
			for range 2 { // the second read comes from the cache
				got, origin, err := reader.CoordinatorUsage(coordID)
				if err != nil {
					t.Fatal(err)
				}
				if origin != tt.origin || !near(got, tt.want) {
					t.Errorf("got %q %+v, want %q %+v", origin, got, tt.origin, tt.want)
				}
			}
		})
	}
}
