package cmd

import (
	"github.com/spf13/cobra"

	"github.com/duplicateguid/rung/projects/rung/internal/env"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
	"github.com/duplicateguid/rung/projects/rung/internal/target"
)

const (
	flagTarget  = "target"
	targetUsage = "agent tool whose model families apply, a key of the rules' targets; empty for none " +
		"(default: $" + env.Target + ", else the detected tool)"
)

// targetFlag is the --target flag of the commands that select or print the ladder.
type targetFlag struct {
	value string
}

// register adds the flag to cmd. Completion offers the targets of the rules file that --rules names when completing.
func (f *targetFlag) register(cmd *cobra.Command, rulesPath *string) {
	cmd.Flags().StringVar(&f.value, flagTarget, "", targetUsage)
	_ = cmd.RegisterFlagCompletionFunc(flagTarget, func(*cobra.Command, []string, string) ([]string,
		cobra.ShellCompDirective) {
		return targetNames(*rulesPath), cobra.ShellCompDirectiveNoFileComp
	})
}

// targetNames lists the targets of the rules loadRules finds for rulesPath, or none when they do not load.
func targetNames(rulesPath string) []string {
	r, err := loadRules(rulesPath)
	if err != nil {
		return nil
	}
	return r.TargetNames()
}

// resolve is the name of the target in effect under r, or "" for none (see target.Resolve).
func (f *targetFlag) resolve(cmd *cobra.Command, r *rules.Rules, lookup env.Lookup) (string, error) {
	var flag *string
	if cmd.Flags().Changed(flagTarget) {
		flag = &f.value
	}
	res, err := target.Resolve(flag, lookup, r)
	return res.Name, err
}
