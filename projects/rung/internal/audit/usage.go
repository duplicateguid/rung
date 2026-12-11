package audit

import (
	"cmp"
	"slices"

	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

// Tally sums the usage of some calls.
type Tally struct {
	Calls int `json:"calls"`
	// Cost is in US dollars: billed amounts where recorded, price-table estimates otherwise.
	Cost float64 `json:"cost"`
	// TableCost is the price-table estimate for the same calls.
	TableCost float64 `json:"table_cost"`
	// Premium is the premium-request multiplier sum; a separate unit, not dollars.
	Premium float64 `json:"premium"`
	// BilledCalls counts the calls that carried a billed amount.
	BilledCalls int `json:"billed_calls"`
}

func (t *Tally) add(o Tally) {
	t.Calls += o.Calls
	t.Cost += o.Cost
	t.TableCost += o.TableCost
	t.Premium += o.Premium
	t.BilledCalls += o.BilledCalls
}

// UsageEntry is the usage of one (family, effort) pair.
type UsageEntry struct {
	Pair
	Tally
	// UnpricedModels lists the model ids of unbilled calls that have no price-table rate, so cost no dollars.
	UnpricedModels []string `json:"unpriced_models,omitempty"`
	// UntieredModels lists the model ids of unbilled aggregated records priced at the base rate although the rate
	// has a long-prompt tier.
	UntieredModels []string `json:"untiered_models,omitempty"`
	// UnpricedCalls lists, as "model: reason", unbilled calls whose model has a rate but whose speed or inference
	// geo has no price in the table, so cost no dollars.
	UnpricedCalls []string `json:"unpriced_calls,omitempty"`
	// PassedOnly marks a pair taken from a cloud spawn's call arguments: checked against the expectation but never
	// costed, because the spawn has no local usage.
	PassedOnly bool `json:"passed_only,omitempty"`
}

// pool sums calls into one entry per (family, effort), sorted by family then effort.
func pool(pricing rules.Pricing, records []UsageRecord) []UsageEntry {
	calls := make([]UsageEntry, 0, len(records))
	for _, u := range records {
		calls = append(calls, callEntry(pricing, u))
	}
	return merge(calls)
}

// callEntry is the usage entry of one call.
func callEntry(pricing rules.Pricing, u UsageRecord) UsageEntry {
	priced := callCost(pricing, u)
	calls := u.CallCount()
	entry := UsageEntry{
		Pair: Pair{Family: pairName(u.Model), Effort: u.Effort},
		Tally: Tally{
			Calls: calls, Cost: priced.cost, TableCost: priced.table, Premium: u.Premium,
			BilledCalls: calls * boolCount(u.Billed()),
		},
	}
	name := cmp.Or(u.Model, unknownModel)
	switch {
	case priced.unpricedTerms != "":
		entry.UnpricedCalls = []string{name + ": " + priced.unpricedTerms}
	case !priced.priced:
		entry.UnpricedModels = []string{name}
	}
	if priced.untiered {
		entry.UntieredModels = []string{name}
	}
	return entry
}

// merge pools entries of several lookups into one entry per pair.
func merge(groups ...[]UsageEntry) []UsageEntry {
	byPair := map[Pair]*UsageEntry{}
	for _, group := range groups {
		for _, u := range group {
			entry := byPair[u.Pair]
			if entry == nil {
				entry = &UsageEntry{Pair: u.Pair}
				byPair[u.Pair] = entry
			}
			entry.add(u.Tally)
			entry.UnpricedModels = addAllSorted(entry.UnpricedModels, u.UnpricedModels)
			entry.UntieredModels = addAllSorted(entry.UntieredModels, u.UntieredModels)
			entry.UnpricedCalls = addAllSorted(entry.UnpricedCalls, u.UnpricedCalls)
		}
	}
	out := make([]UsageEntry, 0, len(byPair))
	for _, entry := range byPair {
		out = append(out, *entry)
	}
	slices.SortFunc(out, func(a, b UsageEntry) int { return comparePairs(a.Pair, b.Pair) })
	return out
}

// addSorted inserts s into the sorted set list.
// addAllSorted adds each of values to the sorted list once.
func addAllSorted(list, values []string) []string {
	for _, v := range values {
		list = addSorted(list, v)
	}
	return list
}

func addSorted(list []string, s string) []string {
	i, found := slices.BinarySearch(list, s)
	if found {
		return list
	}
	return slices.Insert(list, i, s)
}

func comparePairs(a, b Pair) int {
	return cmp.Or(cmp.Compare(a.Family, b.Family), cmp.Compare(a.Effort, b.Effort))
}

// sumOf is the combined tally of entries.
func sumOf(entries []UsageEntry) Tally {
	var t Tally
	for _, u := range entries {
		t.add(u.Tally)
	}
	return t
}
