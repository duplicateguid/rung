package cmd

import (
	"context"
	"errors"
	"fmt"

	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/duplicateguid/base-cli/projects/base-cli/output"
	"github.com/spf13/cobra"

	"github.com/duplicateguid/rung/projects/rung/internal/audit"
	"github.com/duplicateguid/rung/projects/rung/internal/github"
	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/rules"
	"github.com/duplicateguid/rung/projects/rung/internal/source/claude"
	"github.com/duplicateguid/rung/projects/rung/internal/source/copilot"
)

const sourceAuto = "auto"

// newGitHub builds the client that uses the gh login.
func newGitHub() (audit.GitHub, error) {
	client, err := github.New(api.ClientOptions{})
	if err != nil {
		return nil, err
	}
	return client, nil
}

// auditFlags are the audit command's flags. Source is filled from its choice flag.
type auditFlags struct {
	opts              audit.RunOptions
	source            *choice
	rules             string
	overrides         string
	integrationBranch string
}

// auditResult is the JSON of an audit run. Report is null when the pull request was not ready.
type auditResult struct {
	Outcome  audit.RunOutcome `json:"outcome"`
	ExitCode int              `json:"exit_code"`
	Report   *audit.Report    `json:"report"`
}

func (a *app) newAuditCmd() *cobra.Command {
	var flags auditFlags
	cmd := &cobra.Command{
		Use:   "audit",
		Short: "Audit what a coordinator session spawned and comment on its pull request",
		Long: "Check the pull request is ready, compare the coordinator's spawns with what the selector expects, " +
			"and keep one comment on the pull request up to date.\n\n" +
			"Exit codes: 0 clean, 1 findings, 2 error, 10 pull request not ready.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return a.runAudit(cmd, flags) },
	}
	f := cmd.Flags()
	flags.source = addChoice(cmd, "source", "session source", sourceAuto, string(audit.SourceClaude),
		string(audit.SourceCopilot))
	f.StringVar(&flags.opts.Session, "session", "",
		"coordinator session id (default: $"+audit.EnvCopilotSession+" for Copilot)")
	f.StringVar(&flags.opts.Blocks, "blocks", "", "path of the plan's blocks.json (default: the Copilot session's)")
	f.StringVar(&flags.opts.PR, "pr", "", "pull request owner/repo#number (default: the one the session created)")
	f.BoolVar(&flags.opts.Force, flagForce, false, "skip the readiness gate and label the comment provisional")
	f.BoolVar(&flags.opts.DryRun, flagDryRun, false, "print the comment instead of posting it; needs no --pr and skips the readiness gate")
	f.StringVar(&flags.rules, flagRules, "", rulesUsage)
	f.StringVar(&flags.overrides, "overrides", "", "recorded user overrides as a JSON array (U0)")
	f.StringVar(&flags.integrationBranch, "integration-branch", "", "integration branch for blocks that name none")
	return cmd
}

func (a *app) runAudit(cmd *cobra.Command, flags auditFlags) (err error) {
	// Flags and local inputs are checked first, so a mistake in them is reported before any request.
	if err := checkFields(cmd, auditResult{}); err != nil {
		return err
	}
	r, err := loadRules(flags.rules)
	if err != nil {
		return err
	}
	overrides, err := audit.LoadOverrides(flags.overrides)
	if err != nil {
		return err
	}
	opts := flags.opts
	if flags.source.value != sourceAuto {
		opts.Source = audit.Source(flags.source.value)
	}
	readers, closeReaders, err := openReaders(opts.Source)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, closeReaders()) }()
	client, err := a.newGitHub()
	if err != nil {
		return err
	}

	asJSON := output.JSONRequested(cmd) || len(output.NewRenderer(cmd).Fields) > 0
	var report *audit.Report
	runner := audit.Runner{
		Readers: readers,
		GitHub:  client,
		Report: reportFunc(r, overrides, flags.integrationBranch, func(built *audit.Report) {
			report = built
		}),
		Out: cmd.OutOrStdout(),
	}
	if asJSON {
		// Standard output carries the JSON alone.
		runner.Out = cmd.ErrOrStderr()
	}
	outcome, err := runner.Run(cmd.Context(), opts)
	if err != nil {
		return err
	}
	a.exit = outcome.ExitCode()
	if !asJSON {
		return nil
	}
	data, err := model.MarshalJSONUnicode(auditResult{Outcome: outcome, ExitCode: a.exit, Report: report})
	if err != nil {
		return err
	}
	return emitJSON(cmd, data)
}

// openReaders opens the session readers of the wanted source, or of both when it is empty.
func openReaders(source audit.Source) (map[audit.Source]audit.Reader, func() error, error) {
	readers := map[audit.Source]audit.Reader{}
	closeReaders := func() error { return nil }
	if source != audit.SourceCopilot {
		o, err := claude.DefaultOptions()
		if err != nil {
			return nil, nil, err
		}
		readers[audit.SourceClaude] = claude.New(o)
	}
	if source != audit.SourceClaude {
		o, err := copilot.DefaultOptions()
		if err != nil {
			return nil, nil, err
		}
		reader, err := copilot.New(o)
		if err != nil {
			return nil, nil, fmt.Errorf("copilot sessions: %w", err)
		}
		readers[audit.SourceCopilot], closeReaders = reader, reader.Close
	}
	return readers, closeReaders, nil
}

// reportFunc builds the report from the run's blocks and scope, and hands it to keep.
func reportFunc(r *rules.Rules, overrides []audit.Override, branch string, keep func(*audit.Report)) audit.ReportFunc {
	return func(_ context.Context, req audit.ReportRequest) (audit.RenderedReport, error) {
		blocks, err := audit.LoadBlocks(req.BlocksPath)
		if err != nil {
			return audit.RenderedReport{}, err
		}
		report, err := audit.BuildReport(audit.Input{
			Reader: req.Reader, Coordinator: req.Coordinator, Blocks: blocks, Rules: r, Overrides: overrides,
			IntegrationBranch: branch, Scope: reviewScope(req.Scope),
		})
		if err != nil {
			return audit.RenderedReport{}, err
		}
		keep(report)
		return audit.RenderedReport{Markdown: report.Markdown(), Findings: report.HasFindings()}, nil
	}
}

// reviewScope is the pull request scope as the report takes it.
func reviewScope(s *github.PRScope) *audit.ReviewScope {
	if s == nil {
		return nil
	}
	return &audit.ReviewScope{
		Ref: s.Ref.String(), Number: s.Ref.Number, ReviewTimes: s.ReviewTimes, MergedTexts: s.MergedTexts,
	}
}
