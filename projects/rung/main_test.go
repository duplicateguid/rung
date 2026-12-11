package main

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/duplicateguid/rung/projects/rung/cmd"
)

func TestRunPrintsVersion(t *testing.T) {
	var out bytes.Buffer
	code := run([]string{"--version"}, cmd.Streams{In: strings.NewReader(""), Out: &out, Err: io.Discard})
	if want := "rung " + cmd.Version + "\n"; code != 0 || out.String() != want {
		t.Errorf("run() = %d, %q, want 0, %q", code, out.String(), want)
	}
}
