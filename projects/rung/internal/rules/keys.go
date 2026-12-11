package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"

	"go.yaml.in/yaml/v3"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

// rulesWire is Rules without its unmarshal methods.
type rulesWire Rules

// UnmarshalJSON checks the document's keys with CheckKeys, then decodes it.
func (r *Rules) UnmarshalJSON(b []byte) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var raw any
	if err := dec.Decode(&raw); err != nil {
		return err
	}
	if err := CheckKeys(raw); err != nil {
		return err
	}
	return json.Unmarshal(b, (*rulesWire)(r))
}

// UnmarshalYAML checks the document's keys with CheckKeys, then decodes it. The key check does not depend on the
// decoder's KnownFields setting, which yaml.v3 does not pass on to custom unmarshalers.
func (r *Rules) UnmarshalYAML(node *yaml.Node) error {
	var raw any
	if err := node.Decode(&raw); err != nil {
		return err
	}
	if err := CheckKeys(raw); err != nil {
		return err
	}
	return node.Decode((*rulesWire)(r))
}

// CheckKeys checks a generically decoded rules document (maps, slices and scalars, as encoding/json or yaml.v3
// produce for `any`) against the Rules types: every required key is present, no unknown key appears and no key,
// required or optional, is null, at every level. A null would otherwise decode as false, 0 or an empty list. A loader that merges whole sections from several files can call it on the merged document; decoding into
// Rules calls it anyway. Value types are left to decoding.
func CheckKeys(raw any) error {
	return checkStructKeys(RootPath, raw, reflect.TypeFor[Rules]())
}

var (
	jsonUnmarshaler = reflect.TypeFor[json.Unmarshaler]()
	yamlUnmarshaler = reflect.TypeFor[yaml.Unmarshaler]()
	// obsoleteYAMLUnmarshaler is the yaml.v2-style interface Value implements.
	obsoleteYAMLUnmarshaler = reflect.TypeFor[interface {
		UnmarshalYAML(func(any) error) error
	}]()
)

func decodesItself(t reflect.Type) bool {
	p := reflect.PointerTo(t)
	return p.Implements(jsonUnmarshaler) || p.Implements(yamlUnmarshaler) || p.Implements(obsoleteYAMLUnmarshaler)
}

func checkKeys(path string, raw any, t reflect.Type) error {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if decodesItself(t) {
		return nil
	}
	switch t.Kind() {
	case reflect.Struct:
		return checkStructKeys(path, raw, t)
	case reflect.Slice:
		return checkItemKeys(path, raw, t.Elem())
	case reflect.Map:
		return checkEntryKeys(path, raw, t.Elem())
	default:
		return nil
	}
}

func checkStructKeys(path string, raw any, t reflect.Type) error {
	m, ok := asMap(raw)
	if !ok {
		return model.Invalid(path, "expected a mapping, got %s", describe(raw))
	}
	fields := model.StructFields(t)
	for _, f := range fields {
		if _, ok := m[f.Name]; f.Required && !ok {
			return model.Invalid(path, "missing required key '%s'", f.Name)
		}
	}
	if err := model.CheckKnownKeys(path, slices.Collect(maps.Keys(m)), model.FieldNames(fields)); err != nil {
		return err
	}
	for _, f := range fields {
		if v, ok := m[f.Name]; ok {
			if err := checkValue(model.FieldPath(path, f.Name), v, t.Field(f.Index).Type); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkValue checks the value of a key that is present.
func checkValue(path string, raw any, t reflect.Type) error {
	if raw == nil {
		return model.Invalid(path, "must not be null")
	}
	return checkKeys(path, raw, t)
}

func checkItemKeys(path string, raw any, elem reflect.Type) error {
	items, ok := raw.([]any)
	if !ok {
		return nil
	}
	for i, item := range items {
		if err := checkKeys(model.IndexPath(path, i), item, elem); err != nil {
			return err
		}
	}
	return nil
}

func checkEntryKeys(path string, raw any, elem reflect.Type) error {
	m, ok := asMap(raw)
	if !ok {
		return nil
	}
	for _, k := range slices.Sorted(maps.Keys(m)) {
		if err := checkKeys(model.FieldPath(path, k), m[k], elem); err != nil {
			return err
		}
	}
	return nil
}

// asMap accepts both map shapes a generic decode produces (yaml.v3 uses map[any]any for non-string keys).
func asMap(raw any) (map[string]any, bool) {
	switch m := raw.(type) {
	case map[string]any:
		return m, true
	case map[any]any:
		out := make(map[string]any, len(m))
		for k, v := range m {
			out[fmt.Sprint(k)] = v
		}
		return out, true
	}
	return nil, false
}

func describe(raw any) string {
	if raw == nil {
		return "null"
	}
	return fmt.Sprintf("%T", raw)
}
