---
title: "Reviews and other paths"
description: "Reviews, decomposition, overrides and unverified work."
icon: "rate_review"
weight: 340
---

Reviews are blocks too: they get a descriptor and a selection. These paths are not affected by the risk rules.

## 12. Security review: Opus-high

```json
{
  "id": "audit-auth-flow",
  "work_kind": "security_review",
  "writes_code": false,
  "verifier": "human_read",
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
rung select --fields id,pattern,profile,model_family,effort,unit,rule < s12.json
```

```json
{"id":"audit-auth-flow","pattern":"single","profile":"P4","model_family":"opus","effort":"high","unit":"task_agent","rule":"R3.2"}
```

## 13. Review of a block with a risk domain: Opus-high

```json
{
  "id": "review-invoice-rounding",
  "work_kind": "review",
  "writes_code": false,
  "verifier": "human_read",
  "spec_precision": "clear",
  "novelty": "adapt_pattern",
  "risk_domains": ["billing"],
  "independent_seams": 1,
  "est_context_tokens": 50000,
  "depth": 0,
  "attempt": 0
}
```

```sh
rung select --fields id,profile,model_family,effort,unit,rule < s13.json
```

```json
{"id":"review-invoice-rounding","profile":"P4","model_family":"opus","effort":"high","unit":"task_agent","rule":"R3.3"}
```

## 14. Review with no risk domain: Opus-medium

```json
{
  "id": "review-docs-pass",
  "work_kind": "review",
  "writes_code": false,
  "verifier": "human_read",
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
rung select --fields id,profile,model_family,effort,unit,rule < s14.json
```

```json
{"id":"review-docs-pass","profile":"P4M","model_family":"opus","effort":"medium","unit":"task_agent","rule":"R3.4"}
```

## 15. A block too large to run as one is decomposed

Four independent seams at depth 0: R2 produces a `decompose` result, a Sonnet-medium sub-coordinator that delegates the
children.

```json
{
  "id": "split-report-engine",
  "work_kind": "implement",
  "writes_code": true,
  "verifier": "unit_tests",
  "spec_precision": "clear",
  "novelty": "adapt_pattern",
  "risk_domains": [],
  "independent_seams": 4,
  "est_context_tokens": 50000,
  "depth": 0,
  "attempt": 0
}
```

```sh
rung select --fields id,pattern,profile,model_family,effort,next_on_failure,rule,rationale < s15.json
```

```json
{"id":"split-report-engine","pattern":"decompose","profile":"P2","model_family":"sonnet","effort":"medium","next_on_failure":"P3","rule":"R2","rationale":"sonnet-medium (P2) via R2: block is large or has 3+ independent seams at depth 0, so a coordinator decomposes it."}
```

Each child is a descriptor at `depth: 1`. A child that is still too large is not decomposed again (R2b), because
sub-coordinators do not nest:

```json
{
  "id": "split-report-engine-1",
  "work_kind": "implement",
  "writes_code": true,
  "verifier": "unit_tests",
  "spec_precision": "clear",
  "novelty": "adapt_pattern",
  "risk_domains": [],
  "independent_seams": 4,
  "est_context_tokens": 50000,
  "depth": 1,
  "attempt": 0
}
```

```sh
rung select --fields id,pattern,profile,rule,rationale < child.json
```

```json
{"id":"split-report-engine-1","pattern":"refine_spec","profile":null,"rule":"R2b","rationale":"refine_spec via R2b: block is still too large at depth 1; no nested sub-coordinators."}
```

## 16. A user override to P4 is a single Opus-high worker

`user_override` is only ever set because a person asked. The override replaces the profile, and the rule shows it as
`U0(R8.2)`:

```json
{
  "id": "pin-cache-profile",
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
  "user_override": {"profile": "P4"}
}
```

```sh
rung select --fields id,pattern,profile,model_family,effort,rule,next_on_failure < s16.json
```

```json
{"id":"pin-cache-profile","pattern":"single","profile":"P4","model_family":"opus","effort":"high","rule":"U0(R8.2)","next_on_failure":"human"}
```

## 17. Novel work with no automatic verifier: Opus-medium plus review

```json
{
  "id": "novel-heuristic",
  "work_kind": "implement",
  "writes_code": true,
  "verifier": "none",
  "spec_precision": "partial",
  "novelty": "novel",
  "risk_domains": [],
  "independent_seams": 1,
  "est_context_tokens": 50000,
  "depth": 0,
  "attempt": 0
}
```

```sh
rung select --fields id,profile,model_family,effort,requires_independent_review,rule < s17.json
```

```json
{"id":"novel-heuristic","profile":"P4M","model_family":"opus","effort":"medium","requires_independent_review":true,"rule":"R7.3"}
```

## Planning and coordination

A planning block is not a code block. Planning with no risk domain is P4M (R3.0b), and with a risk domain P4 (R3.0a):

```sh
rung select --fields id,profile,model_family,effort,unit,pr_target,rule < plan.json
```

```json
{"id":"PLAN","profile":"P4M","model_family":"opus","effort":"medium","unit":"child_session","pr_target":null,"rule":"R3.0b"}
```

```sh
rung select --fields id,profile,model_family,effort,rule < plan_risk.json
```

```json
{"id":"PLAN","profile":"P4","model_family":"opus","effort":"high","rule":"R3.0a"}
```

Coordination is P2 (R3.1):

```sh
rung select --fields id,profile,model_family,effort,rule < coord.json
```

```json
{"id":"COORD","profile":"P2","model_family":"sonnet","effort":"medium","rule":"R3.1"}
```

## Giving a block a real pull request target

A `child_session` result carries a `pr_target`. It is the placeholder `integration` unless the descriptor names an
`integration_branch`:

```sh
rung select --fields id,unit,pr_target < default.json
```

```json
{"id":"add-export-flag","unit":"child_session","pr_target":"integration"}
```

```sh
rung select --fields id,unit,pr_target < pr.json
```

```json
{"id":"add-export-flag","unit":"child_session","pr_target":"feature/export"}
```
