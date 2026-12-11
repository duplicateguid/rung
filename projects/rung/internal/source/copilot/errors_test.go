package copilot

import (
	"errors"
	"io/fs"
	"testing"
)

func TestSessionNotFoundIsNotExist(t *testing.T) {
	if !errors.Is(ErrSessionNotFound, fs.ErrNotExist) {
		t.Error("ErrSessionNotFound does not wrap fs.ErrNotExist")
	}
}
