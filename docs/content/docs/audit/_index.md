---
title: "Audit"
description: "Check what was spawned against what was selected, and price the calls."
icon: "fact_check"
weight: 400
---

`rung audit` answers three questions about a finished fleet of delegated work: did every spawn use the model family and
effort the selector prescribed, what did the fleet cost per block, model and role, and which review-fix rounds
happened. It posts the answer as **one comment** on the pull request that closes the work, and rewrites that comment
in place on every rerun.

Three pages cover it:

- this page: what the audit reads, when to run it, how to read the result, and the exit codes;
- [The close-out audit run](audit-run.md): how the session, blocks file and pull request are detected, the readiness
  gate and the comment;
- [The adherence report](audit-report.md): how spawns are matched to blocks, the verdicts, the cost model and the
  pull-request scope.

## What it needs

| Input | Where it comes from |
| --- | --- |
| The **plan**: a `blocks.json`, the array of descriptors the coordinator selected from | `--blocks`; for Copilot, `~/.copilot/session-state/<id>/files/blocks.json` |
| The **coordinator session** and what it spawned | `--session`, or `COPILOT_AGENT_SESSION_ID` for Copilot; `--source auto`, `claude` or `copilot` |
| The **pull request** that closes the work | `--pr owner/repo#n`; for Copilot, the only open default-branch pull request the session created. Optional with `--dry-run` |
| The **rules** | The user config or `--rules`; the audit re-runs the selector on every descriptor, maps its families by the target named after the session's source (`claude` or `copilot`), and prices calls with `pricing` |
| Recorded **overrides** (optional) | `--overrides`, a JSON array of `{id, model_family, effort?, reason}` |

A spawn is joined to a block by the first line of its kickoff prompt, `Block <id>` (the older `You own block <id>` also
works), or, for an in-process agent without one, by the id its description starts with.

```sh
rung audit --dry-run
```

```text
error: coordinator session id not found: pass --session, or set COPILOT_AGENT_SESSION_ID for Copilot
# exit status 2
```

## Where session data comes from

**Claude Code.** The coordinator's transcript, `~/.claude/projects/<project>/<session-id>.jsonl`, names every spawn:
in-process sub-agents (the Agent tool, with transcripts under `<session-id>/subagents/`) and child sessions started from
the Claude desktop app. A child session's transcript is found through the app's session metadata; without it the child
cannot be identified and its usage is reported as missing, never guessed from a title or a time. `--session` is
required: there is no reliable source to detect it from.

**GitHub Copilot.** `~/.copilot/session-state/<id>/events.jsonl` is the primary source: every spawn call with its paired
result (the model and effort as passed), archived children, and usage. `workspace.yaml` holds the session's metadata.
`~/.copilot/session-store.db` is a read-only fallback that may be missing, partial or out of date. A child session the
coordinator's log does not show is still found when its first message names a block and it was created after the
coordinator. Usage of a session comes from its own log, else from the store, never both. Archived sessions are
included: a child archived after it finished is still a spawn, and is still priced.

## When to run it

