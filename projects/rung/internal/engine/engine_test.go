package engine

import (
	"errors"
	"testing"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

func TestSelectIsAStub(t *testing.T) {
	_, err := Select(model.Descriptor{}, &rules.Rules{})
	if !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("Select error = %v, want ErrNotImplemented", err)
	}
}
