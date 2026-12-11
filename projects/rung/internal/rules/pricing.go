package rules

import (
	"regexp"
	"slices"
	"strings"
)

// Pricing is the audit's price table: rates in US dollars per million tokens, and an ordered list mapping model ids
// to a rate. A model id that no entry matches is unpriced (its calls are costed only from billed amounts).
type Pricing struct {
	Rates  map[string]Rate `json:"rates" yaml:"rates"`
	Models []ModelPrice    `json:"models" yaml:"models"`
}

// Rate is a price row in US dollars per million tokens. The cache-write rates are optional: zero (or absent) means
// cache writes are priced at the Input rate. LongPrompt, when set, replaces every rate for a call whose prompt is
// longer than its threshold.
type Rate struct {
	Input        float64   `json:"input" yaml:"input" jsonschema:"minimum=0"`
	CachedInput  float64   `json:"cached_input" yaml:"cached_input" jsonschema:"minimum=0"`
	Output       float64   `json:"output" yaml:"output" jsonschema:"minimum=0"`
	CacheWrite5m float64   `json:"cache_write_5m,omitempty" yaml:"cache_write_5m,omitempty" jsonschema:"minimum=0"`
	CacheWrite1h float64   `json:"cache_write_1h,omitempty" yaml:"cache_write_1h,omitempty" jsonschema:"minimum=0"`
	LongPrompt   *RateTier `json:"long_prompt,omitempty" yaml:"long_prompt,omitempty"`
}

// RateTier is the price of a call whose prompt is longer than AboveInputTokens. The prompt counts every input
// token of the call: uncached input, cache reads and both kinds of cache writes. Rates are in US dollars per
// million tokens; absent cache-write rates mean the tier's Input rate.
type RateTier struct {
	AboveInputTokens int64   `json:"above_input_tokens" yaml:"above_input_tokens" jsonschema:"minimum=1"`
	Input            float64 `json:"input" yaml:"input" jsonschema:"minimum=0"`
	CachedInput      float64 `json:"cached_input" yaml:"cached_input" jsonschema:"minimum=0"`
	Output           float64 `json:"output" yaml:"output" jsonschema:"minimum=0"`
	CacheWrite5m     float64 `json:"cache_write_5m,omitempty" yaml:"cache_write_5m,omitempty" jsonschema:"minimum=0"`
	CacheWrite1h     float64 `json:"cache_write_1h,omitempty" yaml:"cache_write_1h,omitempty" jsonschema:"minimum=0"`
}

// ForPrompt is the rate that applies to one call with promptTokens input tokens (cache reads and writes included):
// the long-prompt tier above its threshold, else the row itself without its tier.
func (r Rate) ForPrompt(promptTokens int64) Rate {
	tier := r.LongPrompt
	if tier == nil || promptTokens <= tier.AboveInputTokens {
		r.LongPrompt = nil
		return r
	}
	return Rate{
		Input: tier.Input, CachedInput: tier.CachedInput, Output: tier.Output,
		CacheWrite5m: tier.CacheWrite5m, CacheWrite1h: tier.CacheWrite1h,
	}
}

// ModelPrice maps model ids matching Match (a regular expression, tested against the lower-cased id) to the rate
// named Rate. The first matching entry wins.
type ModelPrice struct {
	Match string `json:"match" yaml:"match"`
	Rate  string `json:"rate" yaml:"rate"`
}

// RateFor returns the rate key and rate for a model id, or ok=false when the model is unpriced. Entries whose
// pattern does not compile are skipped (Validate rejects them at load).
func (p Pricing) RateFor(modelID string) (key string, rate Rate, ok bool) {
	id := strings.ToLower(modelID)
	for _, m := range p.Models {
		re, err := regexp.Compile(m.Match)
		if err != nil || !re.MatchString(id) {
			continue
		}
		rate, ok = p.Rates[m.Rate]
		return m.Rate, rate, ok
	}
	return "", Rate{}, false
}

// RateKeys lists the rate keys in sorted order.
func (p Pricing) RateKeys() []string {
	keys := make([]string, 0, len(p.Rates))
	for k := range p.Rates {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
