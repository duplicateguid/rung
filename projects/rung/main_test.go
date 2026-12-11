package main

import (
	"io"
	"os"
	"testing"

	"github.com/duplicateguid/rung/projects/rung/cmd"
)

func TestMainPrintsVersion(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("creating pipe: %v", err)
	}
	stdout := os.Stdout
	os.Stdout = writer
	t.Cleanup(func() { os.Stdout = stdout })

	main()

	if err := writer.Close(); err != nil {
		t.Fatalf("closing pipe: %v", err)
	}
	got, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("reading output: %v", err)
	}
	if want := cmd.VersionLine() + "\n"; string(got) != want {
		t.Errorf("main() printed %q, want %q", got, want)
	}
}
