package audit

import (
	"strings"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

// familyMarker maps a substring of a lower-cased model id to its family. The first marker found wins.
type familyMarker struct {
	marker string
	family model.Family
}

var familyMarkers = []familyMarker{
	{"haiku", model.FamilyHaiku},
	{"sonnet", model.FamilySonnet},
	{"opus", model.FamilyOpus},
	{"mai-code", model.FamilyMAI},
	{"mai-flash", model.FamilyMAI},
}

// FamilyOf maps a model id to its family; ok is false for a model of no known family (gpt-5.5, or an empty id).
func FamilyOf(modelID string) (family model.Family, ok bool) {
	id := strings.ToLower(modelID)
	for _, m := range familyMarkers {
		if strings.Contains(id, m.marker) {
			return m.family, true
		}
	}
	return "", false
}

// unknownModel stands in for a call whose model id the source did not record.
const unknownModel = "unknown-model"

// pairName is how a model id is grouped in pairs and totals: its family, else the id itself, else unknownModel.
func pairName(modelID string) string {
	if family, ok := FamilyOf(modelID); ok {
		return string(family)
	}
	if modelID == "" {
		return unknownModel
	}
	return modelID
}

// tokensPerRateUnit is the number of tokens a price-table rate is quoted for.
const tokensPerRateUnit = 1_000_000

// tableCost prices a call from a price-table rate. Cache reads, which InputTokens includes, are charged at the cached
// rate instead of the input rate; cache writes at their own rate, or the input rate when the table has none.
func tableCost(rate rules.Rate, u UsageRecord) float64 {
	cached := min(u.CacheReadTokens, u.InputTokens)
	write5m := orInput(rate.CacheWrite5m, rate.Input)
	write1h := orInput(rate.CacheWrite1h, rate.Input)
	dollars := float64(u.InputTokens-cached)*rate.Input +
		float64(cached)*rate.CachedInput +
		float64(u.CacheWrite5mTokens)*write5m +
		float64(u.CacheWrite1hTokens)*write1h +
		float64(u.OutputTokens)*rate.Output
	return dollars / tokensPerRateUnit
}

func orInput(rate, input float64) float64 {
	if rate == 0 {
		return input
	}
	return rate
}

// pricedCall is what one usage record costs.
type pricedCall struct {
	// cost is in dollars: the billed amount when the source recorded one, else the price-table estimate.
	cost float64
	// table is the price-table estimate (0 when unpriced).
	table float64
	// priced is false only for an unbilled record whose model has no price-table rate.
	priced bool
	// untiered is set for an unbilled aggregated record whose rate has a long-prompt tier: with no per-call prompt
	// length, it is priced at the base rate.
	untiered bool
	// unpricedTerms, set only on an unbilled record, says why the table has no price for the call's speed or
	// inference geo although it has a rate for its model.
	unpricedTerms string
}

// callCost prices one usage record. The call's speed and inference geo pick its rate and multiplier; a long-prompt
// tier applies per call, by that call's prompt length, and an aggregated record gets the base rate. A billed amount
// wins over all of these.
func callCost(pricing rules.Pricing, u UsageRecord) pricedCall {
	var out pricedCall
	key, rate, ok := pricing.RateFor(u.Model)
	if ok {
		out, ok = tablePrice(pricing, key, rate, u)
	}
	if u.BilledUSD != nil {
		return pricedCall{cost: *u.BilledUSD, table: out.table, priced: true}
	}
	out.cost, out.priced = out.table, ok
	return out
}

// tablePrice prices a call from the rate found for its model under key; ok is false when its speed or inference geo
// has no price in the table.
func tablePrice(pricing rules.Pricing, key string, rate rules.Rate, u UsageRecord) (out pricedCall, ok bool) {
	call, err := pricing.ForCall(key, rate, u.Speed, u.InferenceGeo)
	if err != nil {
		return pricedCall{unpricedTerms: err.Error()}, false
	}
	prompt := u.PromptTokens()
	out.untiered = u.Aggregated() && call.Rate.LongPrompt != nil
	if out.untiered {
		prompt = 0
	}
	out.table = tableCost(call.Rate.ForPrompt(prompt), u) * call.Multiplier
	return out, true
}
