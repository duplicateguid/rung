package cmd

import (
	"github.com/duplicateguid/base-cli/projects/base-cli/output"
	"github.com/spf13/cobra"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/render"
)

var ladderColumns = []output.Column{
	profileColumn,
	{Field: "name"},
	familyColumn,
	effortColumn,
	{Field: "escalates_to", Header: "Escalates to"},
}

func (a *app) newLadderCmd() *cobra.Command {
	var rulesPath string
	var targetName targetFlag
	var format *choice
	cmd := &cobra.Command{
		Use:   "ladder",
		Short: "Print the ladder: each profile's model, effort and escalation",
		Long: "Print the ladder: each profile's model, effort and escalation. The output is a styled table on a " +
			"terminal and markdown when piped; --format markdown forces markdown.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			asJSON, err := wantsJSON(cmd, format)
			if err != nil {
				return err
			}
			r, err := loadRules(rulesPath)
			if err != nil {
				return err
			}
			name, err := targetName.resolve(cmd, r, a.lookupEnv)
			if err != nil {
				return err
			}
			mapping, _ := r.Target(name)
			rows := render.LadderRows(r, mapping)
			return rowOutput{
				rows:     rows,
				columns:  ladderColumns,
				markdown: render.Ladder(rows),
				asJSON:   func() ([]byte, error) { return model.MarshalJSONUnicode(rows) },
				styled:   a.wantsStyledTable(cmd, format),
			}.emit(cmd, asJSON)
		},
	}
	cmd.Flags().StringVar(&rulesPath, flagRules, "", rulesUsage)
	targetName.register(cmd, &rulesPath)
	format = addChoice(cmd, flagFormat, "output format", formatAuto, formatMarkdown, formatJSON)
	return cmd
}
