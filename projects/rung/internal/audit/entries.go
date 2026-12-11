package audit

import (
	"cmp"
	"slices"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

// blockEntries audits every covered block, in plan order.
func (b *builder) blockEntries(plan spawnPlan) ([]BlockEntry, error) {
	_, groups := groupByBlock(plan.spawns)
	out := make([]BlockEntry, 0, len(plan.blocks))
	for _, exp := range plan.blocks {
		entry, err := b.blockEntry(exp, groups[exp.id], plan.failed)
		if err != nil {
			return nil, err
		}
		out = append(out, entry)
	}
	return out, nil
}

func (b *builder) blockEntry(exp expectation, sessions, failed []SpawnRecord) (BlockEntry, error) {
	entry := BlockEntry{
		ID: exp.id, Title: exp.title, Rule: exp.rule, Pattern: exp.pattern, Unit: exp.unit, Expect: exp.list(),
		Sessions: []string{}, HasOverride: exp.hasOverride, Spawns: []SpawnDetail{},
		UsageMissing: []string{}, UsageCloud: []string{},
	}
	var used, passed []UsageEntry
	for _, s := range sessions {
		found, err := b.noteUsage(s)
		if err != nil {
			return BlockEntry{}, err
		}
		used = append(used, found.used...)
		entry.recordSpawn(s, found)
		if p, ok := passedPair(s, found); ok {
			passed = append(passed, p)
		}
	}
	entry.Used = merge(used)
	entry.Tally = sumOf(entry.Used)
	entry.check(exp, passed, b.in.Overrides)
	b.addTotal(blockRole(exp, sessions), entry.Used)
	justified := slices.ContainsFunc(b.in.Overrides, func(o Override) bool { return o.ID == exp.id })
	entry.SpawnFindings = append(callFindings(sessions, justified), failedFindings(exp.id, sessions, failed)...)
	entry.Status = entry.status(len(sessions) > 0)
	return entry, nil
}

// recordSpawn adds one spawn to the entry's session, spawn and usage-source lists.
func (e *BlockEntry) recordSpawn(s SpawnRecord, found lookup) {
	e.Sessions = append(e.Sessions, s.SessionID)
	e.LegacyFormat = e.LegacyFormat || s.LegacyFormat()
	e.Spawns = append(e.Spawns, SpawnDetail{
		SessionID: s.SessionID, Kind: s.Kind, Discovery: s.Discovery, ModelPassed: s.ModelPassed,
		EffortPassed: s.EffortPassed, Archived: s.Archived,
	})
	switch {
	case found.isMissing():
		e.UsageMissing = append(e.UsageMissing, s.SessionID)
	case found.inCloud():
		e.UsageCloud = append(e.UsageCloud, s.SessionID)
	}
}

// passedPair is the pair a cloud spawn without local usage was asked to run on: checked, never costed.
func passedPair(s SpawnRecord, found lookup) (UsageEntry, bool) {
	if found.origin != UsageCloud || len(found.used) > 0 || s.ModelPassed == "" {
		return UsageEntry{}, false
	}
	return UsageEntry{Pair: Pair{Family: pairName(s.ModelPassed), Effort: s.EffortPassed}, PassedOnly: true}, true
}

// check classifies every used pair, and every passed pair not also used, against the expectation.
func (e *BlockEntry) check(exp expectation, passed []UsageEntry, overrides []Override) {
	checked := slices.Clone(e.Used)
	seen := map[Pair]bool{}
	for _, u := range e.Used {
		seen[u.Pair] = true
	}
	for _, p := range passed {
		if !seen[p.Pair] {
			seen[p.Pair] = true
			checked = append(checked, p)
		}
	}
	allowed := exp.allowed()
	e.Mismatches, e.EffortNotRecorded = []PairMismatch{}, []UsageEntry{}
	for _, u := range checked {
		switch Classify(u.Pair, allowed) {
		case VerdictEffortNotRecorded:
			e.EffortNotRecorded = append(e.EffortNotRecorded, u)
		case VerdictMismatch:
			recorded := slices.ContainsFunc(overrides, func(o Override) bool { return o.covers(exp.id, u.Pair) })
			e.Mismatches = append(e.Mismatches, PairMismatch{UsageEntry: u, RecordedOverride: recorded})
		case VerdictOK:
		}
	}
	e.ExpectedNotUsed = []string{}
	for _, p := range allowed {
		if !seen[p] {
			e.ExpectedNotUsed = append(e.ExpectedNotUsed, pairLabel(p.Family, p.Effort))
		}
	}
}

// status is the block's outcome. A cloud block with no local calls and nothing wrong is reported as such.
func (e *BlockEntry) status(hasSessions bool) BlockStatus {
	status := StatusOK
	switch {
	case !hasSessions:
		return StatusNoSession
	case slices.ContainsFunc(e.Mismatches, func(m PairMismatch) bool { return !m.RecordedOverride }):
		return StatusMismatch
	case len(e.Mismatches) > 0:
		return StatusJustified
	case len(e.EffortNotRecorded) > 0:
		status = StatusEffortNotRecorded
	}
	if len(e.UsageCloud) > 0 && e.Calls == 0 {
		return StatusCloud
	}
	return status
}

// blockRole is where a block's cost is counted: sub-coordinators for loops and decompositions, task agents for
// in-process blocks, otherwise blocks.
func blockRole(exp expectation, sessions []SpawnRecord) string {
	if exp.pattern == model.PatternReviewLoop || exp.pattern == model.PatternDecompose {
		return RoleSubCoordinators
	}
	childSession := func(s SpawnRecord) bool { return s.Unit() != model.UnitTaskAgent }
	allInProcess := len(sessions) > 0 && !slices.ContainsFunc(sessions, childSession)
	if exp.unit == string(model.UnitTaskAgent) || allInProcess {
		return RoleTaskAgentBlocks
	}
	return RoleBlocks
}

// callFindings lists what each spawn call left to the default; justified when a U0 acceptance exists for the block.
func callFindings(spawns []SpawnRecord, justified bool) []SpawnFindingEntry {
	out := []SpawnFindingEntry{}
	for _, s := range spawns {
		for _, f := range s.CallFindings() {
			out = append(out, SpawnFindingEntry{
				Finding: f, SessionID: s.SessionID, ToolCallID: s.ToolCallID, Justified: justified,
			})
		}
	}
	return out
}

// failedFindings reports a block's failed spawn attempts, only when no attempt succeeded.
func failedFindings(blockID string, sessions, failed []SpawnRecord) []SpawnFindingEntry {
	if len(sessions) > 0 {
		return nil
	}
	var out []SpawnFindingEntry
	for _, s := range failed {
		if s.BlockID == blockID {
			out = append(out, SpawnFindingEntry{Finding: FindingSpawnFailed, ToolCallID: s.ToolCallID})
		}
	}
	return out
}

// unmatchedEntries handles spawns of undeclared blocks: PR-comment rounds are costed under their own role (the
// rounds section reports them); every other one is an unmatched spawn.
func (b *builder) unmatchedEntries(plan spawnPlan) ([]UnmatchedRow, error) {
	known := map[string]bool{}
	for _, e := range plan.blocks {
		known[e.id] = true
	}
	_, groups := groupByBlock(plan.spawns)
	out := []UnmatchedRow{}
	for _, s := range plan.spawns {
		if known[s.BlockID] {
			continue
		}
		found, err := b.noteUsage(s)
		if err != nil {
			return nil, err
		}
		if isCommentBlock(s.BlockID, groups[s.BlockID]) {
			b.addTotal(RoleUndeclaredComments, found.used)
			continue
		}
		b.addTotal(RoleUnmatched, found.used)
		out = append(out, UnmatchedRow{
			Spawn: s, Used: found.used, Tally: sumOf(found.used), UsageSource: found.origin,
			SpawnFindings: callFindings([]SpawnRecord{s}, false),
		})
	}
	return out, nil
}

// unrecordedEffort labels a pair whose effort the source did not record.
const unrecordedEffort = "unrecorded"

// pairLabel renders a pair as family/effort.
func pairLabel(family, effort string) string {
	return family + "/" + cmp.Or(effort, unrecordedEffort)
}
