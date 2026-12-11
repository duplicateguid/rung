package cmd

import (
	"fmt"
	"slices"
	"strings"

	basecli "github.com/duplicateguid/base-cli/projects/base-cli"
	"github.com/spf13/cobra"
)

// choice is a string flag limited to a fixed set of values.
type choice struct {
	value   string
	allowed []string
}

func (c *choice) String() string { return c.value }

// Type is the flag's type as help shows it.
func (c *choice) Type() string { return "string" }

// Set accepts one of the allowed values.
func (c *choice) Set(v string) error {
	if !slices.Contains(c.allowed, v) {
		return fmt.Errorf("must be one of %s", strings.Join(c.allowed, ", "))
	}
	c.value = v
	return nil
}

// addChoice registers an enum-valued flag with its completion. The first allowed value is the default.
func addChoice(cmd *cobra.Command, name, usage string, allowed ...string) *choice {
	c := &choice{value: allowed[0], allowed: allowed}
	cmd.Flags().Var(c, name, usage+": "+strings.Join(allowed, "|"))
	_ = cmd.RegisterFlagCompletionFunc(name, basecli.StaticCompletion(allowed...))
	return c
}
