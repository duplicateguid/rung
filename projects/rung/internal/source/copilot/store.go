package copilot

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite" // pure Go SQLite driver, so the binary builds with CGO_ENABLED=0
)

const (
	driverName = "sqlite"
	// dsnOptions opens the store read-only and waits for Copilot to release a lock rather than failing at once.
	dsnOptions   = "mode=ro&_pragma=busy_timeout(5000)"
	errOpenStore = "open session store: %w"
)

// missingSchema are the SQLite messages of a store too old or too partial to answer a query.
var missingSchema = []string{"no such table", "no such column"}

const (
	querySession = "SELECT repository, created_at FROM sessions WHERE id = ?"
	queryCwd     = "SELECT cwd FROM sessions WHERE id = ?"
	querySummary = "SELECT summary FROM sessions WHERE id = ?"
	// queryCandidates lists sessions created on or after a day, with their first message.
	queryCandidates = "SELECT s.id, s.created_at, t.user_message FROM sessions s " +
		"JOIN turns t ON t.session_id = s.id AND t.turn_index = 0 " +
		"WHERE s.id != ? AND substr(s.created_at, 1, 10) >= ?"
	queryUsage = "SELECT model, reasoning_effort, agent_id IS NOT NULL, parent_tool_call_id, input_tokens, " +
		"cache_read_tokens, output_tokens, total_nano_aiu, request_multiplier FROM assistant_usage_events "
	queryUsageBySession = queryUsage + "WHERE session_id = ? ORDER BY id"
	queryUsageByParent  = queryUsage + "WHERE parent_tool_call_id = ? ORDER BY id"
)

// openStore opens the session store read-only; nil when there is no store.
func openStore(path string) (*sql.DB, error) {
	if path == "" {
		return nil, nil
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf(errOpenStore, err)
	}
	slashed := "/" + strings.TrimPrefix(filepath.ToSlash(abs), "/")
	dsn := url.URL{Scheme: "file", Path: slashed, RawQuery: dsnOptions}
	db, err := sql.Open(driverName, dsn.String())
	if err != nil {
		return nil, fmt.Errorf(errOpenStore, err)
	}
	return db, nil
}

func lacksSchema(err error) bool {
	for _, message := range missingSchema {
		if strings.Contains(err.Error(), message) {
			return true
		}
	}
	return false
}

// query runs a store query and maps each row. There are no rows when there is no store or it lacks the table or a
// column.
func query[T any](db *sql.DB, statement string, scan func(*sql.Rows) (T, error), args ...any) ([]T, error) {
	if db == nil {
		return nil, nil
	}
	out, err := collect(db, statement, scan, args...)
	if err != nil && lacksSchema(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("session store query: %w", err)
	}
	return out, nil
}

func collect[T any](db *sql.DB, statement string, scan func(*sql.Rows) (T, error), args ...any) ([]T, error) {
	rows, err := db.Query(statement, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []T
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func scanString(rows *sql.Rows) (string, error) {
	var value sql.NullString
	err := rows.Scan(&value)
	return value.String, err
}

func scanSession(rows *sql.Rows) (sessionMeta, error) {
	var repository, createdAt sql.NullString
	err := rows.Scan(&repository, &createdAt)
	return sessionMeta{repository: repository.String, createdAt: createdAt.String}, err
}

func scanCandidate(rows *sql.Rows) (candidate, error) {
	var id, createdAt, message sql.NullString
	err := rows.Scan(&id, &createdAt, &message)
	return candidate{id: id.String, createdAt: parseTime(createdAt.String), message: message.String}, err
}
