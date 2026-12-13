// Package skill holds the rung agent skill and installs it where an agent tool reads user skills.
package skill

import (
	"bytes"
	"crypto/sha256"
	_ "embed" // The skill is embedded in the binary.
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/duplicateguid/rung/projects/rung/internal/env"
	"github.com/duplicateguid/rung/projects/rung/internal/target"
)

//go:embed SKILL.md
var source string

const (
	// Name is the skill's name, and the name of its directory.
	Name = "rung"
	// FileName is the file an agent tool reads a skill from.
	FileName = "SKILL.md"

	skillsDir = "skills"
	dirMode   = 0o755
	fileMode  = 0o644

	// frontmatterEnd closes the frontmatter; its first occurrence is the one the stamp goes before.
	frontmatterEnd = "\n---\n"
	// stampFormat is the frontmatter field that marks a file rung wrote: the version that wrote it, and the digest
	// of the rest of the file, which shows whether it was edited since.
	stampFormat = "\nmetadata:\n  rung-version: %q\n  rung-digest: \"sha256:%x\""

	errRead  = "read the installed skill: %w"
	errWrite = "write the skill: %w"
)

var stampPattern = regexp.MustCompile(
	`\nmetadata:\n  rung-version: "([^"\n]*)"\n  rung-digest: "sha256:([0-9a-f]{64})"`)

// ErrNotOwned is returned when the file to write holds something rung did not write.
var ErrNotOwned = errors.New("was not written by rung, or was edited since")

// Render is the skill as rung installs it: the embedded file with the stamp of version in its frontmatter.
func Render(version string) []byte { return stamp(source, version) }

// stamp puts the stamp of version into the frontmatter of content.
func stamp(content, version string) []byte {
	at := strings.Index(content, frontmatterEnd)
	field := fmt.Sprintf(stampFormat, version, sha256.Sum256([]byte(content)))
	return []byte(content[:at] + field + content[at:])
}

// stampedVersion is the version that wrote data; ok is false when data carries no stamp.
func stampedVersion(data []byte) (version string, ok bool) {
	m := stampPattern.FindSubmatch(data)
	if m == nil {
		return "", false
	}
	return string(m[1]), true
}

// Owned reports whether data is exactly what some version of rung wrote: stamped, and not edited since.
func Owned(data []byte) bool {
	m := stampPattern.FindSubmatchIndex(data)
	if m == nil {
		return false
	}
	rest := bytes.Join([][]byte{data[:m[0]], data[m[1]:]}, nil)
	return fmt.Sprintf("%x", sha256.Sum256(rest)) == string(data[m[4]:m[5]])
}

// home is where an agent tool keeps its user files.
type home struct {
	// variable is the environment variable that moves the directory.
	variable string
	// name is the directory under the user's home when the variable is not set.
	name string
}

var homes = map[string]home{
	target.Claude:  {variable: env.ClaudeConfigDir, name: ".claude"},
	target.Copilot: {variable: env.CopilotHome, name: ".copilot"},
}

// Targets lists the targets that have a default skill directory.
func Targets() []string { return []string{target.Claude, target.Copilot} }

// Dir is the directory the agent tool called name loads the skill from. lookup is env.OS when nil.
func Dir(name string, lookup env.Lookup) (string, error) {
	h, ok := homes[name]
	if !ok {
		return "", fmt.Errorf("no default skill directory for target %q; pass --dir, or --target %s", name,
			strings.Join(Targets(), "|"))
	}
	root, _ := env.Or(lookup)(h.variable)
	if root == "" {
		userHome, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("skill directory: %w", err)
		}
		root = filepath.Join(userHome, h.name)
	}
	// The directory is recorded, so a relative variable must not stay relative to where this run happened to be.
	dir, err := filepath.Abs(filepath.Join(root, skillsDir, Name))
	if err != nil {
		return "", fmt.Errorf("skill directory: %w", err)
	}
	return dir, nil
}

// Action is what an install does to the file.
type Action string

// Action values.
const (
	Create    Action = "create"
	Update    Action = "update"
	Unchanged Action = "unchanged"
)

// Options changes how Install writes.
type Options struct {
	// Force overwrites a file rung did not write.
	Force bool
	// DryRun reports the action without writing.
	DryRun bool
}

// Result is what an install did, or with DryRun would do.
type Result struct {
	Path    string `json:"path"`
	Action  Action `json:"action"`
	Version string `json:"version"`
	DryRun  bool   `json:"dry_run"`
}

// Install writes the skill of version into dir. It leaves a file rung did not write alone unless opts.Force.
func Install(dir, version string, opts Options) (Result, error) {
	result := Result{Path: filepath.Join(dir, FileName), Version: version, DryRun: opts.DryRun}
	content := Render(version)
	action, err := plan(result.Path, content, opts.Force)
	if err != nil {
		return Result{}, err
	}
	result.Action = action
	if opts.DryRun || action == Unchanged {
		return result, nil
	}
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return Result{}, fmt.Errorf(errWrite, err)
	}
	if err := replaceFile(result.Path, content); err != nil {
		return Result{}, fmt.Errorf(errWrite, err)
	}
	return result, nil
}

// plan is what writing content to path would do.
func plan(path string, content []byte, force bool) (Action, error) {
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Create, nil
	case err != nil:
		return "", fmt.Errorf(errRead, err)
	case bytes.Equal(data, content):
		return Unchanged, nil
	case force || Owned(data):
		return Update, nil
	}
	return "", fmt.Errorf("%s %w; pass --force to overwrite it", path, ErrNotOwned)
}

// replaceFile writes data to path through a temporary file and a rename, so that another rung never reads half a
// file. A symlink stays one: its target is replaced.
func replaceFile(path string, data []byte) error {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".rung-*")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	err = errors.Join(err, f.Chmod(fileMode), f.Close())
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(f.Name()))
	}
	return nil
}
