---
name: rung
description: Pick the model and effort for delegated work with the rung CLI. Use when choosing a model or effort for a block, task or sub-agent, sizing a plan of blocks, deciding what runs next after a failed attempt, or auditing what a coordinator actually spawned.
---

# rung

`rung` takes a description of a block of work (a descriptor, in JSON) and returns the pattern, model family and
effort that should do it. It computes this from rules, so ask it instead of copying a model table that can drift.

## When to use it

- Before spawning a sub-agent, a child session or a worker: select its model and effort.
- While planning: size every block at once and render the plan.
- After a failed attempt: ask what runs next.
- After the work: audit that each spawn used the selected model and effort.

If an approved plan already states a block's model and effort, spawn with exactly those. If a block has none, select
one and report it to whoever owns the plan rather than inventing one.

## Select

Write one descriptor per block, then run one of these:

```sh
rung select < block.json            # one object or an array on standard input
rung select --file blocks.json      # the file must hold an array
rung table --file blocks.json       # one row per block
rung plan --file blocks.json        # work blocks, with a section for each one a sub-coordinator runs
```

A minimal descriptor:

```json
{
  "id": "B1",
  "work_kind": "implement",
  "writes_code": true,
  "verifier": "unit_tests",
  "spec_precision": "clear",
  "novelty": "adapt_pattern",
  "risk_domains": [],
  "independent_seams": 1,
  "est_context_tokens": 40000,
  "depth": 0,
  "attempt": 0
}
```

## Descriptor fields

`rung schema request` prints the authoritative schema. Fill every field from the plan and the repository, not from
how hard the block feels.

