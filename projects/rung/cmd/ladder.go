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
	var format *choice
	cmd := &cobra.Command{
		Use:   "ladder",
		Short: "Print the ladder: each profile's model, effort and escalation",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			asJSON, err := wantsJSON(cmd, format)
			if err != nil {
				return err
			}
			r, err := loadRules(rulesPath)
			if err != nil {
				return err
			}
			rows := render.LadderRows(r)
			return rowOutput{
				rows:     rows,
				columns:  ladderColumns,
				markdown: render.Ladder(rows),
				asJSON:   func() ([]byte, error) { return model.MarshalJSONUnicode(rows) },
			}.emit(cmd, asJSON)
		},
	}
	cmd.Flags().StringVar(&rulesPath, flagRules, "", rulesUsage)
	format = addChoice(cmd, flagFormat, "output format", formatMarkdown, formatJSON)
	return cmd
}
