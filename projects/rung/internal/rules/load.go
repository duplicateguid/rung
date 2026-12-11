package rules

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"

	"go.yaml.in/yaml/v3"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

//go:embed default.yaml
var defaultYAML []byte

// YAML tags of the nodes the merged document is built from.
const (
	tagMap    = "!!map"
	tagString = "!!str"
)

// sectionNodes is a rules document split into its top-level sections.
type sectionNodes map[string]yaml.Node

// DefaultYAML returns a copy of the embedded default rules file, comments included.
func DefaultYAML() []byte { return bytes.Clone(defaultYAML) }

// Load returns the validated rules. An empty path gives the embedded defaults. Otherwise each top-level section in
// the file at path replaces the default section of the same name as a whole (nothing is deep-merged), and the
// merged document is decoded strictly and validated.
//
// A path that cannot be read is an error, which wraps fs.ErrNotExist when the file is missing; a caller with an
// optional config file passes "" in that case. Errors in the file's content are *model.ValidationError.
func Load(path string) (*Rules, error) {
	if path == "" {
		return parse(nil)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read rules: %w", err)
	}
	r, err := parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return r, nil
}

// parse applies override's sections to the defaults, then decodes and validates the result.
func parse(override []byte) (*Rules, error) {
	merged, err := splitSections(defaultYAML)
	if err != nil {
		return nil, err
	}
	replaced, err := splitSections(override)
	if err != nil {
		return nil, err
	}
	maps.Copy(merged, replaced)

	var r Rules
	doc := joinSections(merged)
	if err := doc.Decode(&r); err != nil {
		return nil, asInvalid(err)
	}
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return &r, nil
}

// splitSections reads at most one YAML document, which must be a mapping or null. An empty input has no sections.
func splitSections(data []byte) (sectionNodes, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var sections sectionNodes
	if err := dec.Decode(&sections); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		return nil, asInvalid(err)
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, model.Invalid(RootPath, "expected a single YAML document")
	}
	return sections, nil
}

// joinSections builds one mapping node from the sections, keeping each value node (and so its line numbers).
func joinSections(sections sectionNodes) *yaml.Node {
	doc := &yaml.Node{Kind: yaml.MappingNode, Tag: tagMap}
	for _, name := range slices.Sorted(maps.Keys(sections)) {
		value := sections[name]
		doc.Content = append(doc.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: tagString, Value: name}, &value)
	}
	return doc
}

// asInvalid makes a YAML syntax or type error a *model.ValidationError, as every other content error already is.
func asInvalid(err error) error {
	var invalid *model.ValidationError
	if errors.As(err, &invalid) {
		return err
	}
	return model.Invalid(RootPath, "%v", err)
}