**Not at pull request creation.** Review-fix rounds, and with them most of the late spend, only exist once the pull
request is green and its comments are addressed, so an earlier audit would be provisional by construction. The audit
checks that the pull request is done, and prints `NOT_READY` (exit 10, nothing posted) otherwise. `--force` skips the
check and labels the comment provisional. The [gate](audit-run.md#gate) is mechanical: open and not a draft, checks
passed, no unresolved review thread, and no open pull request targeting its head branch. `--dry-run` skips the check too,
because it posts nothing.

A coordinator that owns several pull requests is audited once per pull request, with `--pr`: each run gates that pull
request only, keeps only the blocks whose merged pull request names them plus the review-fix blocks that address it,
numbers the rounds from that pull request's own review submission times, and keeps its own comment. See
[auditing a multi-PR coordinator](../use-cases/audit-multi-pr-coordinator.md).

## Reading the report

The comment leads with the summary, then the comment rounds, then only the sections that carry findings; the complete
report sits in a collapsed "Full report".

| Section | Meaning |
| --- | --- |
| Summary | Counts of unmatched spawns, mismatched blocks, undeclared review-fix blocks and spawn calls missing a model or effort, spawns with usage missing and spawns excluded by scoping, plus total calls and cost. |
| Unmatched spawns | A spawn with no row in `blocks.json`: the selector was skipped. |
| Pair mismatches | The pair used differs from the expected pair, with no recorded override. |
| PR comment rounds | Review-fix work, grouped into rounds (below). |
| Spawn calls without an explicit model or effort | Per-spawn findings from the call arguments. |
| Blocks with no session | A declared block that was never spawned. |
| Spawns with usage data missing | A spawn with no usage in its log or the store: the cost is unknown, not zero. |
| Excluded by PR scoping | Spawns that scoping dropped, with calls and cost, so no cost is dropped silently. |
| Per block, Totals | Expected and used pairs and cost per block, by model and effort, and by role. |

A finding is one of:

| Finding | Raised when |
| --- | --- |
| `model_not_passed` | The spawn left out the model, so it silently inherited the default. |
| `effort_not_passed` | The spawn left out the effort, with the same consequence. |
| `undeclared_added_block` | A review-fix block ran that has no row in `blocks.json`: an [added block](../use-cases/added-blocks.md) was spawned without a selector result. |
| `spawn_failed` | Every attempt at a block failed to start. |

Each block ends with a verdict: `ok`, `effort_not_recorded`, `justified` (a recorded override covers the pair),
`mismatch`, `no_session` or `cloud_usage_not_local`. Their definitions are in
[the adherence report](audit-report.md#verdicts).

### Comment rounds

With a pull request scope, a **round** is the number of reviews submitted before a spawn, read from GitHub. Each row
shows the block, its unit (`child` or `task`), the pair passed and the pair actually used with its calls, the cost and
the selector rule (or `undeclared_added_block`); each round has a subtotal and its share of the total cost. Without
review times, everything is one `unscoped` round. A worked table is on
[the multi-PR page](../use-cases/audit-multi-pr-coordinator.md#reading-the-comment-rounds).

### Cost

The unit is US dollars. A call costs its billed amount when the log records one, and otherwise its price-table rate.
A spawn with no usage in any source is listed as **usage data missing**, never as `$0.00`. A spawn that asked for cloud
execution has no usage in the local data and is reported as **cloud, usage not in local store**, a distinct status; its
passed pair is still checked against the expected pairs. See [the cost model](audit-report.md#cost).

## Exit codes

| Code | Meaning |
| --- | --- |
| `0` | Audit clean; the comment is posted or printed |
| `1` | Findings; the comment is still posted. Fix them or record an override |
| `2` | Error: missing input, a GitHub failure, an invalid blocks file or rules file |
| `10` | The pull request is not ready: the reasons are printed and nothing is posted. Fix them or rerun with `--force` |

## Options

| Flag | Effect |
| --- | --- |
| `--dry-run` | Print the comment instead of posting it. Needs no `--pr` and skips the readiness gate. |
| `--force` | Skip the readiness gate; the comment is labelled provisional. |
| `--pr` | Name the pull request instead of detecting it. |
| `--session`, `--source`, `--blocks` | Name the coordinator session, its source and the plan. |
| `--rules`, `--overrides`, `--integration-branch` | The rules, the recorded overrides, and a default integration branch for descriptors that name none. |
| `--json` | Print `{outcome, exit_code, report}` as JSON. |

```sh
rung audit --help
```

```text

  Check the pull request is ready, compare the coordinator's spawns with what the selector expects, and keep one comment
  on the pull request up to date.

  Exit codes: 0 clean, 1 findings, 2 error, 10 pull request not ready.

  USAGE

    rung audit [--flags]

  FLAGS

    --blocks              Blocks.json of the plan (default: the Copilot session's)
    --dry-run             Print the comment instead of posting it; needs no --pr and skips the readiness gate
    --fields              Comma-Separated fields to show, in order; applies to both table and JSON output
    --force               Skip the readiness gate and label the comment provisional
    -h --help             Help for audit
    --integration-branch  Integration branch of blocks that name none
    --json                Emit machine-readable JSON instead of a table
    --overrides           Json array of recorded user overrides (U0)
    --pr                  Pull request owner/repo#number (default: the one the session created)
    --rules               Rules file (default: the user config, else the built-in rules)
    --session             Coordinator session id (default: $COPILOT_AGENT_SESSION_ID for Copilot)
    --source              Session source: auto|claude|copilot (auto)
    --wide                Show full ids and timestamps instead of abbreviating them
```

Authentication to GitHub is your `gh` login (`gh auth login`), or `GH_TOKEN`.
