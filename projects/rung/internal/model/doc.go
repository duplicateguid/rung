// Package model holds rung's domain types: the selection request (Descriptor), the selection result (Response) and
// the enums both use.
//
// Every enum is a named string type that rejects unknown values when decoded (UnmarshalText, used by both JSON and
// YAML) and lists its values through EnumValues for schema generation. Descriptors are decoded strictly with
// DecodeDescriptors and checked with Validate; both return *ValidationError located by a JSON path such as
// `$[3].user_override`.
package model
