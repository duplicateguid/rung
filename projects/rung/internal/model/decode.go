package model

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
)

// JSON kind names used in decode errors (the JSON Schema type names).
const (
	kindObject  = "object"
	kindArray   = "array"
	kindString  = "string"
	kindBoolean = "boolean"
	kindInteger = "integer"
	kindNumber  = "number"
	kindNull    = "null"
)

const (
	jsonTagOmitEmpty = "omitempty"
	jsonTagOmitZero  = "omitzero"
)

// unknownFields says what an object decode does with a key the struct does not declare.
type unknownFields int

const (
	rejectUnknown unknownFields = iota
	dropUnknown
)

// DecodeDescriptors strictly decodes one descriptor object or an array of them. isList reports which form the
// input used. Every item is decoded with unknown fields rejected, then validated with ValidateAt; errors are
// *ValidationError located at "$" or "$[i]".
func DecodeDescriptors(data []byte) (descs []Descriptor, isList bool, err error) {
	return decodeDescriptors(data, rejectUnknown)
}

// DecodeAnnotatedDescriptors is DecodeDescriptors for blocks files that carry annotations beside the request
// fields (for example resolved_model or pr, as the audit reads them): unknown top-level keys of each descriptor are
// dropped, while every declared field, nested objects included, is decoded and validated as strictly as ever.
func DecodeAnnotatedDescriptors(data []byte) (descs []Descriptor, isList bool, err error) {
	return decodeDescriptors(data, dropUnknown)
}

func decodeDescriptors(data []byte, unknown unknownFields) (descs []Descriptor, isList bool, err error) {
	var raw json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, false, Invalid(RootPath, "invalid JSON: %v", err)
	}
	switch jsonKind(raw) {
	case kindObject:
		d, err := decodeDescriptor(raw, RootPath, unknown)
		if err != nil {
			return nil, false, err
		}
		return []Descriptor{d}, false, nil
	case kindArray:
		descs, err := decodeDescriptorList(raw, unknown)
		return descs, true, err
	}
	return nil, false, Invalid(RootPath, "expected object or array, got %s", jsonKind(raw))
}

func decodeDescriptorList(raw json.RawMessage, unknown unknownFields) ([]Descriptor, error) {
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, Invalid(RootPath, "invalid JSON: %v", err)
	}
	descs := make([]Descriptor, 0, len(items))
	for i, item := range items {
		d, err := decodeDescriptor(item, IndexPath(RootPath, i), unknown)
		if err != nil {
			return nil, err
		}
		descs = append(descs, d)
	}
	return descs, nil
}

// DecodeDescriptor strictly decodes one descriptor object located at path, then validates it.
func DecodeDescriptor(data []byte, path string) (Descriptor, error) {
	return decodeDescriptor(data, path, rejectUnknown)
}

func decodeDescriptor(data []byte, path string, unknown unknownFields) (Descriptor, error) {
	var d Descriptor
	if err := decodeObject(data, reflect.ValueOf(&d).Elem(), path, unknown); err != nil {
		return Descriptor{}, err
	}
	return d, d.ValidateAt(path)
}

// DecodeStrict decodes the JSON object data into the struct dst points to. Unlike encoding/json it rejects unknown
// fields at every level (DisallowUnknownFields), missing required fields (those without omitempty), nulls (except in a
// required pointer field) and mistyped values, and reports each as a *ValidationError at the field's path, listing the allowed fields or values.
func DecodeStrict(data []byte, dst any, path string) error {
	v := reflect.ValueOf(dst)
	if v.Kind() != reflect.Pointer || v.Elem().Kind() != reflect.Struct {
		return Invalid(path, "decode target must be a pointer to a struct, got %T", dst)
	}
	return decodeObject(data, v.Elem(), path, rejectUnknown)
}

// StructField is a struct field as JSON sees it.
type StructField struct {
	// Name is the JSON key.
	Name string
	// Index is the field's index in the struct.
	Index int
	// Required is set for a field tagged without omitempty or omitzero.
	Required bool
}

// StructFields lists the JSON-visible fields of struct type t in declaration order: exported, not tagged "-", named
// by their json tag (or the Go name), required unless tagged omitempty or omitzero.
func StructFields(t reflect.Type) []StructField {
	var fields []StructField
	for i := range t.NumField() {
		f := t.Field(i)
		name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
		if !f.IsExported() || name == "-" {
			continue
		}
		if name == "" {
			name = f.Name
		}
		optional := slices.ContainsFunc(strings.Split(opts, ","), func(o string) bool {
			return o == jsonTagOmitEmpty || o == jsonTagOmitZero
		})
		fields = append(fields, StructField{Name: name, Index: i, Required: !optional})
	}
	return fields
}

// FieldNames lists the JSON names of fields.
func FieldNames(fields []StructField) []string {
	names := make([]string, len(fields))
	for i, f := range fields {
		names[i] = f.Name
	}
	return names
}

// nullable reports whether the field accepts null: a required pointer field, which always appears and is null when
// unset (the Response's base fields). Optional pointer fields are omitted instead, so null is a type error there.
func nullable(f StructField, v reflect.Value) bool {
	return f.Required && v.Field(f.Index).Kind() == reflect.Pointer
}

