---
title: "Request and response reference"
description: "The request and the response, field by field."
icon: "data_object"
weight: 210
---

`rung select` reads a **request** (the block descriptor) and writes a **response**. Their shapes are JSON schemas,
generated from the Go types and kept in step by a test:

| Schema | File | Print it with |
| --- | --- | --- |
| Request | [`schemas/request.schema.json`](https://github.com/duplicateguid/rung/blob/main/schemas/request.schema.json) | `rung schema request` |
| Response | [`schemas/response.schema.json`](https://github.com/duplicateguid/rung/blob/main/schemas/response.schema.json) | `rung schema response` |
| Config file | [`schemas/config.schema.json`](https://github.com/duplicateguid/rung/blob/main/schemas/config.schema.json) | `rung schema config` (see [config](config.md)) |

The schemas are the authority; this page says how to fill each field. Input is decoded strictly: an unknown field, a
bad enum value or a value below its minimum is an error (exit 2) that names the JSON path of the problem. A typo
therefore never silently falls back to a default:

```sh
rung select < typo.json
```

```text
error: $: unexpected field 'needs_code_understandng'; allowed fields: id, work_kind, writes_code, needs_code_understanding, verifier, spec_precision, novelty, risk_domains, independent_seams, est_context_tokens, depth, attempt, local_only, integration_branch, title, depends_on, parent, branch, prior_failure, user_override
# exit status 2
```

## Request: the block descriptor

Required: `id`, `work_kind`, `writes_code`, `verifier`, `spec_precision`, `novelty`, `risk_domains`,
`independent_seams`, `est_context_tokens`, `depth` and `attempt`. The `defaults` section of the config fills the other
fields. Every field must be answerable from the plan.

| Field | Type or enum | Default | How to fill it |
| --- | --- | --- | --- |
| `id` | string | required | The block id from the plan, such as `B3`. Echoed in the response. |
| `work_kind` | `coordinate`, `review`, `security_review`, `explore`, `mechanical_edit`, `docs`, `implement`, `test`, `debug`, `plan` | required | The **hardest** kind present in the block. A block that implements and debugs is `debug`. |
| `writes_code` | boolean | required | `true` if the block commits anything to a repository, **including documentation**: that makes it a `child_session` that opens a pull request. Explore, review and coordinate blocks whose artifacts stay in the session are `false`. A code-writing block with a risk domain is routed by R4a and R4b ([selection criteria](../selection/selection-criteria.md)). |
| `needs_code_understanding` | boolean | `true` | `false` only when the edit is correct without understanding semantics (a rename by tool, a move, a format, a version bump). Leave `true` when in doubt. |
| `verifier` | `none` < `human_read` < `lint_build` < `unit_tests` < `failing_test_repro` < `integration_tests` | required | The strongest **automatic** check that will catch a wrong result. The order is `verifier_order` in the config, and rules compare with it. `human_read` means correctness is judged by reading. |
| `spec_precision` | `exact`, `clear`, `partial`, `ambiguous` | required | `exact`: every change is named. `clear`: intent and acceptance are unambiguous. `partial`: the worker must fill gaps. `ambiguous`: the spec cannot be executed as written. |
| `novelty` | `pattern_exists`, `adapt_pattern`, `novel` | required | `pattern_exists`: copy a pattern already in the repository. `adapt_pattern`: model it on one, with changes. `novel`: no precedent. |
| `risk_domains` | unique array of `security`, `auth`, `crypto`, `secrets`, `data_migration`, `public_api`, `concurrency`, `infra_deploy`, `billing` | required | Every elevated-risk domain the block touches; `[]` for none. |
| `independent_seams` | integer, 1 or more | required | The number of separable sub-parts the plan can name. 3 or more triggers decomposition for implement, debug and test. |
| `est_context_tokens` | integer, 0 or more | required | Rough tokens the worker must read. Over 150,000 triggers decomposition; over 100,000 on `explore` is flagged in the rationale. |
| `depth` | integer, 0 or 1 | required | `0` when set by the top coordinator, `1` when written by a sub-coordinator. Anything deeper is rejected. |
| `attempt` | integer, 0 or more | required | `0` on the first try; add one on each re-spawn. |
| `prior_failure` | `none`, `validation_failed`, `worker_escalated_ambiguity`, `loop_cap_hit`, `review_rejected` | `none` | Why the previous attempt failed. Ambiguity routes to `refine_spec`, never to a bigger model. |
| `integration_branch` | string | none | The coordinator's integration branch. It becomes `pr_target` for every `child_session` result; without it `pr_target` is the placeholder `integration`. |
| `local_only` | boolean | `true` | `true` keeps the block local. Set `false` to let it run in the cloud when it is otherwise eligible (see `execution_location`). |
| `title` | string | none | Plan only: the block title shown by `rung plan`. Does not affect selection. |
| `depends_on` | array of strings | none | Plan only: ids of blocks that must finish first (the Deps column of `rung plan`). |
| `parent` | string | none | Plan only: the id of the `decompose` block this block is a child of, so `rung plan` can nest it. |
| `branch` | string | none | Plan only: the working branch shown in a sub-coordinator section. |
| `user_override` | object `{pattern?: single or decompose, profile?: P0 to P4 (including P2L, P3b, P4M), effort?: low to max}`, no other keys | `{}` | **Only** when a person asked for it; never set by an agent on its own judgment. See below. |

### Setting `user_override`

The profile is the canonical override. To override by model and effort, map the pair to a profile first: a pair
resolves to the profile latest in `ladder_order` with that family and effort; an off-ladder pair (such as `opus` with
`xhigh`) resolves to the highest profile of that family plus an `effort`; a family-only override keeps the selector's
profile if it is in that family, otherwise uses the lowest profile of the family. If the family has no profile on the
current ladder, reject the override and report it. That mapping is the caller's: the selector sees only `profile` and
`effort`. An off-ladder effort has no retry path (`human`). The override rules are in
[selection criteria](../selection/selection-criteria.md#u0-the-user-override-a-post-step); one rejection is worth knowing.

```sh
rung select < override_both.json
```

```text
error: $.user_override: pattern=decompose cannot be combined with profile/effort
# exit status 2
```

A `plan` block with `writes_code: true`, or with `user_override.pattern: decompose`, is also rejected (exit 2).

## Response

| Field | Type or enum | Meaning |
| --- | --- | --- |
| `id` | string | Echo of the request `id`. |
| `pattern` | `single`, `decompose`, `review_loop`, `refine_spec`, `human` | `single`: spawn one worker. `decompose`: spawn a P2 sub-coordinator. `review_loop`: spawn a sub-coordinator that runs the implement, review and fix loop ([review loop](../use-cases/review-loop.md)). `refine_spec`: return to the coordinator, no worker. `human`: the ladder is exhausted, `attempt >= 3`, or an off-ladder override has nothing above it. |
| `profile` | `P0`, `P1`, `P2L`, `P2`, `P3`, `P3b`, `P4M`, `P4`, or `null` | The ladder rung; `null` for `refine_spec`, `human` and `review_loop` (the loop's rungs are in `coordinator` and `steps`). |
| `model_family` | `haiku`, `mai`, `sonnet`, `opus`, or `null` | The family only, never a concrete model id. Which families exist is the `families` section of the config. Under a [target](../selection/selection-criteria.md#targets) it is the mapped family. |
| `model_id` | always `null` | Left for the caller to resolve from the live model list. |
| `effort` | `low` to `max`, or `null` | The effort to pass. The ladder never yields `xhigh` or `max`; only `user_override.effort` can, clamped to the family's range. |
| `loop_cap` | integer | Validation failures a worker may absorb before returning to the coordinator (default 2). |
| `requires_independent_review` | boolean | `true` when the rule demands review (R4a, R4b, R7.1 to R7.3) or a code-writing block lands on P3b or P4. |
| `next_on_failure` | profile, `review_loop`, `human`, or `null` | What `attempt + 1` would select: the profile's `escalates_to`, `review_loop` where a code-writing block would step into P4, or `human` for an off-ladder override or when `attempt + 1` reaches `max_attempt`. For `decompose` it is the escalated sub-coordinator profile. `null` for `refine_spec` and `human`. |
| `unit` | `child_session`, `task_agent`, or `null` | Who runs the block. `child_session` for any block that writes code or documentation to a repository, for `coordinate` and `plan` work and for `decompose` and `review_loop` results; `task_agent` for read-only work. A plan in which a `writes_code` block is a `task_agent` is a defect. |
| `pr_target` | string or `null` | The descriptor's `integration_branch`, or the placeholder `integration`, for a `child_session`; `null` for a `task_agent`, `refine_spec` and `human`. |
| `execution_location` | `local`, `cloud`, or `null` | See [execution location](../selection/selection-criteria.md#execution-location). `null` for `refine_spec` and `human`. |
| `coordinator` | object | `review_loop` only: `{profile, model_family, effort, persona}` of the loop's sub-coordinator. |
| `steps` | array | `review_loop` only: the `implement`, `review` and `fix` steps, each with `profile`, `model_family`, `effort` and `unit`; the review step adds `agent` and `fresh_context`. The implement profile is keyed by `novelty`. |
| `max_cycles` | integer | `review_loop` only: fix cycles before the closing review (default 2). |
| `closing_review` | boolean | `review_loop` only: one last review follows the final fix cycle, so there are at most three reviews. |
| `on_exhausted` | `human` | `review_loop` only: what happens if the closing review still blocks. |
| `review_policy` | object | R4b only: `{reviewer, fix, max_fix_rounds, on_unresolved}`. The single block is reviewed, fixed, and converted to the loop after `max_fix_rounds` unresolved rounds. |
| `rule` | string | The rule that fired, such as `R8.3`, `R0` or `U0(R8.2)`. The audit trail. |
| `rationale` | string | Generated text naming the profile, the rule and the reason. Under a target that changed the family, it ends with what the target runs instead. |
| `target` | string; absent without a target | The [target](../selection/selection-criteria.md#targets) whose family mapping applied. Every `model_family` in the response is mapped by it. |
| `selected_family` | `haiku`, `mai`, `sonnet`, `opus`; absent unless mapped | The family the rules chose for the block, present only when the target mapped it to a different `model_family`. |

The output flags are in [commands](../commands.md): `--fields` keeps only some response fields, and `rung table` and
`rung plan` render a whole blocks file. A worked response for each shape is on the [use cases](../use-cases/_index.md).