| Field | Values | How to judge it |
| --- | --- | --- |
| `id` | string, required | The block's id in the plan. It is echoed back. |
| `work_kind` | `coordinate`, `review`, `security_review`, `explore`, `mechanical_edit`, `docs`, `implement`, `test`, `debug`, `plan` (required) | The **hardest** kind in the block: a block that implements and debugs is `debug`. `explore` only reads, searches or summarises. `mechanical_edit` renames, moves, formats or bumps. `coordinate` spawns and reconciles workers. `plan` designs or decomposes and never writes code. |
| `writes_code` | boolean, required | `true` if the block commits anything to a repository, **documentation included**. |
| `needs_code_understanding` | boolean, default `true` | `false` only when the edit is correct without knowing what the code means. When in doubt, leave it. |
| `verifier` | `none`, `human_read`, `lint_build`, `unit_tests`, `failing_test_repro`, `integration_tests` (required, weakest first) | The strongest **automatic** check that would fail if this block's result were wrong. A build that passes whatever the change says does not verify it. `human_read` means correctness is judged by reading. `failing_test_repro` needs a test that fails now and shows the bug. |
| `spec_precision` | `exact`, `clear`, `partial`, `ambiguous` (required) | `exact`: every change is named. `clear`: intent and acceptance are unambiguous. `partial`: the worker must fill gaps. `ambiguous`: it cannot be executed as written. |
| `novelty` | `pattern_exists`, `adapt_pattern`, `novel` (required) | Look in the repository. `pattern_exists`: copy what is there. `adapt_pattern`: model it on something there, with changes. `novel`: no precedent. |
| `risk_domains` | array of `security`, `auth`, `crypto`, `secrets`, `data_migration`, `public_api`, `concurrency`, `infra_deploy`, `billing` (required) | Every one the block changes the behaviour of, not ones it only reads near. `[]` for none. Do not repeat an entry. |
| `independent_seams` | integer, 1 or more (required) | Separable sub-parts the plan can name. |
| `est_context_tokens` | integer, 0 or more (required) | What the worker must read: roughly the bytes of those files divided by four, plus command output. Round up. |
| `depth` | `0` or `1` (required) | `0` when the top coordinator wrote the block, `1` when a sub-coordinator did. |
| `attempt` | integer, 0 or more (required) | `0` first; see [Escalate](#escalate-after-a-failure). |
| `prior_failure` | `none`, `validation_failed`, `worker_escalated_ambiguity`, `loop_cap_hit`, `review_rejected` (default `none`) | Why the previous attempt failed. |
| `local_only` | boolean, default `true` | `false` lets an otherwise eligible block run in the cloud. |
| `integration_branch` | string | The branch that pull requests of the block target. |
| `title` | string | Block title shown by `rung plan`. |
| `depends_on` | array of ids | Blocks that must finish first, shown by `rung plan`. |
| `parent` | id | The `decompose` block this one is a child of, so `rung plan` nests it. |
| `branch` | string | Working branch shown in a sub-coordinator section. |
| `user_override` | `{pattern, profile, effort}` | **Only** when a person asked for it, never on your own judgment. `pattern` is `single` or `decompose`; `decompose` takes no `profile` or `effort`. |

## Read the result

| Response field | What to do with it |
| --- | --- |
| `pattern` | `single`: spawn one worker. `decompose`: spawn a sub-coordinator to split the block. `review_loop`: spawn a sub-coordinator that runs `steps` (implement, review, fix). `refine_spec`: fix the spec and select again; spawn nothing. `human`: stop and ask a person. |
| `model_family`, `effort` | Pass both on the spawn call and keep them with the block in the plan, with a sentence on why. `model_id` is always `null`: resolve the family to a model yourself. |
| `requires_independent_review`, `review_policy` | Give the result to a reviewer that did not write it. |
| `coordinator`, `steps`, `max_cycles`, `closing_review`, `on_exhausted` | The whole of a `review_loop`; `profile`, `model_family` and `effort` are `null` there. |
| `unit` | `child_session` for work that opens a pull request (targeting `pr_target`) or coordinates; `task_agent` for read-only work. |
| `execution_location` | `local` or `cloud`. |
| `loop_cap` | Validation failures the worker absorbs before it hands back. |
| `next_on_failure` | What the next attempt would use. |
| `rule`, `rationale` | Why this was selected. |

`rung ladder` prints the profiles: each one's model family, effort and what it escalates to.

`table`, `plan` and `ladder` print markdown (a styled table on a terminal for `table` and `ladder`); add `--json` for
JSON.

`--fields` keeps and orders only the named fields, and each command has its own names: on `select` and `table` they are
the response fields (`--fields id,model_family,effort`), on `plan` `blocks` and `sections`, and on `ladder` `profile`,
`name`, `model_family`, `effort`, `escalates_to` and `selected_family`. An unknown name is an error that lists them.

## Target

Families that a tool cannot spawn are mapped to ones it can. The target is `--target claude|copilot`, else
`RUNG_TARGET`, else the tool rung detects it runs inside. `--target ''` turns mapping off. A mapped response carries
`target` and `selected_family`. Pass `--target` when you plan for a different tool from the one you are in.

## Errors

Exit code `2` means nothing was selected: bad input, a bad rules file or a bad argument. The message starts with the
JSON path of the problem (`$` is the document, `$[3].user_override` a field of the fourth block) and lists the
allowed fields or values:

```text
error: $: missing required field 'work_kind'
```

Fix the named field and rerun. Unknown fields are rejected, so a misspelled one never falls back to a default.

## Escalate after a failure

Do not choose a bigger model by hand. Keep the descriptor, add one to `attempt`, set `prior_failure`, and select
again:

```json
{
  "id": "B1",
  "work_kind": "implement",
  "writes_code": true,
  "verifier": "unit_tests",
  "spec_precision": "clear",
  "novelty": "adapt_pattern",
  "risk_domains": [],
  "independent_seams": 1,
  "est_context_tokens": 40000,
  "depth": 0,
  "attempt": 1,
  "prior_failure": "validation_failed"
}
```

The result climbs the ladder. `worker_escalated_ambiguity` returns `refine_spec`, because a clearer spec is needed,
not a bigger model. Too many attempts, or nothing left above, returns `human`.

## Rules and config

The rules are built in. A user config file replaces whole top-level sections of them.

```sh
rung config path    # where the user config file is read from
rung config show    # the rules in effect
rung config init    # write the built-in rules there for editing
```

Delete from a written file the sections you did not change, so they keep following the built-in ones. `--rules
path` on `select`, `table`, `plan`, `ladder` and `audit` uses another file.

## Audit

`rung audit` compares what a coordinator session spawned with what the selector prescribes for the plan's blocks, and
keeps **one comment on the pull request** up to date. Preview first; `--dry-run` posts nothing:

```sh
rung audit --dry-run --source claude --session SESSION_ID --blocks blocks.json --pr owner/repo#12
```

- `--blocks` is the array of descriptors the plan selected from.
- Spawns are matched to blocks by the first line of the kickoff prompt, `Block <id>`.
- A Claude Code session needs `--session`, `--blocks` and, to post, `--pr`. A Copilot session can detect them.
- `--dry-run` needs no `--pr`; without one the report is not scoped to a pull request.
- A deliberate deviation is recorded in `--overrides`: a JSON array of `{id, model_family, effort, reason}`.
- The pull request must be ready (not a draft, checks passed, threads resolved) before posting; `--force` skips that check.
- Exit codes: `0` clean, `1` findings, `2` error, `10` pull request not ready.
