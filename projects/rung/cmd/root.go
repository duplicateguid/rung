// Package cmd holds the rung command line.
package cmd

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"time"

	basecli "github.com/duplicateguid/base-cli/projects/base-cli"
	"github.com/duplicateguid/base-cli/projects/base-cli/output"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/duplicateguid/rung/projects/rung/internal/audit"
	"github.com/duplicateguid/rung/projects/rung/internal/env"
)

const (
	programName = "rung"
	releaseRepo = "duplicateguid/rung"
	// configDirName and completionSuffix build the bash completion path,
	// <home>/.config/<programName>/<programName>.completion, which must match scripts/install.sh.
	configDirName    = ".config"
	completionSuffix = ".completion"

	// exitFailure is the code of every error: bad input, a bad config file, or a failed read or request.
	exitFailure = audit.RunErrorExitCode

	flagFile    = "file"
	flagRules   = "rules"
	flagFormat  = "format"
	flagForce   = "force"
	rulesUsage  = "rules file (default: the user config, else the built-in rules)"
	fileUsage   = "descriptors as a JSON array"
	fieldsUsage = "fields to show, comma-separated and in order; applies to both table and JSON output"
	versionText = programName + " {{.Version}}\n"
)

// Streams are the process streams a command run reads and writes.
type Streams struct {
	In  io.Reader
	Out io.Writer
	Err io.Writer
}

// app is one command run: its outside dependencies and the exit code a successful command asks for.
type app struct {
	newGitHub func() (audit.GitHub, error)
	// updater replaces the GitHub release updater when set.
	updater basecli.Updater
	// isTerminal reports whether a command's output stream is a terminal; nil means ui.IsTerminal.
	isTerminal func(io.Writer) bool
	// lookupEnv reads the environment that resolves --target's default; the process environment when nil.
	lookupEnv env.Lookup
	// executable locates the running binary, which update runs to refresh installed skills; os.Executable when nil.
	executable func() (string, error)
	// lockWait replaces skill.LockWait when set.
	lockWait time.Duration
	// exit is the code of a command that ran to the end: 0, or an audit outcome's.
	exit int
}

// Run executes the command line args (without the program name) and returns the process exit code.
func Run(ctx context.Context, args []string, streams Streams) int {
	return (&app{newGitHub: newGitHub}).run(ctx, args, streams)
}

func (a *app) run(ctx context.Context, args []string, streams Streams) int {
	root := a.newRoot(streams)
	root.SetArgs(args)
	if err := basecli.Execute(ctx, root, basecli.WithPlainFlag(output.FlagJSON)); err != nil {
		return exitFailure
	}
	return a.exit
}

func (a *app) newRoot(streams Streams) *cobra.Command {
	return basecli.New(basecli.Options{
		Use:               programName,
		Short:             "Select a model and effort for delegated work, and audit what was spawned",
		Build:             basecli.BuildInfo{Version: Version, GitCommit: GitCommit, BuildDate: BuildDate},
		Out:               streams.Out,
		Err:               streams.Err,
		EnableVersionFlag: true,
		PersistentFlags:   registerOutputFlags,
		// Runs after the update check, so that a rung that has just replaced itself refreshes with its new skill.
		Setup:  basecli.Hook{Run: a.refreshOnStartup, Exempt: basecli.Exemption{Func: skipsSkillRefresh}},
		Update: a.updateOptions(),
		Commands: []*cobra.Command{
			a.newSelectCmd(), a.newTableCmd(), a.newPlanCmd(), a.newLadderCmd(), a.newSchemaCmd(), a.newConfigCmd(),
			a.newAuditCmd(), a.newSkillCmd(),
		},
		Configure: func(root *cobra.Command) {
			root.SetIn(streams.In)
			root.SetOut(streams.Out)
			root.SetErr(streams.Err)
			root.SetVersionTemplate(versionText)
			a.refreshSkillsOnUpdate(root)
		},
	})
}

// updateOptions configures the self-update: the release repo, the updater, which commands skip the update check, and
// where the bash completion is rewritten after an update.
func (a *app) updateOptions() basecli.UpdateOptions {
	return basecli.UpdateOptions{
		Repo:           releaseRepo,
		Updater:        a.updater,
		CompletionDest: completionDest,
		// Shell completion must never wait for, or install, a release.
		Exempt: basecli.Exemption{Commands: append([]string{
			cobra.ShellCompRequestCmd, cobra.ShellCompNoDescRequestCmd,
			// An update runs skill refresh with the new binary, which must not start another update check.
			commandSkill,
		}, basecli.DefaultUpdateExempt...)},
	}
}

// completionDest is the bash completion file scripts/install.sh writes and ~/.bashrc sources:
// ~/.config/rung/rung.completion. An update rewrites it there, not at base-cli's default path. Like install.sh, and
// unlike the config file, it ignores XDG_CONFIG_HOME. Without a home directory it is relative to the working
// directory, as base-cli's default is.
func completionDest() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, configDirName, programName, programName+completionSuffix)
}

// registerOutputFlags declares the standard output flags, rewording --fields so the help reads well once its first
// word is capitalised.
func registerOutputFlags(flags *pflag.FlagSet) {
	output.RegisterFlags(flags)
	if f := flags.Lookup(output.FlagFields); f != nil {
		f.Usage = fieldsUsage
	}
}
