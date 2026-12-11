package audit

import (
	"cmp"
	"slices"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

// spawnKey identifies a spawn for usage lookups.
type spawnKey struct {
	kind       SpawnKind
	sessionID  string
	toolCallID string
	agentID    string
}

func keyOf(s SpawnRecord) spawnKey {
	return spawnKey{kind: s.Kind, sessionID: s.SessionID, toolCallID: s.ToolCallID, agentID: s.AgentID}
}

// lookup is one spawn's usage, pooled by pair, and where it came from.
type lookup struct {
	used   []UsageEntry
	origin UsageOrigin
	// shared is set for a later spawn call that returned a child session an earlier call already returned: the
	// session's usage is counted (and reported missing or in the cloud) only for the first.
	shared bool
}

// isMissing reports whether the spawn's usage could not be found, counting a shared session once.
func (l lookup) isMissing() bool { return !l.shared && l.origin == UsageMissing }

// inCloud reports whether the spawn ran in the cloud without local usage, counting a shared session once.
func (l lookup) inCloud() bool { return !l.shared && l.origin == UsageCloud }

// builder accumulates one report: cached usage lookups, the totals and every unpriced model.
type builder struct {
	in      Input
	pricing rules.Pricing
	cache   map[spawnKey]lookup
	// sessionOwner maps a child session id to the spawn whose lookup counts its usage.
	sessionOwner map[string]spawnKey
	missing      []SpawnRef
	cloud        []SpawnRef
	byModel      map[Pair]*Tally
	byRole       map[string]*Tally
	unpriced     map[string]bool
	untiered     map[string]bool
	unpricedCall map[string]bool
}

func newBuilder(in Input) *builder {
	return &builder{
		in: in, pricing: in.Rules.Pricing, cache: map[spawnKey]lookup{},
		sessionOwner: map[string]spawnKey{},
		byModel:      map[Pair]*Tally{}, byRole: map[string]*Tally{}, unpriced: map[string]bool{},
		untiered: map[string]bool{}, unpricedCall: map[string]bool{},
	}
}

// spawnPlan is the coordinator's spawns sorted out against the declared blocks and the pull-request scope.
type spawnPlan struct {
	// blocks are the expectations of the blocks the report covers (the scope may drop some).
	blocks []expectation
	// spawns are the spawns the report covers.
	spawns []SpawnRecord
	// failed are spawns that never started, kept to explain a block without a session.
	failed []SpawnRecord
	// excluded are the spawns the pull-request scope left out.
	excluded []SpawnRecord
	// inProcess are the call and agent ids of every relevant in-process spawn: their calls also appear in the
	// coordinator's usage, and must be counted only once.
	inProcess map[string]bool
	ambiguous map[string][]string
}

// planSpawns maps spawns onto declared ids, drops failed and irrelevant ones, and applies the pull-request scope.
func (b *builder) planSpawns(raw []SpawnRecord, exps []expectation) spawnPlan {
	declared := map[string]bool{}
	for _, e := range exps {
		declared[e.id] = true
	}
	withIDs := slices.DeleteFunc(slices.Clone(raw), func(s SpawnRecord) bool { return s.BlockID == "" })
	spawns, ambiguous := remapBlockIDs(withIDs, declared)
	var failed, live []SpawnRecord
	for _, s := range spawns {
		if s.Failed {
			failed = append(failed, s)
		} else {
			live = append(live, s)
		}
	}
	live = relevantSpawns(live, declared)
	plan := spawnPlan{failed: failed, inProcess: inProcessIDs(live), ambiguous: ambiguous}
	plan.blocks, plan.spawns, plan.excluded = applyScope(exps, live, b.in.Scope)
	return plan
}

// guessedSources are block-id sources that guess: a task name or a description prefix. An in-process agent with
// such an id counts only when it names a declared block or a PR-comment block; a child session always counts, so
// its cost never vanishes.
var guessedSources = []BlockSource{BlockFromName, BlockFromDescription}

func relevantSpawns(spawns []SpawnRecord, declared map[string]bool) []SpawnRecord {
	_, groups := groupByBlock(spawns)
	return slices.DeleteFunc(spawns, func(s SpawnRecord) bool {
		guessed := s.Unit() == model.UnitTaskAgent && slices.Contains(guessedSources, s.BlockSource)
		if !guessed || declared[s.BlockID] {
			return false
		}
		return !isCommentBlock(s.BlockID, groups[s.BlockID])
	})
}

// inProcessIDs collects the tool call and agent ids of in-process spawns.
func inProcessIDs(spawns []SpawnRecord) map[string]bool {
	ids := map[string]bool{}
	for _, s := range spawns {
		if s.Unit() != model.UnitTaskAgent {
			continue
		}
		for _, id := range []string{s.ToolCallID, s.AgentID} {
			if id != "" {
				ids[id] = true
			}
		}
	}
	return ids
}

// groupByBlock groups spawns by block id, keeping the order in which ids first appear.
func groupByBlock(spawns []SpawnRecord) (order []string, groups map[string][]SpawnRecord) {
	groups = map[string][]SpawnRecord{}
	for _, s := range spawns {
		if _, seen := groups[s.BlockID]; !seen {
			order = append(order, s.BlockID)
		}
		groups[s.BlockID] = append(groups[s.BlockID], s)
	}
	return order, groups
}

// applyScope keeps the declared blocks the pull request owns and the spawns that belong to it; the other spawns
// are returned as excluded. Without a scope everything is kept.
func applyScope(exps []expectation, spawns []SpawnRecord, scope *ReviewScope) (
	kept []expectation, scoped, excluded []SpawnRecord,
) {
	if scope == nil {
		return exps, spawns, nil
	}
	_, groups := groupByBlock(spawns)
	keptIDs, dropped := map[string]bool{}, map[string]bool{}
	for _, e := range exps {
		if scope.ownsDeclared(e.id, groups[e.id]) {
			kept = append(kept, e)
			keptIDs[e.id] = true
		} else {
			dropped[e.id] = true
		}
	}
	for _, s := range spawns {
		owned := keptIDs[s.BlockID] || (!dropped[s.BlockID] && scope.ownsUndeclared(s.BlockID, groups[s.BlockID]))
		if owned {
			scoped = append(scoped, s)
		} else {
			excluded = append(excluded, s)
		}
	}
	return kept, scoped, excluded
}

// usageOf returns a spawn's usage, reading it once. A child session returned by several spawn calls is counted
// for the first call only; the others get a shared, empty lookup.
func (b *builder) usageOf(s SpawnRecord) (lookup, error) {
	key := keyOf(s)
	if found, ok := b.cache[key]; ok {
		return found, nil
	}
	child := s.Unit() == model.UnitChildSession && s.SessionID != ""
	if owner, ok := b.sessionOwner[s.SessionID]; child && ok {
		found := lookup{origin: b.cache[owner].origin, shared: true}
		b.cache[key] = found
		return found, nil
	}
	records, origin, err := b.in.Reader.Usage(s)
	if err != nil {
		return lookup{}, err
	}
	found := lookup{used: pool(b.pricing, records), origin: origin}
	b.cache[key] = found
	if child {
		b.sessionOwner[s.SessionID] = key
	}
	return found, nil
}

// noteUsage looks a reported spawn's usage up and records it when missing or in the cloud.
func (b *builder) noteUsage(s SpawnRecord) (lookup, error) {
	found, err := b.usageOf(s)
	if err != nil {
		return lookup{}, err
	}
	ref := SpawnRef{BlockID: s.BlockID, SessionID: s.SessionID, Kind: string(s.Kind)}
	switch {
	case found.isMissing():
		b.missing = append(b.missing, ref)
	case found.inCloud():
		b.cloud = append(b.cloud, ref)
	}
	return found, nil
}

// addTotal counts usage under a role and by pair. Every costed call passes through here exactly once.
func (b *builder) addTotal(role string, entries []UsageEntry) {
	for _, u := range entries {
		b.markModels(u)
		tallyAt(b.byModel, u.Pair).add(u.Tally)
		tallyAt(b.byRole, role).add(u.Tally)
	}
}

func (b *builder) markModels(u UsageEntry) {
	for _, m := range u.UnpricedModels {
		b.unpriced[m] = true
	}
	for _, m := range u.UntieredModels {
		b.untiered[m] = true
	}
	for _, c := range u.UnpricedCalls {
		b.unpricedCall[c] = true
	}
}

func tallyAt[K comparable](m map[K]*Tally, key K) *Tally {
	t := m[key]
	if t == nil {
		t = &Tally{}
		m[key] = t
	}
	return t
}

// build runs every stage of the report over a spawn plan.
func (b *builder) build(plan spawnPlan) (*Report, error) {
	coordSource, err := b.coordinatorTotals(plan.inProcess)
	if err != nil {
		return nil, err
	}
	rep := &Report{
		Coordinator: b.in.Coordinator, IntegrationBranch: b.in.IntegrationBranch, AmbiguousBlockIDs: plan.ambiguous,
	}
	if rep.Blocks, err = b.blockEntries(plan); err != nil {
		return nil, err
	}
	if rep.UnmatchedSpawns, err = b.unmatchedEntries(plan); err != nil {
		return nil, err
	}
	if rep.ExcludedByScope, err = b.excludedSummary(plan.excluded); err != nil {
		return nil, err
	}
	rep.Totals = b.totals()
	if rep.CommentRounds, err = b.commentRounds(plan, rep.Totals.Cost); err != nil {
		return nil, err
	}
	rep.Usage = UsageSummary{CoordinatorSource: coordSource, Missing: nonNil(b.missing), Cloud: nonNil(b.cloud)}
	rep.UnpricedModels = sortedKeys(b.unpriced)
	rep.UntieredModels = sortedKeys(b.untiered)
	rep.UnpricedCalls = sortedKeys(b.unpricedCall)
	assemble(rep)
	return rep, nil
}

// coordinatorTotals counts the coordinator's own calls and its in-process agents' calls, except those of agents
// audited as spawns (counted with their block). A nested agent's calls appear only here.
func (b *builder) coordinatorTotals(inProcess map[string]bool) (UsageOrigin, error) {
	coord := b.in.Coordinator
	records, origin, err := b.in.Reader.CoordinatorUsage(coord.ID)
	if err != nil {
		return "", err
	}
	var own, agents []UsageRecord
	for _, u := range records {
		switch {
		case inProcess[u.ParentToolCallID] || inProcess[u.AgentID]:
		case u.Subagent:
			agents = append(agents, u)
		default:
			own = append(own, u)
		}
	}
	b.addTotal(RoleCoordinator, pool(b.pricing, own))
	b.addTotal(RoleCoordinatorSubagents, pool(b.pricing, agents))
	if origin == UsageMissing {
		b.missing = append(b.missing, SpawnRef{BlockID: RoleCoordinator, SessionID: coord.ID, Kind: RoleCoordinator})
	}
	return origin, nil
}

// totals finalises the sums: pairs by descending cost, roles in their fixed order.
func (b *builder) totals() Totals {
	var t Totals
	for pair, tally := range b.byModel {
		t.ByModelEffort = append(t.ByModelEffort, ModelTotal{Pair: pair, Tally: *tally})
	}
	slices.SortFunc(t.ByModelEffort, func(x, y ModelTotal) int {
		return cmp.Or(cmp.Compare(y.Cost, x.Cost), comparePairs(x.Pair, y.Pair))
	})
	t.ByModelEffort = nonNil(t.ByModelEffort)
	for _, role := range roleOrder {
		tally := *tallyAt(b.byRole, role)
		t.ByRole = append(t.ByRole, RoleTotal{Role: role, Tally: tally})
		t.add(tally)
	}
	return t
}

// excludedSummary prices the spawns the scope left out; they are listed, never added to the totals.
func (b *builder) excludedSummary(spawns []SpawnRecord) (ExcludedSummary, error) {
	out := ExcludedSummary{Spawns: []ExcludedRow{}}
	for _, s := range spawns {
		found, err := b.usageOf(s)
		if err != nil {
			return ExcludedSummary{}, err
		}
		row := ExcludedRow{
			BlockID: s.BlockID, SessionID: s.SessionID, Kind: s.Kind, Used: found.used, Tally: sumOf(found.used),
			UsageSource: found.origin,
		}
		for _, u := range found.used {
			b.markModels(u)
		}
		out.Spawns = append(out.Spawns, row)
		out.add(row.Tally)
		out.UsageMissing += boolCount(found.isMissing())
		out.UsageCloud += boolCount(found.inCloud())
	}
	return out, nil
}

func boolCount(b bool) int {
	if b {
		return 1
	}
	return 0
}
