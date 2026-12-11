package cmd

import (
	"github.com/duplicateguid/base-cli/projects/base-cli/output"
	"github.com/spf13/cobra"

	"github.com/duplicateguid/rung/projects/rung/internal/env"
	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/render"
)

// selectionFlags are the inputs of the commands that run the selector.
type selectionFlags struct {
	file   string
	rules  string
	target targetFlag
}

func (f *selectionFlags) register(cmd *cobra.Command, fileHelp string) {
	cmd.Flags().StringVar(&f.file, flagFile, "", fileHelp)
	cmd.Flags().StringVar(&f.rules, flagRules, "", rulesUsage)
	f.target.register(cmd, &f.rules)
}

func (f *selectionFlags) run(cmd *cobra.Command, lookup env.Lookup) (selection, error) {
	r, err := loadRules(f.rules)
	if err != nil {
		return selection{}, err
	}
	name, err := f.target.resolve(cmd, r, lookup)
	if err != nil {
		return selection{}, err
	}
	return selectAll(r, name, f.file, cmd.InOrStdin())
}

func (a *app) newSelectCmd() *cobra.Command {
	var flags selectionFlags
	cmd := &cobra.Command{
		Use:   "select",
		Short: "Select a model and effort for descriptors (JSON in, JSON out)",
		Long: "Select a model and effort. Reads one descriptor or an array from stdin, or an array from --file, " +
			"and prints the response, or the array of responses, as JSON.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := flags.run(cmd, a.lookupEnv)
			if err != nil {
				return err
			}
			var value any = s.responses()
			if !s.isList {
				value = s.entries[0].Response
			}
			data, err := model.MarshalJSON(value)
			if err != nil {
				return err
			}
			return emitJSON(cmd, data)
		},
	}
	flags.register(cmd, fileUsage+" (default: stdin)")
	return cmd
}

// Columns the table and the ladder share.
var (
	profileColumn = output.Column{Field: "profile"}
	familyColumn  = output.Column{Field: keyModelFamily, Header: "Model family"}
	effortColumn  = output.Column{Field: "effort"}
)

var tableColumns = []output.Column{
	{Field: "id", Header: "ID"},
	{Field: "pattern"},
	{Field: "unit"},
	{Field: "execution_location", Header: "Location"},
	profileColumn,
	familyColumn,
	effortColumn,
	{Field: "requires_independent_review", Header: "Review", Kind: output.KindBool},
	{Field: "next_on_failure", Header: "Next on failure"},
	{Field: "rule"},
}

func (a *app) newTableCmd() *cobra.Command {
	var flags selectionFlags
	var format *choice
	cmd := &cobra.Command{
		Use:   "table",
		Short: "Print the selections for a blocks file as a table",
		Long: "Print the selections for a blocks file. The output is a styled table on a terminal and markdown " +
			"when piped; --format markdown forces markdown.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			asJSON, err := wantsJSON(cmd, format)
			if err != nil {
				return err
			}
			s, err := flags.run(cmd, a.lookupEnv)
			if err != nil {
				return err
			}
			responses := s.responses()
			return rowOutput{
				rows:     responses,
				columns:  tableColumns,
				markdown: render.Table(responses),
				asJSON:   func() ([]byte, error) { return model.MarshalJSON(responses) },
				styled:   a.wantsStyledTable(cmd, format),
			}.emit(cmd, asJSON)
		},
	}
	flags.register(cmd, fileUsage)
	_ = cmd.MarkFlagRequired(flagFile)
	format = addChoice(cmd, flagFormat, "output format", formatAuto, formatMarkdown, formatJSON)
	return cmd
}

func (a *app) newPlanCmd() *cobra.Command {
	var flags selectionFlags
	var format *choice
	cmd := &cobra.Command{
		Use:   "plan",
		Short: "Print the hierarchical plan for a blocks file",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runPlan(cmd, &flags, format, a.lookupEnv)
		},
	}
	flags.register(cmd, fileUsage)
	_ = cmd.MarkFlagRequired(flagFile)
	format = addChoice(cmd, flagFormat, "output format", formatMarkdown, formatJSON)
	return cmd
}

func runPlan(cmd *cobra.Command, flags *selectionFlags, format *choice, lookup env.Lookup) error {
	asJSON, err := wantsJSON(cmd, format)
	if err != nil {
		return err
	}
	s, err := flags.run(cmd, lookup)
	if err != nil {
		return err
	}
	plan, err := render.BuildPlan(s.entries)
	if err != nil {
		return err
	}
	// --fields picks parts of the JSON plan; the markdown has no fields.
	if !asJSON && len(output.NewRenderer(cmd).Fields) == 0 {
		return writeLine(cmd.OutOrStdout(), []byte(plan.Markdown()))
	}
	data, err := plan.JSON()
	if err != nil {
		return err
	}
	return emitJSON(cmd, data)
}
