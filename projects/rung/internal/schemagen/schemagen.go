// Package schemagen generates the JSON schemas of the selection request, the response and the user config file from
// the Go types. The generated documents are committed under schemas/ and a test fails when they are stale.
//
// The schemas describe shape: keys, types, enum values and the forms of the custom decoders. Cross-field and
// cross-reference rules (for example that a rule's profile is a ladder key) stay with the Go validators.
package schemagen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/invopop/jsonschema"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

// Name identifies a schema.
type Name string

// Schema names, as `rung schema <name>` takes them.
const (
	Request  Name = "request"
	Response Name = "response"
	Config   Name = "config"
)

var names = []Name{Request, Response, Config}

// EnumValues lists every schema name.
func (Name) EnumValues() []string { return model.EnumStrings(names) }

const (
	fileSuffix = ".schema.json"
	fileMode   = 0o644
	indent     = "  "

	typeString = "string"
	typeObject = "object"

	propPattern = "pattern"

	keyAll      = "all"
	keyAny      = "any"
	keyField    = "field"
	keyOp       = "op"
	keyValue    = "value"
	keyValueRef = "value_ref"
	keyTargets  = "targets"
)

// FileName is the file a schema is committed as under schemas/.
func (n Name) FileName() string { return string(n) + fileSuffix }

// Generate returns the schema called name as indented JSON ending in a newline.
func Generate(name Name) ([]byte, error) {
	s, err := build(name)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", indent)
	if err := enc.Encode(s); err != nil {
		return nil, fmt.Errorf("encode %s schema: %w", name, err)
	}
	return buf.Bytes(), nil
}

// WriteAll generates every schema into dir, which must exist.
func WriteAll(dir string) error {
	for _, name := range names {
		data, err := Generate(name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, name.FileName()), data, fileMode); err != nil {
			return fmt.Errorf("write %s schema: %w", name, err)
		}
	}
	return nil
}

func build(name Name) (*jsonschema.Schema, error) {
	switch name {
	case Request:
		return requestSchema(), nil
	case Response:
		return reflectSchema(reflect.TypeFor[model.Response](), "rung selection response"), nil
	case Config:
		return configSchema(), nil
	}
	_, err := model.ParseEnum("schema", names, string(name))
	return nil, err
}

var enumType = reflect.TypeFor[model.Enum]()

// mapEnum renders every enum type as a string restricted to its values.
func mapEnum(t reflect.Type) *jsonschema.Schema {
	if !t.Implements(enumType) {
		return nil
	}
	return enumSchema(t)
}

func enumSchema(t reflect.Type) *jsonschema.Schema {
	values := reflect.Zero(t).Interface().(model.Enum).EnumValues()
	return &jsonschema.Schema{Type: typeString, Enum: anySlice(values)}
}

func anySlice(values []string) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}

func reflectSchema(t reflect.Type, title string) *jsonschema.Schema {
	r := &jsonschema.Reflector{Anonymous: true, ExpandedStruct: true, Mapper: mapEnum}
	s := r.ReflectFromType(t)
	s.Title = title
	return s
}

// requestSchema describes one descriptor object.
func requestSchema() *jsonschema.Schema {
	s := reflectSchema(reflect.TypeFor[model.Descriptor](), "rung selection request")
	narrowOverridePattern(s.Definitions)
	return s
}

// configSchema describes the user config file. Its top-level sections are all optional because the file replaces
// whole default sections; a section that is present must be complete.
func configSchema() *jsonschema.Schema {
	t := reflect.TypeFor[rules.Rules]()
	s := reflectSchema(t, "rung config")
	s.Required = nil
	addKeyEnums(s, s.Definitions, t, map[reflect.Type]bool{})
	targets, _ := s.Properties.Get(keyTargets)
	targets.PropertyNames = &jsonschema.Schema{Type: typeString, Pattern: rules.TargetNamePattern}
	narrowOverridePattern(s.Definitions)
	setPredicateForms(s.Definitions[reflect.TypeFor[rules.Predicate]().Name()])
	return s
}

// narrowOverridePattern limits user_override.pattern to the patterns UserOverride accepts.
func narrowOverridePattern(defs jsonschema.Definitions) {
	override := defs[reflect.TypeFor[model.UserOverride]().Name()]
	prop, _ := override.Properties.Get(propPattern)
	prop.Enum = slices.DeleteFunc(prop.Enum, func(v any) bool {
		o := model.UserOverride{Pattern: model.Pattern(v.(string))}
		return o.ValidateAt(model.RootPath) != nil
	})
}

// addKeyEnums restricts the keys of every enum-keyed map reachable from struct type t, whose schema is s. The
// reflector describes map values only.
func addKeyEnums(s *jsonschema.Schema, defs jsonschema.Definitions, t reflect.Type, seen map[reflect.Type]bool) {
	seen[t] = true
	for _, f := range model.StructFields(t) {
		ft := t.Field(f.Index).Type
		if ft.Kind() == reflect.Map && ft.Key().Implements(enumType) {
			prop, _ := s.Properties.Get(f.Name)
			prop.PropertyNames = enumSchema(ft.Key())
		}
		elem := elementType(ft)
		if def, ok := defs[elem.Name()]; ok && elem.Kind() == reflect.Struct && !seen[elem] && def.Type == typeObject {
			addKeyEnums(def, defs, elem, seen)
		}
	}
}

// elementType strips pointers, slices and maps from t.
func elementType(t reflect.Type) reflect.Type {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Map {
		t = t.Elem()
	}
	return t
}

// setPredicateForms requires a predicate to be exactly one of all, any or a field/op leaf.
func setPredicateForms(s *jsonschema.Schema) {
	leaf := []string{keyField, keyOp, keyValue, keyValueRef}
	s.OneOf = []*jsonschema.Schema{
		predicateForm([]string{keyAll}, append([]string{keyAny}, leaf...)),
		predicateForm([]string{keyAny}, append([]string{keyAll}, leaf...)),
		predicateForm([]string{keyField, keyOp}, []string{keyAll, keyAny}),
	}
}

func predicateForm(required, forbidden []string) *jsonschema.Schema {
	not := make([]*jsonschema.Schema, len(forbidden))
	for i, key := range forbidden {
		not[i] = &jsonschema.Schema{Required: []string{key}}
	}
	return &jsonschema.Schema{
		Title:    strings.Join(required, "/"),
		Required: required,
		Not:      &jsonschema.Schema{AnyOf: not},
	}
}
