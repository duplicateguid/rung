package model

import (
	"fmt"
	"strings"
)

// RootPath is the JSON path of a top-level document.
const RootPath = "$"

// ValidationError is an input or configuration error located by a path such as `$[3].user_override` or
// `rules.ladder.P0.escalates_to`. Every decode and Validate error in model and rules is one, so a caller can map it
// to the invalid-input exit code with errors.As.
type ValidationError struct {
	Path    string
	Message string
}

// Error renders "path: message".
func (e *ValidationError) Error() string { return e.Path + ": " + e.Message }

// Invalid builds a *ValidationError at path.
func Invalid(path, format string, args ...any) error {
	return &ValidationError{Path: path, Message: fmt.Sprintf(format, args...)}
}

// IndexPath appends an array index to path: IndexPath("$", 3) is "$[3]".
func IndexPath(path string, i int) string { return fmt.Sprintf("%s[%d]", path, i) }

// FieldPath appends a field name to path: FieldPath("$[3]", "user_override") is "$[3].user_override".
func FieldPath(path, name string) string { return path + "." + name }

// CheckEnum returns a *ValidationError at path when v is not one of its type's values.
func CheckEnum[T interface {
	~string
	Enum
	Valid() bool
}](path string, v T) error {
	if v.Valid() {
		return nil
	}
	return Invalid(path, "%q is not one of: %s", string(v), joinValues(v.EnumValues()))
}

// listSeparator joins allowed values and field names in error messages.
const listSeparator = ", "

func joinValues(values []string) string { return strings.Join(values, listSeparator) }
