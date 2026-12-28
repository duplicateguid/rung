---
title: "The adherence report"
description: "How spawns are matched to blocks, the verdicts, the cost model and the scope."
icon: "assessment"
weight: 420
---

The report `rung audit` builds compares what a coordinator session spawned with what the selector expects for every block of
its plan, and prices the calls. It reads Claude Code and GitHub Copilot session data and is scoped to the pull request
being audited (see [audit-run.md](audit-run.md)).

## Inputs

| Input | Form |
|---|---|
| Blocks | The plan's `blocks.json`: a JSON array of descriptors (`--blocks`). Fields a coordinator adds, such as `resolved_model` or `pr`, are ignored; every descriptor field is validated and block ids must be unique. |
| Rules | The rules config (`--rules`); its `pricing` section prices calls. |
| Overrides | Optional JSON array of recorded U0 acceptances, `{id, model_family, effort?, reason}` (`--overrides`). An entry without a reason is ignored; one without an effort covers every effort of the family. |
| Integration branch | Optional; fills `integration_branch` on blocks that lack one. |
| Scope | Optional pull request: its number, review submission times, and the title, body and head branch of each pull request merged into its head branch. |

A block the selector cannot place (no rule matches, or an override profile off the ladder) is invalid input, like a
malformed blocks file.

## Matching spawns to blocks

- Spawns without a block id, or that failed to start, never count as sessions. A block whose only attempts failed
  reports a `spawn_failed` finding.
- A spawn's block id maps onto a declared id exactly, or by the first hyphen-separated token either way (`C1` names
  `C1-core`, `D1-docs` names `D1`). An id that matches several declared ids stays unmatched and is listed as ambiguous.
- An in-process agent whose block id was guessed from its task name or Agent description counts only when the id
  names a declared block or a PR-comment block. A child session always counts, so its cost never disappears.
- A child session returned by several spawn calls is costed once; every call still gets its own call findings.
- A PR-comment (review-fix) block has an id like `R2-...`, `R_...` or `...review fix...`, or a kickoff that asks to
  address review comments, PR comments or threads.

## Verdicts

The expected pairs of a block are every (family, effort) the selector allows: the block's own pair, its review
policy's reviewer and fixer or the independent reviewer the rules pick, or a review loop's coordinator and steps.
They are mapped by the [target](../selection/selection-criteria.md#targets) named after the session's source, `claude` or
`copilot`, when the rules define it: a Claude Code spawn on haiku for a P1 block is expected, while a Copilot session
still expects mai. The environment and `--target` play no part.
Each used pair is:

| Verdict | Meaning |
|---|---|
| ok | An expected pair. |
| effort not recorded | The family is expected but the session log recorded no effort. Reported on its own, never a mismatch. |
| mismatch | Anything else; a recorded override for the block and pair makes it justified. |

A cloud spawn with no local usage is checked on the pair its call passed, and costed at nothing. Block statuses are
`ok`, `effort_not_recorded`, `justified`, `mismatch`, `no_session` and `cloud_usage_not_local`.

## Cost

A call costs its billed amount when the log records one, otherwise the price-table rate for its model (cache reads at
the cached rate, 5-minute and 1-hour cache writes each at their own rate, or at the input rate when a row has none). A
model is matched against the ordered `pricing.models` patterns, first match wins: the default table has one row per
Claude model on Anthropic's pricing page (the source and fetch date are noted in `default.yaml`), matched by version
with or without a dated suffix (`claude-opus-4-1-20250805`), so `4-1` never matches `4-10`; family patterns at the end
price an unlisted version at the newest model's rates. A model with no rate is unpriced: its unbilled calls add $0 and
the report names it.

A rate row may carry a `long_prompt` tier (`above_input_tokens` plus its own input, cached-input, output and optional
cache-write rates). It replaces the row's rates for a call whose prompt is longer than the threshold, where the prompt
counts every input token of that call: uncached input, cache reads and cache writes. The default table uses it for
Claude Haiku 5.5 above 100,000 tokens. A usage record that sums several calls (`calls` above 1) has no per-call prompt
length, so it is priced at the base rate and the report notes its model as untiered.

A call's `speed` and `inference_geo`, when the log records them, modify its price, per call and never on a billed
amount. `pricing.modifiers` lists the speed values priced at the row's own rates (`standard_speeds`) and at its `fast`
rate (`fast_speeds`), the geo values with no surcharge (`standard_geos`), and each surcharged geo (`geos`) with its
multiplier and the rate keys it applies to. An empty speed or geo is standard. A fast rate replaces the row and its
long-prompt tier for every prompt length; a geo multiplier then scales every token category, a long-prompt tier
included. The default table carries the pricing page's fast rates for Fable 5.2, Mythos 5.2, Opus 5.5 and Opus 5,
with its caching multipliers applied on top, and its 1.1x US-only multiplier on Claude 4.6 and later models. A speed
or geo value the table does not list, fast mode on a row without a fast rate, or a geo on a rate it does not list
makes the call unpriced rather than priced at the standard rate: it adds $0 and the report notes the model and reason.

Every call is counted once, under one role: the coordinator, its in-process sub-agents (except agents audited as
blocks), sub-coordinators (review loops and decompositions), blocks, task-agent blocks, unmatched spawns, or
undeclared PR-comment blocks. Spawns whose usage cannot be found are listed, never counted as $0.

## Pull-request scope

With a scope, a declared block is kept when a merged block pull request names it, when its spawns do not all name
another pull request, or, without a session, when nothing was merged. Undeclared spawns are kept when a merged pull
request names their block or they are a fix round not all aimed at another pull request. Excluded spawns are priced
and listed apart. PR-comment work is grouped into rounds by the number of reviews submitted before each spawn;
without a scope it forms one unscoped round.

## Output

`Report.Markdown()` is a summary followed by `## ` sections, whose headings start with the exported `Heading*`
constants (`## Unmatched spawns`, `## Pair mismatches`, `## PR comment rounds`, `## Spawn calls without`,
`## Blocks with no session`, and more). `Report.JSON()` is the same data as JSON. `Report.HasFindings()` is true, and
the exit code 1, when a spawn is unmatched, a mismatch is not justified, a spawn call left its model or effort to the
default without a recorded override, or an undeclared PR-comment block ran.
