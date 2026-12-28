---
title: "Debugging and escalation"
description: "Debug blocks, escalation after failed attempts, and loops that already ran."
icon: "bug_report"
weight: 330
---

## 7. Debug with a risk domain follows R4

R4 is evaluated before the debug rules, so a code-writing debug block in a risk domain is routed as in
[risky code](risky-code.md), even with a failing-test repro.

```json
{
  "id": "fix-login-race",
  "work_kind": "debug",
  "writes_code": true,
  "verifier": "failing_test_repro",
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
rung select --fields id,pattern,rule,rationale < s7.json
```

```json
{"id":"fix-login-race","pattern":"review_loop","rule":"R4a","rationale":"review_loop (sub-coordinator sonnet-medium) via R4a: risky code that is in a critical domain, novel, partly specified or weakly verified (novelty=adapt_pattern, spec_precision=clear, verifier=failing_test_repro); Opus implements and reviews in fresh contexts, Sonnet coordinates and applies fixes."}
```

## 8. Debug with no risk and no repro is a loop

Nothing else catches a wrong hypothesis, so the fix is looped (R6.2). With `writes_code: false` the result is a single
P4 session instead.

```json
{
  "id": "fix-flaky-sync",
  "work_kind": "debug",
  "writes_code": true,
  "verifier": "none",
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
rung select --fields id,pattern,requires_independent_review,next_on_failure,rule < s8.json
```

```json
{"id":"fix-flaky-sync","pattern":"review_loop","requires_independent_review":true,"next_on_failure":"human","rule":"R6.2"}
```

## 9. Debug with a failing repro is a single worker

The repro is the oracle, so Sonnet at high effort iterates against it (R6.1), with no mandatory review.

```json
{
  "id": "fix-parser-crash",
  "work_kind": "debug",
  "writes_code": true,
  "verifier": "failing_test_repro",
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
rung select --fields id,pattern,profile,model_family,effort,requires_independent_review,next_on_failure,rule < s9.json
```

```json
{"id":"fix-parser-crash","pattern":"single","profile":"P3","model_family":"sonnet","effort":"high","requires_independent_review":false,"next_on_failure":"review_loop","rule":"R6.1"}
```

## 10. R0 stepping a code-writing block into P4 becomes the loop

A block selected at P3 (novel, verified) that fails once is re-spawned with `attempt: 1`. R0 steps it up one rung, to
P4, and a code-writing block never runs alone at P4: it becomes a review loop.

```json
{
  "id": "tune-cache",
  "work_kind": "implement",
  "writes_code": true,
  "verifier": "unit_tests",
  "spec_precision": "clear",
  "novelty": "novel",
  "risk_domains": [],
  "independent_seams": 1,
  "est_context_tokens": 50000,
  "depth": 0,
  "attempt": 1
}
```

```sh
rung select --fields id,pattern,rule,next_on_failure,rationale < s10.json
```

```json
{"id":"tune-cache","pattern":"review_loop","rule":"R0","next_on_failure":"human","rationale":"review_loop (sub-coordinator sonnet-medium) via R0: verifiable, but novel or partially specified; escalated 1 step(s) after failure into the review loop; Opus implements and reviews in fresh contexts, Sonnet coordinates and applies fixes."}
```

The same block at `attempt: 0` is P3 under R8.3, with `next_on_failure: review_loop`.

## 11. A loop that already ran is human

A `review_loop` block retried at `attempt: 1` is never another loop:

```json
{
  "id": "vault-key-rotation-retry",
  "work_kind": "implement",
  "writes_code": true,
  "verifier": "unit_tests",
  "spec_precision": "exact",
  "novelty": "pattern_exists",
  "risk_domains": ["secrets"],
  "independent_seams": 1,
  "est_context_tokens": 50000,
  "depth": 0,
  "attempt": 1
}
```

```sh
rung select --fields id,pattern,profile,rule,next_on_failure,rationale < s11.json
```

```json
{"id":"vault-key-rotation-retry","pattern":"human","profile":null,"rule":"R0","next_on_failure":null,"rationale":"human via R0: the review loop already ran and is never retried as another loop, so a human decides."}
```

## Other escalations

**Two failures.** A block at P2 selected at `attempt: 2` has stepped up twice (P2, P3, P4), and as it writes code, P4 is a
loop:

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
  "attempt": 2,
  "prior_failure": "validation_failed"
}
```

```sh
rung select --fields id,pattern,rule,next_on_failure < retry2.json
```

```json
{"id":"add-export-flag","pattern":"review_loop","rule":"R0","next_on_failure":"human"}
```

**Ambiguity never buys a bigger model.** A retry whose failure was `worker_escalated_ambiguity` returns the block to
the coordinator to refine the spec:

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
  "prior_failure": "worker_escalated_ambiguity"
}
```

```sh
rung select --fields id,pattern,rule,rationale < ambig_retry.json
```

```json
{"id":"add-export-flag","pattern":"refine_spec","rule":"R0","rationale":"refine_spec via R0: worker escalated ambiguity, so the spec must be refined."}
```

**An off-ladder override has nothing above it.** `effort: max` is not a rung of the ladder, so a block at that effort
goes to a person on failure:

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
  "attempt": 0,
  "user_override": {"effort": "max"}
}
```

```sh
rung select --fields id,profile,effort,rule,next_on_failure < override_effort.json
```

```json
{"id":"add-export-flag","profile":"P2","effort":"max","rule":"U0(R8.2)","next_on_failure":"human"}
```
