package copilot

import (
	"cmp"
	"database/sql"
	"slices"

	"github.com/duplicateguid/rung/projects/rung/internal/audit"
	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

const (
	eventUsage        = "session.usage_record"
	initiatorSubagent = "sub-agent"
	// billingUnitUSD converts the log's and the store's nano AIU amounts to dollars.
	billingUnitUSD = 1e-11
)

// sessionUsage is one session's calls and where they were read from.
type sessionUsage struct {
	records []audit.UsageRecord
	origin  audit.UsageOrigin
}

func billed(nano float64, ok bool) *float64 {
	if !ok {
		return nil
	}
	usd := nano * billingUnitUSD
	return &usd
}

func eventRecord(sessionID string, event, usage object) audit.UsageRecord {
	parent := str(usage, "parentToolCallId")
	premium, _ := num(usage, "cost")
	return audit.UsageRecord{
		Source:           audit.SourceCopilot,
		SessionID:        sessionID,
		Timestamp:        parseTime(str(event, keyTimestamp)),
		Model:            str(usage, keyModel),
		Effort:           str(usage, "reasoningEffort"),
		ParentToolCallID: parent,
		Subagent:         parent != "" || str(usage, "initiator") == initiatorSubagent,
		InputTokens:      count(usage, "inputTokens"),
		CacheReadTokens:  count(usage, "cacheReadTokens"),
		OutputTokens:     count(usage, "outputTokens"),
		BilledUSD:        billed(num(obj(usage, "copilotUsage"), "totalNanoAiu")),
		Premium:          premium,
	}
}

// logUsage reads one record per API call from a session's own log.
func (r *Reader) logUsage(sessionID string) ([]audit.UsageRecord, error) {
	seen := map[string]bool{}
	var records []audit.UsageRecord
	err := scanEvents(r.sessionPath(sessionID, eventsFile), func(event object) bool {
		usage := obj(obj(event, keyData), "usage")
		if str(event, keyType) != eventUsage || usage == nil {
			return true
		}
		key := cmp.Or(str(usage, "apiCallId"), str(obj(usage, "accounting"), "usageId"), str(event, keyID))
		if key != "" && seen[key] {
			return true
		}
		seen[key] = true
		records = append(records, eventRecord(sessionID, event, usage))
		return true
	})
	return records, err
}

func scanUsage(rows *sql.Rows) (audit.UsageRecord, error) {
	var (
		modelID, effort, parent  sql.NullString
		subagent                 bool
		input, cached, output    sql.NullInt64
		nano, requestsMultiplier sql.NullFloat64
	)
	err := rows.Scan(&modelID, &effort, &subagent, &parent, &input, &cached, &output, &nano, &requestsMultiplier)
	return audit.UsageRecord{
		Source:           audit.SourceCopilot,
		Model:            modelID.String,
		Effort:           effort.String,
		ParentToolCallID: parent.String,
		Subagent:         subagent,
		InputTokens:      input.Int64,
		CacheReadTokens:  cached.Int64,
		OutputTokens:     output.Int64,
		BilledUSD:        billed(nano.Float64, nano.Valid),
		Premium:          requestsMultiplier.Float64,
	}, err
}

// storeUsage reads the store rows matching a query; sessionID is the session the rows are reported under.
func (r *Reader) storeUsage(statement, value, sessionID string) (sessionUsage, error) {
	records, err := query(r.db, statement, scanUsage, value)
	if err != nil || len(records) == 0 {
		return sessionUsage{origin: audit.UsageMissing}, err
	}
	for i := range records {
		records[i].SessionID = sessionID
	}
	return sessionUsage{records: records, origin: audit.UsageFromStore}, nil
}

// session reads a session's calls from its log, else from the store, never both so that no call counts twice: the
// store holds a partial copy of the same calls.
func (r *Reader) session(sessionID string) (sessionUsage, error) {
	if cached, ok := r.sessions[sessionID]; ok {
		return cached, nil
	}
	records, err := r.logUsage(sessionID)
	if err != nil {
		return sessionUsage{origin: audit.UsageMissing}, err
	}
	found := sessionUsage{records: records, origin: audit.UsageFromEvents}
	if len(records) == 0 {
		found, err = r.storeUsage(queryUsageBySession, sessionID, sessionID)
		if err != nil {
			return found, err
		}
	}
	r.sessions[sessionID] = found
	return found, nil
}

// task reads a task agent's calls: the coordinator log records it parented, else the store rows it parented.
func (r *Reader) task(coordinatorID, toolCallID string) (sessionUsage, error) {
	all, err := r.session(coordinatorID)
	if err != nil {
		return all, err
	}
	var own []audit.UsageRecord
	for _, record := range all.records {
		if record.ParentToolCallID == toolCallID {
			own = append(own, record)
		}
	}
	if len(own) > 0 {
		return sessionUsage{records: own, origin: all.origin}, nil
	}
	return r.storeUsage(queryUsageByParent, toolCallID, coordinatorID)
}

func (r *Reader) spawnUsage(spawn audit.SpawnRecord) (sessionUsage, error) {
	switch {
	case spawn.Kind == audit.KindTask && spawn.ToolCallID != "":
		return r.task(spawn.ParentSessionID, spawn.ToolCallID)
	case spawn.Kind != audit.KindTask && spawn.SessionID != "":
		return r.session(spawn.SessionID)
	}
	return sessionUsage{origin: audit.UsageMissing}, nil
}

// Usage returns the calls a spawn made. A cloud spawn with no local usage reports audit.UsageCloud.
func (r *Reader) Usage(spawn audit.SpawnRecord) ([]audit.UsageRecord, audit.UsageOrigin, error) {
	found, err := r.spawnUsage(spawn)
	if err != nil {
		return nil, audit.UsageMissing, err
	}
	if found.origin == audit.UsageMissing && spawn.ExecutionLocation == model.LocationCloud {
		found.origin = audit.UsageCloud
	}
	return slices.Clone(found.records), found.origin, nil
}

// CoordinatorUsage returns the coordinator's own calls, its task agents' calls included.
func (r *Reader) CoordinatorUsage(id string) ([]audit.UsageRecord, audit.UsageOrigin, error) {
	found, err := r.session(id)
	if err != nil {
		return nil, audit.UsageMissing, err
	}
	return slices.Clone(found.records), found.origin, nil
}
