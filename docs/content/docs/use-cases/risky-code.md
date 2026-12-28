---
title: "Risky code"
description: "How blocks in critical and ordinary risk domains are selected."
icon: "warning"
weight: 310
---

A block is *risky* when `writes_code` is true and `risk_domains` is not empty. What happens next depends on **which**
domain, and on whether the block is **certain** or **uncertain** (see
[selection criteria](../selection/selection-criteria.md#r4-critical-and-ordinary-risk-certain-and-uncertain-blocks)).

| Class | Domains | Meaning |
| --- | --- | --- |
| Critical | `security`, `auth`, `crypto`, `secrets` | Mistakes are silent; tests rarely catch them. |
| Ordinary | `data_migration`, `billing`, `public_api`, `concurrency`, `infra_deploy` | Mistakes are usually caught by tests when the block is verifiable. |

## 1. A critical domain always loops

A secrets-handling block with an exact spec, an existing pattern and unit tests is as certain as code gets, and it still
loops (R4a). The loop's steps are shown in full on [the review loop page](review-loop.md).

```json
{
  "id": "vault-key-rotation",
  "work_kind": "implement",
  "writes_code": true,
  "verifier": "unit_tests",
  "spec_precision": "exact",
  "novelty": "pattern_exists",
  "risk_domains": ["secrets"],
  "independent_seams": 1,
  "est_context_tokens": 50000,
  "depth": 0,
  "attempt": 0
}
```

```sh
rung select --fields id,pattern,profile,model_family,effort,requires_independent_review,next_on_failure,rule,rationale < s1.json
```

```json
{"id":"vault-key-rotation","pattern":"review_loop","profile":null,"model_family":null,"effort":null,"requires_independent_review":true,"next_on_failure":"human","rule":"R4a","rationale":"review_loop (sub-coordinator sonnet-medium) via R4a: risky code that is in a critical domain, novel, partly specified or weakly verified (novelty=pattern_exists, spec_precision=exact, verifier=unit_tests); Opus implements and reviews in fresh contexts, Sonnet coordinates and applies fixes."}
```

## 2. An ordinary domain on an uncertain block loops

A novel block in an ordinary domain has no cheap safety net, so it loops too.

```json
{
  "id": "schema-backfill",
  "work_kind": "implement",
  "writes_code": true,
  "verifier": "unit_tests",
  "spec_precision": "clear",
  "novelty": "novel",
  "risk_domains": ["data_migration"],
  "independent_seams": 1,
  "est_context_tokens": 50000,
  "depth": 0,
  "attempt": 0
}
```

```sh
rung select --fields id,pattern,profile,model_family,effort,requires_independent_review,next_on_failure,rule,rationale < s2.json
```

```json
{"id":"schema-backfill","pattern":"review_loop","profile":null,"model_family":null,"effort":null,"requires_independent_review":true,"next_on_failure":"human","rule":"R4a","rationale":"review_loop (sub-coordinator sonnet-medium) via R4a: risky code that is in a critical domain, novel, partly specified or weakly verified (novelty=novel, spec_precision=clear, verifier=unit_tests); Opus implements and reviews in fresh contexts, Sonnet coordinates and applies fixes."}
```

## 3. An ordinary domain on a certain block is R4b

A clear spec, an adaptable pattern and unit tests in an ordinary domain: Sonnet at high effort writes it (P3), and it is
reviewed. `review_policy` says who reviews, who fixes, and when the block converts to a loop.

```json
{
  "id": "invoice-rounding",
  "work_kind": "implement",
  "writes_code": true,
  "verifier": "unit_tests",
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
rung select --fields id,pattern,profile,model_family,effort,requires_independent_review,rule,review_policy < s3.json
```

```json
{"id":"invoice-rounding","pattern":"single","profile":"P3","model_family":"sonnet","effort":"high","requires_independent_review":true,"rule":"R4b","review_policy":{"fix":{"effort":"medium","model_family":"sonnet","profile":"P2"},"max_fix_rounds":2,"on_unresolved":"review_loop","reviewer":{"agent":"reviewer","effort":"high","model_family":"opus","profile":"P4"}}}
```

The reviewer is P4 (Opus at high effort), the fixer P2 (Sonnet at medium effort), and after `max_fix_rounds` (2)
unresolved rounds the block is handled as a review loop. The rationale echoes the three inputs that put the block here:

```sh
rung select --fields rationale < s3.json
```

```json
{"rationale":"sonnet-high (P3) via R4b: certain code in an ordinary risk domain: single implementer with an independent review (novelty=adapt_pattern, spec_precision=clear, verifier=unit_tests)."}
```

If the block were novel, partly specified or verified by less than unit tests, R4a would have matched instead (scenario 2).

## 4. Critical and ordinary together is critical

One critical domain is enough:

```json
{
  "id": "session-lock",
  "work_kind": "implement",
  "writes_code": true,
  "verifier": "unit_tests",
  "spec_precision": "clear",
  "novelty": "adapt_pattern",
  "risk_domains": ["auth", "concurrency"],
  "independent_seams": 1,
  "est_context_tokens": 50000,
  "depth": 0,
  "attempt": 0
}
```

```sh
rung select --fields id,pattern,profile,model_family,effort,requires_independent_review,next_on_failure,rule < s4.json
```

```json
{"id":"session-lock","pattern":"review_loop","profile":null,"model_family":null,"effort":null,"requires_independent_review":true,"next_on_failure":"human","rule":"R4a"}
```

## Choosing which domains are critical

`critical_domains` is data. [Changing the rules](../reference/changing-the-rules.md#change-a-section) shows moving `billing` into
it, which sends scenario 3 to the loop.
