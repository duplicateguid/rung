---
title: "The close-out audit run"
description: "Detection, the readiness gate and the pull request comment."
icon: "play_circle"
weight: 410
---

`rung audit` gates a pull request, builds the [adherence report](audit-report.md) and keeps one comment on the pull
request up to date.

## Detection

| Setting | Given by | Otherwise |
|---|---|---|
| Session | `--session` | `COPILOT_AGENT_SESSION_ID`. Claude Code sessions always need `--session`. |
| Source | `--source auto\|claude\|copilot` | Copilot when the session is the one in `COPILOT_AGENT_SESSION_ID`, else the one source that knows the id; a source that cannot be read is an error. |
| Blocks file | `--blocks` | Copilot: `~/.copilot/session-state/<id>/files/blocks.json`. Claude Code needs `--blocks`. |
| Pull request | `--pr owner/repo#n` | Copilot: the only open default-branch pull request the session created (`create_pull_request`, or a shell command running `gh pr create`). Claude Code needs `--pr`. |

With `--dry-run`, the pull request is optional: when none is named and detection finds none or several, the report is
not scoped to one, so it can differ from the comment a run with `--pr` posts. A failed GitHub lookup during detection
is still an error.

## Gate

The pull request is ready when it is open and not a draft, every check passed (neutral and skipped count as passed),
every check required by branch protection or a ruleset has reported, no review thread is unresolved and no open pull
request targets its head branch. Otherwise the run prints `NOT_READY` with the reasons.

`--force` skips the gate and labels the comment provisional. `--dry-run` skips it without the label.

## Comment

The comment carries a hidden marker naming the coordinator session, so a rerun rewrites it instead of adding
another. It shows the summary, the comment rounds and the findings, then the full report folded away. `--dry-run`
prints it instead of posting. A dry run still needs the `gh` login, and reads GitHub to scope the report to a pull
request.

Only your own comment that starts with the marker is rewritten. A comment over GitHub's 65,536 characters leaves out
the full report, then the comment rounds, and says so.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | Audit clean; comment posted or printed |
| 1 | Audit findings; comment still posted or printed |
| 2 | Error: missing input, GitHub failure |
| 10 | Pull request not ready; nothing posted |

`--json` prints `{outcome, exit_code, report}` on standard output (`report` is null when the pull request is not
ready) and moves the messages above to standard error. `--rules`, `--overrides` and `--integration-branch` set the
inputs of the report.

Authentication is the `gh` login (`gh auth login`), or `GH_TOKEN`.
