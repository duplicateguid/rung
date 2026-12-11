package render

import (
	"bytes"
	"encoding/json"
)

// JSON is the plan as Python's json.dumps(indent=2, ensure_ascii=False) prints it: non-ASCII text stays as is.
// (model.MarshalJSON, which escapes it, is for the selection responses.)
func (p Plan) JSON() ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(p); err != nil {
		return nil, err
	}
	return rawLineSeparators(bytes.TrimSuffix(buf.Bytes(), []byte("\n"))), nil
}

// escapedLineSeparator is one of the six-byte escapes below; both have its length.
const escapedLineSeparator = "\\u2028"

// lineSeparators maps the escapes encoding/json always writes, but Python leaves raw, to the characters.
var lineSeparators = map[string]string{
	escapedLineSeparator: string(rune(0x2028)),
	"\\u2029":            string(rune(0x2029)),
}

const unicodeEscapeLen = len(escapedLineSeparator)

// rawLineSeparators walks the escapes in order, so an escaped backslash followed by "u2028" is left alone.
func rawLineSeparators(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for {
		i := bytes.IndexByte(b, '\\')
		if i < 0 {
			return append(out, b...)
		}
		out, b = append(out, b[:i]...), b[i:]
		n := 2
		if raw, ok := lineSeparators[string(b[:min(unicodeEscapeLen, len(b))])]; ok {
			out, n = append(out, raw...), unicodeEscapeLen
		} else {
			out = append(out, b[:n]...)
		}
		b = b[n:]
	}
}
