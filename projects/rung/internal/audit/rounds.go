package audit

import (
	"slices"
	"strings"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

// Unit labels of a comment-round row.
const (
	roundUnitChild = "child"
	roundUnitTask  = "task"
	// noModel labels a spawn call that passed no model.
	noModel = "-"
)

// CommentRow is one PR-comment block's spawns within one round.
type CommentRow struct {
	Round string `json:"round"`
	Block string `json:"block"`
	// Unit is child, task, or both (child/task).
	Unit string `json:"unit"`
	// Passed lists the pairs the spawn calls passed.
	Passed string       `json:"passed"`
	Actual []UsageEntry `json:"actual"`
	Tally
	UsageMissing int    `json:"usage_missing"`
	UsageCloud   int    `json:"usage_cloud"`
	Rule         string `json:"rule,omitempty"`
	Declared     bool   `json:"declared"`
}

// CommentRound is one review round: the fix work done after that many reviews.
type CommentRound struct {
	Round string       `json:"round"`
	Rows  []CommentRow `json:"rows"`
	Tally
	UsageMissing int `json:"usage_missing"`
	UsageCloud   int `json:"usage_cloud"`
	// Share is the round's part of the total cost.
	Share float64 `json:"share"`
}

// CommentRounds is the cost of addressing PR comments, round by round.
type CommentRounds struct {
	// Scope is the pull request the rounds are grouped for; empty when unscoped.
	Scope  string         `json:"scope,omitempty"`
	Rounds []CommentRound `json:"rounds"`
	Tally
	UsageMissing int     `json:"usage_missing"`
	UsageCloud   int     `json:"usage_cloud"`
	Share        float64 `json:"share"`
	// UndeclaredBlocks are PR-comment blocks the plan does not declare.
	UndeclaredBlocks []string `json:"undeclared_blocks"`
}

// commentRounds groups the PR-comment blocks' spawns into rounds by the pull request's review times.
func (b *builder) commentRounds(plan spawnPlan, overall float64) (CommentRounds, error) {
	rules := map[string]string{}
	for _, e := range plan.blocks {
		rules[e.id] = e.rule
	}
	rows, err := b.commentRows(plan.spawns, rules)
	if err != nil {
		return CommentRounds{}, err
	}
	out := CommentRounds{Rounds: []CommentRound{}}
	if b.in.Scope != nil {
		out.Scope = b.in.Scope.Ref
	}
	undeclared := map[string]bool{}
	for _, label := range roundLabels(rows) {
		round := CommentRound{Round: label}
		for _, r := range rows {
			if r.Round == label {
				round.Rows = append(round.Rows, r)
				round.add(r.Tally)
				round.UsageMissing += r.UsageMissing
				round.UsageCloud += r.UsageCloud
			}
		}
		slices.SortStableFunc(round.Rows, func(x, y CommentRow) int { return strings.Compare(x.Block, y.Block) })
		round.Share = share(round.Cost, overall)
		out.Rounds = append(out.Rounds, round)
	}
	for _, r := range rows {
		out.add(r.Tally)
		out.UsageMissing += r.UsageMissing
		out.UsageCloud += r.UsageCloud
		if !r.Declared {
			undeclared[r.Block] = true
		}
	}
	out.Share = share(out.Cost, overall)
	out.UndeclaredBlocks = sortedKeys(undeclared)
	return out, nil
}

// commentRows builds one row per PR-comment block and round, blocks in the order they were first spawned.
func (b *builder) commentRows(spawns []SpawnRecord, rules map[string]string) ([]CommentRow, error) {
	order, groups := groupByBlock(spawns)
	var rows []CommentRow
	for _, id := range order {
		if !isCommentBlock(id, groups[id]) {
			continue
		}
		var labels []string
		byRound := map[string][]SpawnRecord{}
		for _, s := range groups[id] {
			label := b.in.Scope.roundOf(s)
			if _, seen := byRound[label]; !seen {
				labels = append(labels, label)
			}
			byRound[label] = append(byRound[label], s)
		}
		for _, label := range labels {
			row, err := b.commentRow(label, id, byRound[label], rules)
			if err != nil {
				return nil, err
			}
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func (b *builder) commentRow(label, id string, spawns []SpawnRecord, rules map[string]string) (CommentRow, error) {
	rule, declared := rules[id]
	row := CommentRow{Round: label, Block: id, Rule: rule, Declared: declared}
	units, passed := map[string]bool{}, map[string]bool{}
	var used []UsageEntry
	for _, s := range spawns {
		found, err := b.usageOf(s)
		if err != nil {
			return CommentRow{}, err
		}
		used = append(used, found.used...)
		row.UsageMissing += boolCount(found.isMissing())
		row.UsageCloud += boolCount(found.inCloud())
		units[roundUnit(s)] = true
		passed[passedLabel(s)] = true
	}
	row.Actual = merge(used)
	row.Tally = sumOf(row.Actual)
	row.Unit = strings.Join(sortedKeys(units), "/")
	row.Passed = strings.Join(sortedKeys(passed), ", ")
	return row, nil
}

func roundUnit(s SpawnRecord) string {
	if s.Unit() == model.UnitTaskAgent {
		return roundUnitTask
	}
	return roundUnitChild
}

// passedLabel is the pair a spawn call passed: family (or model id) and effort.
func passedLabel(s SpawnRecord) string {
	name := noModel
	if s.ModelPassed != "" {
		name = pairName(s.ModelPassed)
	}
	return pairLabel(name, s.EffortPassed)
}

// roundLabels lists the rows' rounds, numbered rounds first in order, the unscoped round last.
func roundLabels(rows []CommentRow) []string {
	var labels []string
	for _, r := range rows {
		if !slices.Contains(labels, r.Round) {
			labels = append(labels, r.Round)
		}
	}
	slices.SortFunc(labels, compareRounds)
	return labels
}

func share(cost, overall float64) float64 {
	if overall == 0 {
		return 0
	}
	return cost / overall
}
