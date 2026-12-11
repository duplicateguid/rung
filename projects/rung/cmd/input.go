package cmd

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	basecli "github.com/duplicateguid/base-cli/projects/base-cli"
	"github.com/duplicateguid/base-cli/projects/base-cli/config"

	"github.com/duplicateguid/rung/projects/rung/internal/engine"
	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/render"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

// errUserConfig reports a user config file that cannot be looked at.
const errUserConfig = "user config: %w"

// userConfig locates the user config file: $XDG_CONFIG_HOME/rung/config.yaml, else ~/.config/rung/config.yaml.
func userConfig() config.Options {
	return config.Options{Dir: basecli.StateDirFunc(programName, "", false)()}
}

// loadRules loads the rules from path when given, else from the user config file when there is one, else the
// built-in rules.
func loadRules(path string) (*rules.Rules, error) {
	if path != "" {
		return rules.Load(path)
	}
	user := userConfig().Path()
	switch _, err := os.Stat(user); {
	case errors.Is(err, fs.ErrNotExist):
		return rules.Load("")
	case err != nil:
		return nil, fmt.Errorf(errUserConfig, err)
	}
	return rules.Load(user)
}

// readDescriptors decodes the descriptors in the file at path, which must hold an array, or, without a path, one
// descriptor or an array from in.
func readDescriptors(path string, in io.Reader) (descs []model.Descriptor, isList bool, err error) {
	var data []byte
	if path != "" {
		data, err = os.ReadFile(path)
	} else {
		data, err = io.ReadAll(in)
	}
	if err != nil {
		return nil, false, fmt.Errorf("read the descriptors: %w", err)
	}
	descs, isList, err = model.DecodeDescriptors(data)
	if err != nil {
		return nil, false, err
	}
	if path != "" && !isList {
		return nil, false, model.Invalid(model.RootPath, "--%s must be a JSON array", flagFile)
	}
	return descs, isList, nil
}

// selection is the descriptors of one run and what the rules select for each.
type selection struct {
	entries []render.Entry
	isList  bool
}

func (s selection) responses() []model.Response {
	out := make([]model.Response, len(s.entries))
	for i, e := range s.entries {
		out[i] = e.Response
	}
	return out
}

// selectAll reads the descriptors and selects for each of them under r, mapped onto the target called targetName
// ("" for none).
func selectAll(r *rules.Rules, targetName, file string, in io.Reader) (selection, error) {
	descs, isList, err := readDescriptors(file, in)
	if err != nil {
		return selection{}, err
	}
	s := selection{entries: make([]render.Entry, len(descs)), isList: isList}
	for i, d := range descs {
		response, err := engine.Select(d, r)
		if err == nil {
			response, err = engine.ApplyTarget(response, targetName, r)
		}
		if err != nil {
			return selection{}, atItem(err, isList, i)
		}
		s.entries[i] = render.Entry{Descriptor: d.WithDefaults(r.Defaults), Response: response}
	}
	return s, nil
}

// atItem moves the path of a selection error from the descriptor to its place in the array.
func atItem(err error, isList bool, i int) error {
	var invalid *model.ValidationError
	if !isList || !errors.As(err, &invalid) {
		return err
	}
	path := model.IndexPath(model.RootPath, i) + strings.TrimPrefix(invalid.Path, model.RootPath)
	return model.Invalid(path, "%s", invalid.Message)
}
