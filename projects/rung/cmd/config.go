package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"

	"github.com/duplicateguid/base-cli/projects/base-cli/config"
	"github.com/duplicateguid/base-cli/projects/base-cli/output"
	"github.com/spf13/cobra"
	"go.yaml.in/yaml/v3"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
	"github.com/duplicateguid/rung/projects/rung/internal/schemagen"
)

const (
	// schemaHeader is the editor hint at the top of a written config file; %s is the git ref of the schema.
	schemaHeader = "# yaml-language-server: $schema=" +
		"https://raw.githubusercontent.com/" + releaseRepo + "/%s/schemas/%s\n"
	defaultRef = "main"
	yamlIndent = 2

	errWriteConfig = "write the config file: %w"
)

var releaseVersion = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

// configLocation is the JSON of the config path and init commands.
type configLocation struct {
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
}

func (a *app) newConfigCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Create and inspect the user config file",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(newConfigInitCmd(), newConfigPathCmd(), newConfigShowCmd())
	return cmd
}

func newConfigInitCmd() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Write the built-in rules to the user config file for editing",
		Long: "Write the built-in rules to the user config file. Each top-level section of the file replaces the " +
			"built-in one as a whole, so delete the sections you do not change to keep following the built-in rules.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := checkFields(cmd, configLocation{}); err != nil {
				return err
			}
			o := userConfig()
			if err := writeConfig(o, force); err != nil {
				return err
			}
			return printLocation(cmd, configLocation{Path: o.Path(), Exists: true})
		},
	}
	cmd.Flags().BoolVar(&force, flagForce, false, "overwrite an existing config file")
	return cmd
}

// configFile is the content config init writes: the schema hint, then the built-in rules with their comments.
func configFile() []byte {
	ref := defaultRef
	if releaseVersion.MatchString(Version) {
		ref = "v" + Version
	}
	header := fmt.Sprintf(schemaHeader, ref, schemagen.Config.FileName())
	return append([]byte(header), rules.DefaultYAML()...)
}

// writeConfig writes the config file with owner-only permissions. Without force an existing file is left alone.
func writeConfig(o config.Options, force bool) error {
	if err := os.MkdirAll(o.Dir, config.DirMode); err != nil {
		return fmt.Errorf("create the config directory: %w", err)
	}
	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if force {
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	f, err := os.OpenFile(o.Path(), flags, config.FileMode)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("%s already exists; pass --%s to overwrite it", o.Path(), flagForce)
	}
	if err != nil {
		return fmt.Errorf(errWriteConfig, err)
	}
	_, err = f.Write(configFile())
	if err := errors.Join(err, f.Close()); err != nil {
		return fmt.Errorf(errWriteConfig, err)
	}
	return nil
}

func newConfigPathCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "path",
		Short: "Print where the user config file is read from",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			path := userConfig().Path()
			_, err := os.Stat(path)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf(errUserConfig, err)
			}
			return printLocation(cmd, configLocation{Path: path, Exists: err == nil})
		},
	}
}

// printLocation prints the path alone, or the location as JSON.
func printLocation(cmd *cobra.Command, location configLocation) error {
	if !output.JSONRequested(cmd) && len(output.NewRenderer(cmd).Fields) == 0 {
		return writeLine(cmd.OutOrStdout(), []byte(location.Path))
	}
	data, err := model.MarshalJSONUnicode(location)
	if err != nil {
		return err
	}
	return emitJSON(cmd, data)
}

func newConfigShowCmd() *cobra.Command {
	var rulesPath string
	cmd := &cobra.Command{
		Use:   "show",
		Short: "Print the rules in effect: the built-in rules with the user's sections applied",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			r, err := loadRules(rulesPath)
			if err != nil {
				return err
			}
			if output.JSONRequested(cmd) || len(output.NewRenderer(cmd).Fields) > 0 {
				data, err := model.MarshalJSONUnicode(r)
				if err != nil {
					return err
				}
				return emitJSON(cmd, data)
			}
			return writeYAML(cmd, r)
		},
	}
	cmd.Flags().StringVar(&rulesPath, flagRules, "", rulesUsage)
	return cmd
}

func writeYAML(cmd *cobra.Command, value any) error {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(yamlIndent)
	if err := errors.Join(enc.Encode(value), enc.Close()); err != nil {
		return fmt.Errorf("encode the rules: %w", err)
	}
	_, err := cmd.OutOrStdout().Write(buf.Bytes())
	return err
}