func dropUndeclared(obj map[string]json.RawMessage, fields []StructField) {
	names := FieldNames(fields)
	for k := range obj {
		if !slices.Contains(names, k) {
			delete(obj, k)
		}
	}
}

func decodeObject(data []byte, v reflect.Value, path string, unknown unknownFields) error {
	if kind := jsonKind(data); kind != kindObject {
		return Invalid(path, "expected %s, got %s", kindObject, kind)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil {
		return Invalid(path, "invalid JSON: %v", err)
	}
	fields := StructFields(v.Type())
	if unknown == dropUnknown {
		dropUndeclared(obj, fields)
	}
	if err := checkFieldNames(obj, fields, path); err != nil {
		return err
	}
	for _, f := range fields {
		raw, ok := obj[f.Name]
		if !ok {
			continue
		}
		if nullable(f, v) && jsonKind(raw) == kindNull {
			continue
		}
		if err := decodeValue(raw, v.Field(f.Index), FieldPath(path, f.Name)); err != nil {
			return err
		}
	}
	return nil
}

func checkFieldNames(obj map[string]json.RawMessage, fields []StructField, path string) error {
	for _, f := range fields {
		if _, ok := obj[f.Name]; f.Required && !ok {
			return Invalid(path, "missing required field '%s'", f.Name)
		}
	}
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	return CheckKnownKeys(path, keys, FieldNames(fields))
}

// CheckKnownKeys rejects the first (in sorted order) of keys that is not in allowed, listing the allowed names.
func CheckKnownKeys(path string, keys, allowed []string) error {
	for _, k := range slices.Sorted(slices.Values(keys)) {
		if !slices.Contains(allowed, k) {
			return Invalid(path, "unexpected field '%s'; allowed fields: %s", k, joinValues(allowed))
		}
	}
	return nil
}

func decodeValue(raw json.RawMessage, v reflect.Value, path string) error {
	if jsonKind(raw) == kindNull {
		return Invalid(path, "expected %s, got %s", expectedKind(v.Type()), kindNull)
	}
	switch v.Kind() {
	case reflect.Pointer:
		elem := reflect.New(v.Type().Elem())
		if err := decodeValue(raw, elem.Elem(), path); err != nil {
			return err
		}
		v.Set(elem)
		return nil
	case reflect.Struct:
		return decodeObject(raw, v, path, rejectUnknown)
	case reflect.Slice:
		return decodeSlice(raw, v, path)
	default:
		return decodeScalar(raw, v, path)
	}
}

func decodeSlice(raw json.RawMessage, v reflect.Value, path string) error {
	if kind := jsonKind(raw); kind != kindArray {
		return Invalid(path, "expected %s, got %s", kindArray, kind)
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return Invalid(path, "invalid JSON: %v", err)
	}
	out := reflect.MakeSlice(v.Type(), len(items), len(items))
	for i, item := range items {
		if err := decodeValue(item, out.Index(i), IndexPath(path, i)); err != nil {
			return err
		}
	}
	v.Set(out)
	return nil
}

func decodeScalar(raw json.RawMessage, v reflect.Value, path string) error {
	want, got := expectedKind(v.Type()), jsonKind(raw)
	if !compatibleKinds(want, got) {
		return Invalid(path, "expected %s, got %s", want, got)
	}
	err := json.Unmarshal(raw, v.Addr().Interface())
	if err == nil {
		return nil
	}
	var enumErr *EnumError
	if errors.As(err, &enumErr) {
		return Invalid(path, "%q is not one of: %s", enumErr.Value, joinValues(enumErr.Allowed))
	}
	return Invalid(path, "cannot decode %s %s as %s", got, string(raw), want)
}

// compatibleKinds lets an integer or number literal reach any numeric field; json.Unmarshal then rejects a
// fraction for an integer field.
func compatibleKinds(want, got string) bool {
	numeric := func(k string) bool { return k == kindInteger || k == kindNumber }
	return want == got || (numeric(want) && numeric(got))
}

// expectedKind is the JSON kind a Go type decodes from.
func expectedKind(t reflect.Type) string {
	switch t.Kind() {
	case reflect.Pointer:
		return expectedKind(t.Elem())
	case reflect.Struct, reflect.Map:
		return kindObject
	case reflect.Slice, reflect.Array:
		return kindArray
	case reflect.Bool:
		return kindBoolean
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return kindInteger
	case reflect.Float32, reflect.Float64:
		return kindNumber
	default:
		return kindString
	}
}

// jsonKind names the kind of a syntactically valid JSON value; integral numbers are "integer".
func jsonKind(raw []byte) string {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return kindNull
	}
	switch raw[0] {
	case '{':
		return kindObject
	case '[':
		return kindArray
	case '"':
		return kindString
	case 't', 'f':
		return kindBoolean
	case 'n':
		return kindNull
	}
	if bytes.ContainsAny(raw, ".eE") {
		return kindNumber
	}
	return kindInteger
}
