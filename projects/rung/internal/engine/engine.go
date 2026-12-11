// Package engine selects the pattern, profile, model family and effort for a descriptor by interpreting the rules
// config. It is a port of the Python selector; outputs, rationale strings included, match it exactly.
package engine

import (
	"errors"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

// ErrNotImplemented is returned until the selection engine lands.
var ErrNotImplemented = errors.New("engine: selection is not implemented yet")

// Select returns the selection for one descriptor under r. The descriptor must already be decoded and validated
// (model.DecodeDescriptors) and r validated (rules.Rules.Validate); defaults are applied here.
func Select(d model.Descriptor, r *rules.Rules) (model.Response, error) {
	_, _ = d, r
	return model.Response{}, ErrNotImplemented
}
