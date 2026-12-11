package audit

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
)

// ParseBlocks decodes a plan's blocks file: a JSON array of descriptors. Fields a coordinator adds to the file
// (resolved_model, pr, ...) are dropped; every descriptor field is still type-checked and validated. Block ids must
// be unique. Every error is a *model.ValidationError.
func ParseBlocks(data []byte) ([]model.Descriptor, error) {
	descs, isList, err := model.DecodeAnnotatedDescriptors(data)
	if err != nil {
		return nil, err
	}
	if !isList {
		return nil, model.Invalid(model.RootPath, "the blocks file must be a JSON array of descriptors")
	}
	if dupes := duplicateIDs(descs); len(dupes) > 0 {
		return nil, model.Invalid(model.RootPath, "duplicate block ids: %s", strings.Join(dupes, ", "))
	}
	return descs, nil
}

// LoadBlocks reads and decodes a blocks file (see ParseBlocks).
func LoadBlocks(path string) ([]model.Descriptor, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read the blocks file: %w", err)
	}
	descs, err := ParseBlocks(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return descs, nil
}

// duplicateIDs lists, sorted, the ids that occur more than once.
func duplicateIDs(descs []model.Descriptor) []string {
	seen := map[string]int{}
	for _, d := range descs {
		seen[d.ID]++
	}
	var dupes []string
	for id, n := range seen {
		if n > 1 {
			dupes = append(dupes, id)
		}
	}
	slices.Sort(dupes)
	return dupes
}

// withIntegrationBranch fills integration_branch on the descriptors that lack one.
func withIntegrationBranch(descs []model.Descriptor, branch string) []model.Descriptor {
	out := slices.Clone(descs)
	if branch == "" {
		return out
	}
	for i := range out {
		if out[i].IntegrationBranch == "" {
			out[i].IntegrationBranch = branch
		}
	}
	return out
}

// Override is a recorded acceptance of a user override (U0): the block ran on a pair the selector did not choose,
// and someone said why. An empty Effort covers every effort of the family.
type Override struct {
	ID     string `json:"id"`
	Family string `json:"model_family"`
	Effort string `json:"effort,omitempty"`
	Reason string `json:"reason"`
}

// covers reports whether the override accepts the used pair for the block.
func (o Override) covers(blockID string, used Pair) bool {
	return o.ID == blockID && o.Family == used.Family && (o.Effort == "" || o.Effort == used.Effort)
}

// ParseOverrides decodes an overrides file: a JSON array of {id, model_family, effort?, reason}. Entries that are not
// objects, or lack an id, a family or a reason, are ignored: an acceptance without a reason is not recorded.
func ParseOverrides(data []byte) ([]Override, error) {
	var raw []json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil || raw == nil {
		return nil, model.Invalid(model.RootPath, "the overrides file must be a JSON array")
	}
	var out []Override
	for _, item := range raw {
		var fields map[string]any
		if json.Unmarshal(item, &fields) != nil {
			continue
		}
		o := Override{
			ID: stringField(fields, "id"), Family: stringField(fields, "model_family"),
			Effort: stringField(fields, "effort"), Reason: stringField(fields, "reason"),
		}
		if o.ID != "" && o.Family != "" && o.Reason != "" {
			out = append(out, o)
		}
	}
	return out, nil
}

// LoadOverrides reads an overrides file (see ParseOverrides). An empty path means no overrides.
func LoadOverrides(path string) ([]Override, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read the overrides file: %w", err)
	}
	out, err := ParseOverrides(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return out, nil
}

// stringField is fields[key] when it is a string, else "".
func stringField(fields map[string]any, key string) string {
	s, _ := fields[key].(string)
	return s
}
