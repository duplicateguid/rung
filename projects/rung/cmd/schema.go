package cmd

import (
	"bytes"
	"strings"

	basecli "github.com/duplicateguid/base-cli/projects/base-cli"
	"github.com/spf13/cobra"

	"github.com/duplicateguid/rung/projects/rung/internal/schemagen"
)

func (a *app) newSchemaCmd() *cobra.Command {
	names := schemagen.Name("").EnumValues()
	return &cobra.Command{
		Use:               "schema " + strings.Join(names, "|"),
		Short:             "Print the JSON schema of the request, the response or the config file",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: basecli.StaticCompletion(names...),
		RunE: func(cmd *cobra.Command, args []string) error {
			data, err := schemagen.Generate(schemagen.Name(args[0]))
			if err != nil {
				return err
			}
			return emitJSON(cmd, bytes.TrimSuffix(data, []byte("\n")))
		},
	}
}
