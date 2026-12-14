package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	basecli "github.com/duplicateguid/base-cli/projects/base-cli"
	"github.com/duplicateguid/base-cli/projects/base-cli/output"
	"github.com/spf13/cobra"

	"github.com/duplicateguid/rung/projects/rung/internal/env"
	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/skill"
)

const (
	commandSkill   = "skill"
	commandInstall = "install"
	commandRefresh = "refresh"
	flagDir        = "dir"
	flagDryRun     = "dry-run"

	// skillRegistryFile is kept beside the user config file.
	skillRegistryFile = "skills.json"

	notRefreshed = "installed skills not refreshed: %v"

	// skillRefreshOff is the value of RUNG_NO_SKILL_REFRESH that turns the startup refresh off.
	skillRefreshOff = "1"

	skillTargetUsage = "agent tool whose user skills directory to write into: claude|copilot " +
		"(default: $" + env.Target + ", else the detected tool)"
)

// actionText is how an install's action reads, after writing and in a dry run.
var actionText = map[skill.Action]struct{ done, dryRun string }{
	skill.Create:    {done: "created", dryRun: "would create"},
	skill.Update:    {done: "updated", dryRun: "would update"},
	skill.Unchanged: {done: "unchanged", dryRun: "unchanged"},
}

// skillContent is the JSON of skill show.
type skillContent struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Content string `json:"content"`
}

// skillFlags are the flags of skill install.
type skillFlags struct {
	dir    string
	rules  string
	target targetFlag
	opts   skill.Options
}

func (a *app) newSkillCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   commandSkill,
		Short: "Show or install the agent skill that teaches how to use rung",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(a.newSkillInstallCmd(), newSkillShowCmd(), a.newSkillRefreshCmd())
	return cmd
}

// newSkillRefreshCmd is what update runs with the binary it has just installed. Unlike the startup refresh it waits
// for the record; if it still cannot have it, it warns and exits 0.
func (a *app) newSkillRefreshCmd() *cobra.Command {
	return &cobra.Command{
		Use:    commandRefresh,
		Short:  "Rewrite the installed skill copies that are out of date",
		Args:   cobra.NoArgs,
		Hidden: true,
		RunE:   a.runSkillRefresh,
	}
}

// runSkillRefresh is skill refresh, which update runs once the new binary is installed. A later command refreshes
// whatever is left behind, so a failure here is only a warning.
func (a *app) runSkillRefresh(cmd *cobra.Command, _ []string) error {
	if err := a.refreshSkills(cmd, a.skillLockWait()); err != nil {
		warn(cmd, notRefreshed, err)
	}
	return nil
}

func newSkillShowCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Print the skill as install writes it",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			content := skill.Render(Version)
			if !wantsData(cmd) {
				_, err := cmd.OutOrStdout().Write(content)
				return err
			}
			data, err := model.MarshalJSONUnicode(skillContent{
				Name: skill.Name, Version: Version, Content: string(content),
			})
			if err != nil {
				return err
			}
			return emitJSON(cmd, data)
		},
	}
}

func (a *app) newSkillInstallCmd() *cobra.Command {
	var flags skillFlags
	cmd := &cobra.Command{
		Use:   commandInstall,
		Short: "Install the skill where an agent tool reads user skills",
		Long: "Write the skill to --dir, else to the user skills directory of the target: ~/.claude/skills/rung " +
			"(under $CLAUDE_CONFIG_DIR when set) for claude, ~/.copilot/skills/rung (under $COPILOT_HOME when set) " +
			"for copilot. A file rung did not write, or that was edited since, is left alone without --force. " +
			"A rung of another version rewrites the copies installed here when it starts, unless " +
			env.NoSkillRefresh + "=" + skillRefreshOff + ".",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return a.installSkill(cmd, &flags) },
	}
	f := cmd.Flags()
	f.StringVar(&flags.dir, flagDir, "", "directory to write the skill into (default: the target's user skills)")
	f.BoolVar(&flags.opts.DryRun, flagDryRun, false, "print what would be written, and write nothing")
	f.BoolVar(&flags.opts.Force, flagForce, false, "overwrite a file rung did not write")
	flags.target.register(cmd, &flags.rules)
	f.Lookup(flagTarget).Usage = skillTargetUsage
	cmd.MarkFlagsMutuallyExclusive(flagDir, flagTarget)
	return cmd
}

func (a *app) installSkill(cmd *cobra.Command, flags *skillFlags) error {
	// Checked first, so a --fields mistake writes nothing.
	if err := checkFields(cmd, skill.Result{}); err != nil {
		return err
	}
	dir, err := a.skillDir(cmd, flags)
	if err != nil {
		return err
	}
	result, err := installAndRecord(dir, flags.opts, a.skillLockWait())
	if err != nil {
		return err
	}
	return printInstall(cmd, result)
}

// installAndRecord installs into dir and records it. A dry run writes nothing, so it records nothing either.
func installAndRecord(dir string, opts skill.Options, wait time.Duration) (result skill.Result, err error) {
	install := func() (err error) {
		result, err = skill.Install(dir, Version, opts)
		return err
	}
	if opts.DryRun {
		return result, install()
	}
	return result, skillRegistry(wait).Add(dir, install)
}

