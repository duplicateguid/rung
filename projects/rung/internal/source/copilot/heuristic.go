package copilot

import (
	"bytes"
	"cmp"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/duplicateguid/rung/projects/rung/internal/audit"
)

// linkReadBytes is how much of a child's log is searched for its coordinator's id.
const linkReadBytes = 1_000_000

// candidate is a session that may be a child the coordinator's log does not show.
type candidate struct {
	id        string
	createdAt time.Time
	message   string
}

// isAfter reports whether a session created at created can be a child of a coordinator created at since.
func isAfter(created, since time.Time) bool {
	return since.IsZero() || (!created.IsZero() && !created.Before(since))
}

func (r *Reader) stateCandidate(sessionID string, since time.Time) (candidate, bool) {
	workspace := r.readWorkspace(sessionID)
	if created := workspace[keyCreatedAt]; created != "" && !isAfter(parseTime(created), since) {
		return candidate{}, false
	}
	meta, found := r.stateSession(sessionID, workspace)
	created := parseTime(meta.createdAt)
	if !found || !isAfter(created, since) {
		return candidate{}, false
	}
	return candidate{id: sessionID, createdAt: created, message: meta.message}, true
}

// stateCandidates lists the sessions of the state directory, created after the coordinator, that listed lacks.
func (r *Reader) stateCandidates(coord audit.Coordinator, listed map[string]bool) []candidate {
	if r.stateDir == "" {
		return nil
	}
	// An unreadable state directory leaves the store as the only source of candidates.
	entries, err := os.ReadDir(r.stateDir)
	if err != nil {
		return nil
	}
	var out []candidate
	for _, entry := range entries {
		if !entry.IsDir() || entry.Name() == coord.ID || listed[entry.Name()] {
			continue
		}
		if found, ok := r.stateCandidate(entry.Name(), coord.CreatedAt); ok {
			out = append(out, found)
		}
	}
	return out
}

// candidates merges the store's sessions with those of the state directory the store has not caught up with, in
// creation order.
func (r *Reader) candidates(coord audit.Coordinator) ([]candidate, error) {
	day := ""
	if !coord.CreatedAt.IsZero() {
		day = coord.CreatedAt.UTC().Format(time.DateOnly)
	}
	out, err := query(r.db, queryCandidates, scanCandidate, coord.ID, day)
	if err != nil {
		return nil, err
	}
	listed := map[string]bool{}
	for _, found := range out {
		listed[found.id] = true
	}
	out = append(out, r.stateCandidates(coord, listed)...)
	slices.SortFunc(out, func(a, b candidate) int {
		return cmp.Or(a.createdAt.Compare(b.createdAt), strings.Compare(a.id, b.id))
	})
	return out, nil
}

// linkedTo is false only when the child's log exists and never mentions the coordinator.
func (r *Reader) linkedTo(sessionID, coordinatorID string) bool {
	file, err := openRegular(r.sessionPath(sessionID, eventsFile))
	if err != nil || file == nil {
		return true
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, linkReadBytes))
	return err != nil || bytes.Contains(data, []byte(coordinatorID))
}

// heuristicSpawns finds sessions with a block kickoff, created after the coordinator and not among known. Those
// linked to another coordinator are returned as skipped.
func (r *Reader) heuristicSpawns(coord audit.Coordinator, known map[string]bool) (spawns []audit.SpawnRecord, skipped []string, err error) {
	candidates, err := r.candidates(coord)
	if err != nil {
		return nil, nil, err
	}
	for _, found := range candidates {
		blockID, source, ok := audit.ParseKickoff(found.message)
		if !ok || known[found.id] || !isAfter(found.createdAt, coord.CreatedAt) {
			continue
		}
		if !r.linkedTo(found.id, coord.ID) {
			skipped = append(skipped, found.id)
			continue
		}
		spawns = append(spawns, audit.SpawnRecord{
			Source:          audit.SourceCopilot,
			Kind:            audit.KindSession,
			SessionID:       found.id,
			ParentSessionID: coord.ID,
			BlockID:         blockID,
			BlockSource:     source,
			CreatedAt:       found.createdAt,
			PromptExcerpt:   audit.Excerpt(found.message),
			Discovery:       audit.DiscoveredHeuristic,
		})
	}
	return spawns, skipped, nil
}

// Spawns lists the spawn calls of the coordinator's log, followed by the sessions only the heuristic finds.
func (r *Reader) Spawns(coord audit.Coordinator) (spawns []audit.SpawnRecord, skipped []string, err error) {
	spawns, err = r.eventSpawns(coord.ID)
	if err != nil {
		return nil, nil, err
	}
	known := map[string]bool{}
	for _, spawn := range spawns {
		known[spawn.SessionID], known[spawn.AgentID] = true, true
	}
	fallback, skipped, err := r.heuristicSpawns(coord, known)
	if err != nil {
		return nil, nil, err
	}
	return append(spawns, fallback...), skipped, nil
}
