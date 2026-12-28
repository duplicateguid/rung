---
title: "Worked examples"
description: "Descriptors going in and selections coming out."
icon: "science"
weight: 130
---

Every command and output on this page was produced by running `rung` (the built-in rules) on the descriptor shown.
Descriptors are invented. `rung select` prints the whole response; the examples below use `--fields` to keep the
interesting part, and `rung table` and `rung plan` to show many blocks at once. The [request and response
reference](../reference/schema.md) describes every field.

## A full example

A plain implementation block: a clear spec, an existing pattern to adapt, unit tests, no risk domain.

```json
{
  "id": "add-export-flag",
  "work_kind": "implement",
  "writes_code": true,
  "verifier": "unit_tests",
  "spec_precision": "clear",
  "novelty": "adapt_pattern",
  "risk_domains": [],
  "independent_seams": 1,
  "est_context_tokens": 50000,
  "depth": 0,
  "attempt": 0
}
```

```sh
rung select < default.json
```

```json
{
  "id": "add-export-flag",
  "pattern": "single",
  "profile": "P2",
  "model_family": "sonnet",
  "model_id": null,
  "effort": "medium",
  "loop_cap": 2,
  "requires_independent_review": false,
  "next_on_failure": "P3",
  "unit": "child_session",
  "pr_target": "integration",
  "execution_location": "local",
  "rule": "R8.2",
  "rationale": "sonnet-medium (P2) via R8.2: verifiable, default build."
}
```

Why: it is not a retry (R0), the spec is not ambiguous (R1), it has one seam and 50,000 tokens of context (R2), it is
not a coordinate, review or explore kind (R3.\*), it has no risk domain (R4), it needs code understanding (R5), it is not
a debug block (R6.\*), it has a `unit_tests` verifier (R7.\*), it is not an exact spec with an existing pattern (R8.1)
and not novel or partly specified (R8.3). The catch-all R8.2 fires: P2, Sonnet at medium effort. `next_on_failure` is
P3, the rung a retry would use.

## Reading the ladder

```sh
rung ladder
```

| Profile | Name | Model family | Effort | Escalates to |
|---|---|---|---|---|
| P0 | Scout | haiku | low | P2L |
| P1 | Mechanical | mai | low | P2L |
| P2L | Build-lite | mai | medium | P2 |
| P2 | Build | sonnet | medium | P3 |
| P3 | Build+ (verifiable) | sonnet | high | P4 |
| P3b | Judge-lite (no verifier) | opus | low | P4M |
| P4M | Reason-lite | opus | medium | P4 |
| P4 | Reason | opus | high | human |

## A selection for each kind of work

