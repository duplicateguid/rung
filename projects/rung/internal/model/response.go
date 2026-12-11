package model

import (
	"bytes"
	"encoding/json"
	"fmt"
	"unicode/utf8"
)

// Response is the selection for one descriptor. Field order, names and omission match the Python selector's output
// exactly: the 14 base fields are always present (null when unset, marked nullable for schema generation; model_id
// is always null); target and selected_family follow rationale only under a target (see engine.ApplyTarget); the
// review-loop fields follow them only for pattern=review_loop; review_policy comes last, only when the matched rule
// carries one.
type Response struct {
	ID                        string    `json:"id"`
	Pattern                   Pattern   `json:"pattern"`
	Profile                   *Profile  `json:"profile" jsonschema:"nullable"`
	ModelFamily               *Family   `json:"model_family" jsonschema:"nullable"`
	ModelID                   *string   `json:"model_id" jsonschema:"type=null" jsonschema_description:"Always null: the model id is resolved by the caller."`
	Effort                    *Effort   `json:"effort" jsonschema:"nullable"`
	LoopCap                   int       `json:"loop_cap" jsonschema:"minimum=0"`
	RequiresIndependentReview bool      `json:"requires_independent_review"`
	NextOnFailure             *Next     `json:"next_on_failure" jsonschema:"nullable"`
	Unit                      *Unit     `json:"unit" jsonschema:"nullable"`
	PRTarget                  *string   `json:"pr_target" jsonschema:"nullable"`
	ExecutionLocation         *Location `json:"execution_location" jsonschema:"nullable"`
	Rule                      string    `json:"rule"`
	Rationale                 string    `json:"rationale"`

	// Target fields, set only when a target is in effect, so that a response without one matches the Python
	// selector's. SelectedFamily is the family the rules chose, present only when the target mapped it to another.
	Target         *string `json:"target,omitempty" jsonschema:"nullable" jsonschema_description:"The agent tool whose family mapping applies; absent (or null) without one."`
	SelectedFamily *Family `json:"selected_family,omitempty" jsonschema_description:"The family the rules selected, present only when the target mapped it to another model_family."`

	// Review-loop fields (pattern=review_loop only).
	Coordinator   *Coordinator `json:"coordinator,omitempty"`
	Steps         []Step       `json:"steps,omitempty"`
	MaxCycles     *int         `json:"max_cycles,omitempty" jsonschema:"minimum=0"`
	ClosingReview *bool        `json:"closing_review,omitempty"`
	OnExhausted   *Pattern     `json:"on_exhausted,omitempty"`

	// ReviewPolicy is set when the matched rule carries a review policy.
	ReviewPolicy *ReviewPolicy `json:"review_policy,omitempty"`
}

// Coordinator is the session that runs a review loop.
type Coordinator struct {
	Profile     Profile `json:"profile"`
	ModelFamily Family  `json:"model_family"`
	Effort      Effort  `json:"effort"`
	Persona     string  `json:"persona"`
}

// Step is one role of a review loop. Agent and FreshContext are set for the review step.
type Step struct {
	Step         StepKind `json:"step"`
	Profile      Profile  `json:"profile"`
	ModelFamily  Family   `json:"model_family"`
	Effort       Effort   `json:"effort"`
	Unit         Unit     `json:"unit"`
	Agent        string   `json:"agent,omitempty"`
	FreshContext *bool    `json:"fresh_context,omitempty"`
}

// Role is a model assignment inside a review policy. Agent is set for the reviewer.
type Role struct {
	Profile     Profile `json:"profile"`
	ModelFamily Family  `json:"model_family"`
	Effort      Effort  `json:"effort"`
	Agent       string  `json:"agent,omitempty"`
}

// ReviewPolicy is the independent review attached to a single implementer.
type ReviewPolicy struct {
	Reviewer     Role    `json:"reviewer"`
	Fix          Role    `json:"fix"`
	MaxFixRounds int     `json:"max_fix_rounds" jsonschema:"minimum=0"`
	OnUnresolved Pattern `json:"on_unresolved"`
}

// jsonIndent is the indent the Python selector prints with (json.dumps(indent=2)).
const jsonIndent = "  "

// MarshalJSON renders v the way Python's json.dumps(v, indent=2) does: two-space indent, ", " never used inside
// lines, no HTML escaping, and DEL and every non-ASCII character escaped as \uXXXX (surrogate pairs above U+FFFF),
// as ensure_ascii does. Outputs that must be byte-identical with the Python selector go through this.
func MarshalJSON(v any) ([]byte, error) {
	out, err := MarshalJSONUnicode(v)
	if err != nil {
		return nil, err
	}
	return escapeNonASCII(out), nil
}

// MarshalJSONUnicode is MarshalJSON without the ASCII escaping: Python's json.dumps(v, indent=2,
// ensure_ascii=False), which the plan renderer's JSON output uses.
func MarshalJSONUnicode(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", jsonIndent)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// asciiDEL is the one ASCII character ensure_ascii escapes that encoding/json writes raw.
const asciiDEL = 0x7f

// escapeNonASCII rewrites DEL and non-ASCII runes as \uXXXX. Valid JSON only carries them inside strings, so a
// byte-level pass is safe.
func escapeNonASCII(b []byte) []byte {
	if !bytes.ContainsFunc(b, func(r rune) bool { return r >= asciiDEL }) {
		return b
	}
	out := make([]byte, 0, len(b)+len(b)/4)
	for len(b) > 0 {
		r, size := utf8.DecodeRune(b)
		b = b[size:]
		out = appendRune(out, r)
	}
	return out
}

const surrogateBase = 0x10000

func appendRune(out []byte, r rune) []byte {
	switch {
	case r < asciiDEL:
		return append(out, byte(r))
	case r < surrogateBase:
		return fmt.Appendf(out, `\u%04x`, r)
	default:
		r -= surrogateBase
		return fmt.Appendf(out, `\u%04x\u%04x`, 0xD800+(r>>10), 0xDC00+(r&0x3FF))
	}
}
