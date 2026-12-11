package cmd

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/duplicateguid/base-cli/projects/base-cli/output"
	"github.com/duplicateguid/base-cli/projects/base-cli/ui"
	"github.com/spf13/cobra"
)

const (
	// formatAuto is a styled table on a terminal and markdown elsewhere.
	formatAuto     = "auto"
	formatMarkdown = "markdown"
	formatJSON     = "json"
)

// writeLine writes data followed by a newline.
func writeLine(w io.Writer, data []byte) error {
	_, err := fmt.Fprintf(w, "%s\n", data)
	return err
}

// emitJSON writes a JSON document: data as it is, or only the --fields of it.
func emitJSON(cmd *cobra.Command, data []byte) error {
	renderer := output.NewRenderer(cmd)
	if len(renderer.Fields) == 0 {
		return writeLine(cmd.OutOrStdout(), data)
	}
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return fmt.Errorf("project the output: %w", err)
	}
	renderer.JSON = true
	return renderer.Render(value, nil)
}

// checkFields rejects a --fields name that result does not have. A command that changes something calls it first.
func checkFields(cmd *cobra.Command, result any) error {
	renderer := output.NewRenderer(cmd)
	renderer.Out, renderer.JSON = io.Discard, true
	return renderer.Render(result, nil)
}

// wantsJSON reports whether a command with a --format flag must print JSON. --json asks for it too, and
// contradicts an explicit --format markdown.
func wantsJSON(cmd *cobra.Command, format *choice) (bool, error) {
	asked := output.JSONRequested(cmd)
	if asked && format.value == formatMarkdown && cmd.Flags().Changed(flagFormat) {
		return false, fmt.Errorf("--%s %s conflicts with --%s", flagFormat, formatMarkdown, output.FlagJSON)
	}
	return asked || format.value == formatJSON, nil
}

// rowOutput is a result that is a list of rows, with a markdown form of its own.
type rowOutput struct {
	rows     any
	columns  []output.Column
	markdown string
	asJSON   func() ([]byte, error)
	// styled prints the rows as the terminal table instead of markdown.
	styled bool
}

// wantsStyledTable reports whether a command whose --format is format prints the terminal table: the format is
// auto, and the command's output is a terminal.
func (a *app) wantsStyledTable(cmd *cobra.Command, format *choice) bool {
	if format.value != formatAuto {
		return false
	}
	isTerminal := a.isTerminal
	if isTerminal == nil {
		isTerminal = func(w io.Writer) bool { return ui.IsTerminal(w) }
	}
	return isTerminal(cmd.OutOrStdout())
}

// emit prints the rows as JSON, as the table of the --fields asked for or of a terminal, or as markdown.
func (o rowOutput) emit(cmd *cobra.Command, jsonAsked bool) error {
	renderer := output.NewRenderer(cmd)
	renderer.JSON = jsonAsked
	switch {
	case len(renderer.Fields) > 0:
		return renderer.Render(o.rows, o.columns)
	case o.styled && !jsonAsked:
		rows, err := withMappedFamilies(o.rows)
		if err != nil {
			return err
		}
		return renderer.Render(rows, o.columns)
	case jsonAsked:
		data, err := o.asJSON()
		if err != nil {
			return err
		}
		return writeLine(cmd.OutOrStdout(), data)
	}
	return writeLine(cmd.OutOrStdout(), []byte(o.markdown))
}

// Row keys of a family that a target mapped.
const (
	keyModelFamily    = "model_family"
	keySelectedFamily = "selected_family"
	errPrepareTable   = "prepare the table: %w"
)

// withMappedFamilies is rows as generic records whose model_family notes the family a target mapped it from,
// "haiku (from mai)", as the markdown tables do.
func withMappedFamilies(rows any) ([]map[string]any, error) {
	data, err := json.Marshal(rows)
	if err != nil {
		return nil, fmt.Errorf(errPrepareTable, err)
	}
	var records []map[string]any
	if err := json.Unmarshal(data, &records); err != nil {
		return nil, fmt.Errorf(errPrepareTable, err)
	}
	for _, rec := range records {
		if from, ok := rec[keySelectedFamily].(string); ok && from != "" {
			rec[keyModelFamily] = fmt.Sprintf("%v (from %s)", rec[keyModelFamily], from)
		}
	}
	return records, nil
}