Each row is one descriptor from a blocks file, run through `rung table`. The file is a JSON array of descriptors, one
per block (a plan's `blocks.json`).

```sh
rung table --file scenarios.json
```

| ID | Pattern | Unit | Location | Profile | Model family | Effort | Review | Next on failure | Rule |
|---|---|---|---|---|---|---|---|---|---|
| vault-key-rotation | review_loop | child_session | local | - | - | - | yes | human | R4a |
| schema-backfill | review_loop | child_session | local | - | - | - | yes | human | R4a |
| invoice-rounding | single | child_session | local | P3 | sonnet | high | yes | review_loop | R4b |
| session-lock | review_loop | child_session | local | - | - | - | yes | human | R4a |
| token-signer | review_loop | child_session | local | - | - | - | yes | human | R4a |
| login-throttle | review_loop | child_session | local | - | - | - | yes | human | R4a |
| fix-login-race | review_loop | child_session | local | - | - | - | yes | human | R4a |
| fix-flaky-sync | review_loop | child_session | local | - | - | - | yes | human | R6.2 |
| fix-parser-crash | single | child_session | local | P3 | sonnet | high | no | review_loop | R6.1 |
| tune-cache | review_loop | child_session | local | - | - | - | yes | human | R0 |
| vault-key-rotation-retry | human | - | - | - | - | - | no | - | R0 |
| audit-auth-flow | single | task_agent | local | P4 | opus | high | no | human | R3.2 |
| review-invoice-rounding | single | task_agent | local | P4 | opus | high | no | human | R3.3 |
| review-docs-pass | single | task_agent | local | P4M | opus | medium | no | P4 | R3.4 |
| split-report-engine | decompose | child_session | local | P2 | sonnet | medium | no | P3 | R2 |
| pin-cache-profile | single | child_session | local | P4 | opus | high | yes | human | U0(R8.2) |
| novel-heuristic | single | child_session | local | P4M | opus | medium | yes | review_loop | R7.3 |

Those are the 17 scenarios of [selection criteria](selection-criteria.md#r4-critical-and-ordinary-risk-certain-and-uncertain-blocks),
in order. The [use cases](../use-cases/_index.md) show the descriptor and the output of each, grouped by what they teach.
The same command with `--fields` keeps the columns you name:

```sh
rung table --file blocks.json --fields id,rule,profile,effort
```

```text
ID                  RULE  PROFILE  EFFORT
map-config-loaders  R3.5  P0       low
rename-helper       R5    P1       low
add-export-flag     R8.2  P2       medium
invoice-rounding    R4b   P3       high
```

## Other kinds of block

A read-only exploration block goes to the cheapest profile (R3.5), and its rationale flags a large context:

```sh
rung select --fields id,profile,model_family,effort,unit,rule,rationale < explore.json
```

```json
{"id":"map-config-loaders","profile":"P0","model_family":"haiku","effort":"low","unit":"task_agent","rule":"R3.5","rationale":"haiku-low (P0) via R3.5: read-only exploration."}
```

A mechanical rename that needs no code understanding and is verified by lint or a build (R5):

```sh
rung select --fields id,profile,model_family,effort,rule < rename.json
```

```json
{"id":"rename-helper","profile":"P1","model_family":"mai","effort":"low","rule":"R5"}
```

An ambiguous spec is returned to the coordinator before any model runs (R1):

```sh
rung select --fields id,pattern,profile,rule,rationale < ambiguous.json
```

```json
{"id":"improve-logging","pattern":"refine_spec","profile":null,"rule":"R1","rationale":"refine_spec via R1: spec is ambiguous; the spec is the defect, not the model."}
```

Documentation that is verified only by reading is judged by Opus at low effort, and reviewed (R7.2):

```sh
rung select --fields id,profile,model_family,effort,requires_independent_review,rule < human_read.json
```

```json
{"id":"write-guide","profile":"P3b","model_family":"opus","effort":"low","requires_independent_review":true,"rule":"R7.2"}
```

## Cloud execution

A block runs locally unless the descriptor opts in with `local_only: false`, and the profile, pattern and work kind
allow it:

```sh
rung select --fields id,unit,execution_location,rule < cloud.json
```

```json
{"id":"add-export-flag","unit":"child_session","execution_location":"cloud","rule":"R8.2"}
```

```sh
rung select --fields id,unit,execution_location,rule < default.json
```

```json
{"id":"add-export-flag","unit":"child_session","execution_location":"local","rule":"R8.2"}
```

## A plan

`rung plan` renders a blocks file as a hierarchical plan: a table of the work blocks, then a section for each block a
sub-coordinator runs, with the steps of a review loop or the children of a decomposition. A block names its parent with
`parent`, and its dependencies with `depends_on`. Here a plan with a planning block, an auth change (a review loop), a
block too large to run as one (a decomposition) and one of its children:

```sh
rung plan --file plan-blocks.json
```

**Level 1: Work Blocks**

| ID | Title | Unit | Location | Pattern | Runs as (model / effort) | Rule | PR target | Deps |
|---|---|---|---|---|---|---|---|---|
| PLAN | Plan the export feature | child_session | local | single | opus / medium | R3.0b | none | - |
| login-throttle | Throttle failed logins | child_session | local | review_loop | sub-coordinator sonnet / medium, see §login-throttle | R4a | feature/export | PLAN |
| split-report-engine | Split the report engine | child_session | local | decompose | sub-coordinator sonnet / medium, see §split-report-engine | R2 | feature/export | PLAN |
| split-report-engine-1 | Report engine, part 1 | child_session | local | single | mai / medium | R8.1 | feature/export | - |
| map-config-loaders | Map the config loaders | task_agent | local | single | haiku / low | R3.5 | none | PLAN |

**Level 2: Sub-coordinator sections**

> #### §login-throttle — Sub-coordinator: Throttle failed logins
>
> | Spec | Value |
> |---|---|
> | Persona | `sub-coordinator` |
> | Model / effort | sonnet / medium |
> | Branch | `login-throttle`, from the integration branch |
> | PR target | `feature/export` |
> | Pattern | review_loop, max 2 fix cycles plus closing review |
> | Exit | accepted by Opus (high) → open PR. Exhausted → report open findings to parent → human. |
> | Risk domains | auth |
>
> | # | Step | Unit | Model / effort | Input | Output | Repeats |
> |---|---|---|---|---|---|---|
> | 1 | Implement | task_agent | opus / low | brief | commits | once |
> | 2 | Review | task_agent (`reviewer`) | opus / high | diff + brief | findings | ≤ 3 |
> | 3 | Fix | task_agent | sonnet / medium | findings | fixups | ≤ 2 |

> #### §split-report-engine — Sub-coordinator: Split the report engine
>
> | Spec | Value |
> |---|---|
> | Persona | `coordinator` |
> | Model / effort | sonnet / medium |
> | Branch | `split-report-engine`, from the integration branch |
> | PR target | `feature/export` |
> | Pattern | decompose, one descriptor per child at depth 1 |
> | Risk domains | - |
>
> | ID | Title | Unit | Location | Pattern | Runs as (model / effort) | Rule | PR target |
> |---|---|---|---|---|---|---|---|
> | split-report-engine-1 | Report engine, part 1 | child_session | local | single | mai / medium | R8.1 | feature/export |

`--format json` prints the same plan as JSON, with the fields `blocks` and `sections`:

```sh
rung plan --file plan-blocks.json --format json | head -n 16
```

```json
{
  "blocks": [
    {
      "id": "PLAN",
      "title": "Plan the export feature",
      "unit": "child_session",
      "location": "local",
      "pattern": "single",
      "runs_as": "opus / medium",
      "rule": "R3.0b",
      "pr_target": "none",
      "deps": [],
      "section": null
    },
    {
      "id": "login-throttle",
```