// skillDir is --dir as an absolute path, else the default directory of the target in effect.
func (a *app) skillDir(cmd *cobra.Command, flags *skillFlags) (string, error) {
	if cmd.Flags().Changed(flagDir) {
		if flags.dir == "" {
			return "", errors.New("--" + flagDir + " must not be empty")
		}
		return filepath.Abs(flags.dir)
	}
	r, err := loadRules(flags.rules)
	if err != nil {
		return "", err
	}
	name, err := flags.target.resolve(cmd, r, a.lookupEnv)
	if err != nil {
		return "", err
	}
	return skill.Dir(name, a.lookupEnv)
}

// skillRegistry is the record of installed copies, waiting at most wait for its lock.
func skillRegistry(wait time.Duration) skill.Registry {
	return skill.Registry{Path: filepath.Join(userConfig().Dir, skillRegistryFile), Wait: wait}
}

// skillLockWait is how long a command asked to change the record waits for it.
func (a *app) skillLockWait() time.Duration {
	if a.lockWait > 0 {
		return a.lockWait
	}
	return skill.LockWait
}

// wantsData reports whether the command was asked for JSON or for some fields of it.
func wantsData(cmd *cobra.Command) bool {
	return output.JSONRequested(cmd) || len(output.NewRenderer(cmd).Fields) > 0
}

func printInstall(cmd *cobra.Command, result skill.Result) error {
	if !wantsData(cmd) {
		text := actionText[result.Action].done
		if result.DryRun {
			text = actionText[result.Action].dryRun
		}
		return writeLine(cmd.OutOrStdout(), []byte(text+" "+result.Path))
	}
	data, err := model.MarshalJSONUnicode(result)
	if err != nil {
		return err
	}
	return emitJSON(cmd, data)
}

// skipsSkillRefresh exempts the commands the startup refresh must stay out of: completing a command line, skill
// install, which writes the copy itself and must write nothing with --dry-run, and skill refresh, which refreshes
// itself.
func skipsSkillRefresh(cmd *cobra.Command) bool {
	if cmd.Name() == cobra.ShellCompRequestCmd {
		return true
	}
	if !cmd.HasParent() || cmd.Parent().Name() != commandSkill {
		return false
	}
	return cmd.Name() == commandInstall || cmd.Name() == commandRefresh
}

// refreshOnStartup runs as every command starts, so that the installed copies follow the binary however it was
// replaced. It never waits and never fails the command: while another rung holds the record, it does nothing.
func (a *app) refreshOnStartup(cmd *cobra.Command, _ []string) error {
	if err := a.refreshSkills(cmd, 0); err != nil && !errors.Is(err, skill.ErrLocked) {
		warn(cmd, notRefreshed, err)
	}
	return nil
}

// refreshSkills rewrites the installed skill copies that another rung wrote, and says which.
func (a *app) refreshSkills(cmd *cobra.Command, wait time.Duration) error {
	if off, _ := env.Or(a.lookupEnv)(env.NoSkillRefresh); off == skillRefreshOff {
		return nil
	}
	notices, err := skillRegistry(wait).Refresh(Version)
	for _, n := range notices {
		if n.Err != nil {
			warn(cmd, "skill %s not refreshed: %v", n.Path, n.Err)
			continue
		}
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "refreshed %s to rung %s\n", n.Path, Version)
	}
	return err
}

// refreshSkillsOnUpdate makes the update command refresh the copies at once, instead of at the next command.
func (a *app) refreshSkillsOnUpdate(root *cobra.Command) {
	for _, c := range root.Commands() {
		if c.Name() != basecli.CommandUpdate {
			continue
		}
		update := c.RunE
		c.RunE = func(cmd *cobra.Command, args []string) error {
			if err := update(cmd, args); err != nil {
				return err
			}
			a.refreshWithInstalled(cmd)
			return nil
		}
	}
}

// refreshWithInstalled runs the binary now on disk, which after an update is the new one; this process still holds
// the old skill. The update is done by then and the next command refreshes anyway, so a failure here is only a
// warning.
func (a *app) refreshWithInstalled(cmd *cobra.Command) {
	// An unreadable record was already reported as this command started.
	if empty, err := skillRegistry(0).Empty(); empty || err != nil {
		return
	}
	executable := a.executable
	if executable == nil {
		executable = os.Executable
	}
	path, err := executable()
	if err != nil {
		warn(cmd, notRefreshed, err)
		return
	}
	refresh := exec.CommandContext(cmd.Context(), path, commandSkill, commandRefresh)
	refresh.Stdout, refresh.Stderr = cmd.OutOrStdout(), cmd.ErrOrStderr()
	if err := refresh.Run(); err != nil {
		warn(cmd, notRefreshed, err)
	}
}

func warn(cmd *cobra.Command, format string, args ...any) {
	_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "warning: "+format+"\n", args...)
}
