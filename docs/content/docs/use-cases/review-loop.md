---
title: "The review loop"
description: "The bounded implement, review and fix loop: its steps, limits and escalation."
icon: "loop"
weight: 320
---

A block whose result is `review_loop` runs as a child session owned by a **sub-coordinator**, which runs a bounded
implement, review and fix loop. The roles are separated on purpose (see [rationale](../selection/rationale.md)).

## The steps

| Step | Who | Model and effort (default) | Input | Output |
| --- | --- | --- | --- | --- |
| Coordinate | The sub-coordinator, a long-lived child session | Sonnet at medium (P2) | The brief | The pull request, the loop log |
| Implement | A task agent | Opus at medium (P4M) when the block is novel, otherwise Opus at low (P3b) | The brief | Commits |
| Review | A task agent (`reviewer`) with a **fresh context** | Opus at high (P4) | The diff and the brief | Findings |
| Fix | A task agent | Sonnet at medium (P2) | The findings | Fixups |

- At most **2 fix cycles** (`max_cycles`) and then a **closing review**: at most three reviews.
- If the closing review still blocks, the sub-coordinator reports the open findings to its parent and the block is
  `human`. A loop is never retried as another loop.
- The sub-coordinator opens the pull request only after a review accepts the work.

The whole shape is the `patterns.review_loop` section of the [config](../reference/config.md).

## Novel versus not novel

Only the implement step depends on the descriptor: `implement.by_novelty` picks the profile.

### 5. A novel block implements at Opus-medium

```json
{
  "id": "token-signer",
  "work_kind": "implement",
  "writes_code": true,
  "verifier": "unit_tests",
  "spec_precision": "clear",
  "novelty": "novel",
  "risk_domains": ["crypto"],
  "independent_seams": 1,
  "est_context_tokens": 50000,
  "depth": 0,
  "attempt": 0
}
```

```sh
rung select < s5.json
```

```json
{
  "id": "token-signer",
  "pattern": "review_loop",
  "profile": null,
  "model_family": null,
  "model_id": null,
  "effort": null,
  "loop_cap": 2,
  "requires_independent_review": true,
  "next_on_failure": "human",
  "unit": "child_session",
  "pr_target": "integration",
  "execution_location": "local",
  "rule": "R4a",
  "rationale": "review_loop (sub-coordinator sonnet-medium) via R4a: risky code that is in a critical domain, novel, partly specified or weakly verified (novelty=novel, spec_precision=clear, verifier=unit_tests); Opus implements and reviews in fresh contexts, Sonnet coordinates and applies fixes.",
  "coordinator": {
    "profile": "P2",
    "model_family": "sonnet",
    "effort": "medium",
    "persona": "sub-coordinator"
  },
  "steps": [
    {
      "step": "implement",
      "profile": "P4M",
      "model_family": "opus",
      "effort": "medium",
      "unit": "task_agent"
    },
    {
      "step": "review",
      "profile": "P4",
      "model_family": "opus",
      "effort": "high",
      "unit": "task_agent",
      "agent": "reviewer",
      "fresh_context": true
    },
    {
      "step": "fix",
      "profile": "P2",
      "model_family": "sonnet",
      "effort": "medium",
      "unit": "task_agent"
    }
  ],
  "max_cycles": 2,
  "closing_review": true,
  "on_exhausted": "human"
}
```

### 6. A block that is not novel implements at Opus-low

The same shape, with `adapt_pattern` instead of `novel`. Only the implement step differs:

```json
{
  "id": "login-throttle",
  "work_kind": "implement",
  "writes_code": true,
  "verifier": "unit_tests",
  "spec_precision": "clear",
  "novelty": "adapt_pattern",
  "risk_domains": ["auth"],
  "independent_seams": 1,
  "est_context_tokens": 50000,
  "depth": 0,
  "attempt": 0
}
```

```sh
rung select --fields id,rule,steps < s6.json
```

```json
{"id":"login-throttle","rule":"R4a","steps":[{"effort":"low","model_family":"opus","profile":"P3b","step":"implement","unit":"task_agent"},{"agent":"reviewer","effort":"high","fresh_context":true,"model_family":"opus","profile":"P4","step":"review","unit":"task_agent"},{"effort":"medium","model_family":"sonnet","profile":"P2","step":"fix","unit":"task_agent"}]}
```

## In the plan

`rung plan` renders one sub-coordinator section per loop block, generated from the descriptors. This is the section for
the loop block of a small plan (the whole plan is on [worked examples](../selection/worked-examples.md#a-plan)):

```sh
rung plan --file plan-loop.json
```

**Level 1: Work Blocks**

| ID | Title | Unit | Location | Pattern | Runs as (model / effort) | Rule | PR target | Deps |
|---|---|---|---|---|---|---|---|---|
| login-throttle | Throttle failed logins | child_session | local | review_loop | sub-coordinator sonnet / medium, see §login-throttle | R4a | feature/export | - |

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

## A loop log (illustrative)

The sub-coordinator keeps a loop log in the pull request description. This one shows the shape of a log; it is not the
output of a run.

```text
| Round | Step | Agent | Result |
| --- | --- | --- | --- |
| 1 | Implement | opus/low | 4 commits |
| 1 | Review | opus/high, fresh | 3 findings (1 blocking) |
| 1 | Fix | sonnet/medium | 3 fixups |
| 2 | Review | opus/high, fresh | 1 finding |
| 2 | Fix | sonnet/medium | 1 fixup |
| closing | Review | opus/high, fresh | accepted, pull request opened |
```

If the closing review had still blocked, the last row would read `blocked: 2 open findings, reported to parent`, and the
parent would hand the block to a human.

## Changing the loop

A config can shorten or change the loop. This file allows one fix cycle instead of two; it must restate the whole
`patterns` section, because sections are replaced whole:

```yaml
# Allow only one fix cycle in the review loop.
patterns:
  review_loop:
    persona: sub-coordinator
    coordinator_profile: P2
    implement:
      by_novelty: {novel: P4M, adapt_pattern: P3b, pattern_exists: P3b}
      unit: task_agent
    review: {profile: P4, agent: reviewer, unit: task_agent, fresh_context: true}
    fix: {profile: P2, unit: task_agent}
    max_cycles: 1
    closing_review: true
    on_exhausted: human
    why: one fix cycle, then a human
  decompose:
    persona: coordinator
    coordinator_profile: P2
    why: a Sonnet coordinator decomposes and delegates
```

```sh
rung select --rules rules-loops.yaml --fields id,max_cycles,closing_review,on_exhausted < s6.json
```

```json
{"id":"login-throttle","max_cycles":1,"closing_review":true,"on_exhausted":"human"}
```
