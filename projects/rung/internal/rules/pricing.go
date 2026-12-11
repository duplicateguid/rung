package rules

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Pricing is the audit's price table: rates in US dollars per million tokens, an ordered list mapping model ids to
// a rate, and the per-call modifiers (speed and inference geography). A model id that no entry matches is unpriced
// (its calls are costed only from billed amounts).
type Pricing struct {
	Rates     map[string]Rate `json:"rates" yaml:"rates"`
	Models    []ModelPrice    `json:"models" yaml:"models"`
	Modifiers PriceModifiers  `json:"modifiers" yaml:"modifiers"`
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
	// Fast, when set, prices the model's fast-mode calls. A model without it has no fast-mode price.
	Fast *FastRate `json:"fast,omitempty" yaml:"fast,omitempty"`
}

// FastRate is the price of a fast-mode call, in US dollars per million tokens, for every prompt length: it replaces
// the row and any long-prompt tier. Absent cache-write rates mean the fast Input rate.
type FastRate struct {
	Input        float64 `json:"input" yaml:"input" jsonschema:"minimum=0"`
	CachedInput  float64 `json:"cached_input" yaml:"cached_input" jsonschema:"minimum=0"`
	Output       float64 `json:"output" yaml:"output" jsonschema:"minimum=0"`
	CacheWrite5m float64 `json:"cache_write_5m,omitempty" yaml:"cache_write_5m,omitempty" jsonschema:"minimum=0"`
	CacheWrite1h float64 `json:"cache_write_1h,omitempty" yaml:"cache_write_1h,omitempty" jsonschema:"minimum=0"`
}

// PriceModifiers names the speed and inference-geography values a usage record may carry. An empty value always
// means standard pricing; a value listed nowhere makes the call unpriced rather than priced at the standard rate.
type PriceModifiers struct {
	// StandardSpeeds are speed values priced at the row's own rates.
	StandardSpeeds []string `json:"standard_speeds" yaml:"standard_speeds"`
	// FastSpeeds are speed values priced at the row's fast rate.
	FastSpeeds []string `json:"fast_speeds" yaml:"fast_speeds"`
	// StandardGeos are inference-geography values that carry no surcharge.
	StandardGeos []string `json:"standard_geos" yaml:"standard_geos"`
	// Geos are inference-geography values that scale every token category by a multiplier, on the listed rates.
	Geos []GeoPrice `json:"geos" yaml:"geos"`
}

// GeoPrice scales the price of a call served in Geo by Multiplier, on the rate keys listed in Rates only. On any
// other rate, a call in Geo is unpriced.
type GeoPrice struct {
	Geo        string   `json:"geo" yaml:"geo"`
	Multiplier float64  `json:"multiplier" yaml:"multiplier" jsonschema:"exclusiveMinimum=0"`
	Rates      []string `json:"rates" yaml:"rates"`
}

// CallRate is the price of one call: the rate to apply and a multiplier on every token category.
type CallRate struct {
	Rate       Rate
	Multiplier float64
}

// ForCall applies a call's speed and inference geography to the rate found for its model under key. Fast mode
// replaces the row with its fast rate; a geography multiplier applies on top. An error, which names the reason,
// means the call cannot be priced from the table.
func (p Pricing) ForCall(key string, rate Rate, speed, geo string) (CallRate, error) {
	r, err := p.Modifiers.speedRate(key, rate, speed)
	if err != nil {
		return CallRate{}, err
	}
	m, err := p.Modifiers.geoMultiplier(key, geo)
	if err != nil {
		return CallRate{}, err
	}
	return CallRate{Rate: r, Multiplier: m}, nil
}

func (m PriceModifiers) speedRate(key string, rate Rate, speed string) (Rate, error) {
	switch {
	case speed == "" || slices.Contains(m.StandardSpeeds, speed):
		return rate, nil
	case !slices.Contains(m.FastSpeeds, speed):
		return Rate{}, fmt.Errorf("speed %q is not in the price table", speed)
	case rate.Fast == nil:
		return Rate{}, fmt.Errorf("rate %q has no fast-mode price", key)
	}
	f := rate.Fast
	return Rate{
		Input: f.Input, CachedInput: f.CachedInput, Output: f.Output,
		CacheWrite5m: f.CacheWrite5m, CacheWrite1h: f.CacheWrite1h,
	}, nil
}

func (m PriceModifiers) geoMultiplier(key, geo string) (float64, error) {
	if geo == "" || slices.Contains(m.StandardGeos, geo) {
		return 1, nil
	}
	i := slices.IndexFunc(m.Geos, func(g GeoPrice) bool { return g.Geo == geo })
	if i < 0 {
		return 0, fmt.Errorf("inference geo %q is not in the price table", geo)
	}
	if !slices.Contains(m.Geos[i].Rates, key) {
		return 0, fmt.Errorf("inference geo %q has no price for rate %q", geo, key)
	}
	return m.Geos[i].Multiplier, nil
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
