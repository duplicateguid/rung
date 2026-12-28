---
title: "Added blocks"
description: "Review fixes, merges and re-runs added mid-flight."
icon: "add_box"
weight: 350
---

Work that was not a row in the approved plan (review-fix rounds, merges, re-runs) is easy to spawn by hand on whatever
model is to hand, which is where cost drifts. The rule that prevents it: **no spawn without a selector result.**

## The rule

Any work not already in the plan must, **before it is spawned**:

1. be added to the plan and to `blocks.json` with an **origin-revealing id** (`R2-review-fixes`, `M1-merge-main`);
2. get a full descriptor;
3. be run through `rung select`, using the result **unchanged**. A different pair needs a recorded override
   (`user_override` with `pattern`, `profile` or `effort` only), never a silent hand-pick. The reason for an override
   goes in the plan, and in the audit's `--overrides` file;
4. be recorded with the resolved model, effort and rule.

The [audit](../audit/_index.md) reports any spawn with no matching block, and exits 1 until that is fixed or justified.

| Added work | Descriptor | Usual result |
| --- | --- | --- |
| Apply enumerated review findings | `implement`, spec `exact`, `pattern_exists`, the repository's verifier, and the **parent's `risk_domains`** | P2L or P2; the loop's fix step if risky |
| Merge or resolve conflicts | `mechanical_edit` if trivial, else `implement` with a `clear` spec; verifier at least `lint_build` | P1, P2L or P2 |
| Requirement change or new scope | Written fresh by the planner | Per the rules |
| Re-run of a failed block | The original descriptor, with `attempt + 1` and `prior_failure` set | R0 |

## Review fixes

Review fixes on an already merged block are a **new block** at `attempt: 0`. A parent with no risk domain gives a cheap
result:

```json
{
  "id": "R1-review-fixes",
  "work_kind": "implement",
  "writes_code": true,
  "verifier": "unit_tests",
  "spec_precision": "exact",
  "novelty": "pattern_exists",
  "risk_domains": [],
  "independent_seams": 1,
  "est_context_tokens": 50000,
  "depth": 0,
  "attempt": 0,
  "integration_branch": "feature/export"
}
```

```sh
rung select --fields id,pattern,profile,model_family,effort,unit,pr_target,rule < fix_round.json
```

```json
{"id":"R1-review-fixes","pattern":"single","profile":"P2L","model_family":"mai","effort":"medium","unit":"child_session","pr_target":"feature/export","rule":"R8.1"}
```

If the parent carried a risk domain, the fixes inherit it. They are code, so they take the risky-code route:

```json
{
  "id": "R2-review-fixes",
  "work_kind": "implement",
  "writes_code": true,
  "verifier": "unit_tests",
  "spec_precision": "exact",
  "novelty": "pattern_exists",
  "risk_domains": ["auth"],
  "independent_seams": 1,
  "est_context_tokens": 50000,
  "depth": 0,
  "attempt": 0,
  "integration_branch": "feature/export"
}
```

```sh
rung select --fields id,pattern,rule,rationale < fix_round_risky.json
```

```json
{"id":"R2-review-fixes","pattern":"review_loop","rule":"R4a","rationale":"review_loop (sub-coordinator sonnet-medium) via R4a: risky code that is in a critical domain, novel, partly specified or weakly verified (novelty=pattern_exists, spec_precision=exact, verifier=unit_tests); Opus implements and reviews in fresh contexts, Sonnet coordinates and applies fixes."}
```

## Merges

A conflict that needs judgment is an `implement` block with a clear spec. A mechanical merge, correct without
understanding the code and verified by a build, is cheaper:

```json
{
  "id": "M1-merge-main",
  "work_kind": "mechanical_edit",
  "writes_code": true,
  "verifier": "lint_build",
  "spec_precision": "exact",
  "novelty": "pattern_exists",
  "risk_domains": [],
  "independent_seams": 1,
  "est_context_tokens": 50000,
  "depth": 0,
  "attempt": 0,
  "needs_code_understanding": true,
  "integration_branch": "feature/export"
}
```

```sh
rung select --fields id,profile,model_family,effort,rule < merge.json
```

```json
{"id":"M1-merge-main","profile":"P2L","model_family":"mai","effort":"medium","rule":"R8.1"}
```

## Re-runs of a failed block

A re-run is the original descriptor with `attempt` and `prior_failure` changed. R0 steps it up one rung from the
attempt-0 result:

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
  "attempt": 1,
  "prior_failure": "validation_failed"
}
```

```sh
rung select --fields id,pattern,profile,model_family,effort,rule,next_on_failure < rerun.json
```

```json
{"id":"add-export-flag","pattern":"single","profile":"P3","model_family":"sonnet","effort":"high","rule":"R0","next_on_failure":"review_loop"}
```
