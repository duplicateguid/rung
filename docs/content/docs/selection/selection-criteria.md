---
title: "Selection criteria"
description: "The profile ladder, the ordered rules, the user override, escalation and review."
icon: "checklist"
weight: 110
---

`rung select` turns a block descriptor (what a unit of work is) into a response (which model family and effort should
do it, and how). This page lists the ladder, the ordered rules, the user override, escalation and review. The rules
are data: they come from the [config](../reference/config.md), and the default rules are
[`default.yaml`](https://github.com/duplicateguid/rung/blob/main/projects/rung/internal/rules/default.yaml), which this page follows. [Rationale](rationale.md)
explains why they look this way; [Worked examples](worked-examples.md) and the [use cases](../use-cases/_index.md) run
them.

## Profile ladder

A profile is a named pair of model family and effort. `rung ladder` prints the ladder in effect.

| Profile | Name | Family | Effort | Escalates to | Use when |
| --- | --- | --- | --- | --- | --- |
| P0 | Scout | haiku | low | P2L | Read-only exploration, grep and triage, log summarising. |
| P1 | Mechanical | mai | low | P2L | Rename, move, format or bump: correct without understanding semantics, and a build or lint verifies it. |
| P2L | Build-lite | mai | medium | P2 | An exact spec, an existing pattern and a verifier: specified multi-file edits, cloned tests, lint fixes, trivial conflicts. |
| P2 | Build | sonnet | medium | P3 | Default implementation: adapt a pattern, make small design decisions. |
| P3 | Build+ (verifiable) | sonnet | high | P4 | Bounded, verifiable, hard work: debugging with a failing-test repro, novel logic with a test oracle. |
| P3b | Judge-lite (no verifier) | opus | low | P4M | No automatic verifier and a pattern to adapt; always independently reviewed. |
| P4M | Reason-lite | opus | medium | P4 | The planner (no risk), reviews without risk, novel work with no verifier. |
| P4 | Reason | opus | high | human | Security review, review of risky blocks, and the review step of the loop. |

The response names a model family, never a concrete model id: `model_id` is always `null`, and whoever spawns the
worker resolves the family to a model. The names above are the defaults; a [config](../reference/config.md) can change any row.
`mai` is a GitHub Copilot family; under the `claude` [target](#targets) P1 and P2L run on haiku instead.

**P4 is the ceiling, and it is reserved for judgment.** There is no frontier profile, and `xhigh` and `max` are never
selected automatically. A failure at P4 returns `human`, and a person may then choose a higher setting explicitly.

## Decision tree

The tree is drawn in three parts. Each part is interactive: zoom and pan inside the frame, or open it full
screen with the link under it.

### Retry, spec and size checks (R0 to R2)

{{< archify name="selection-r0-r2" title="Decision tree, part 1: retry, spec and size checks (R0 to R2)" height="70vh" >}}

### Routing by work kind (R3)

{{< archify name="selection-r3" title="Decision tree, part 2: routing by work kind (R3)" height="70vh" >}}

### Risk and verification (R4 to R8)

{{< archify name="selection-r4-r8" title="Decision tree, part 3: risk and verification (R4 to R8)" height="85vh" >}}

<details>
<summary>The whole tree as one Mermaid diagram</summary>

```mermaid {title="Decision tree" height="80vh"}
flowchart TD
  S([Block descriptor]) --> R0{attempt >= 1?}
  R0 -- yes --> ESC["R0: base = select(attempt=0) incl. U0<br/>step up the ladder 'attempt' times<br/>past P4 or attempt >= 3 → human<br/>prior_failure=worker_escalated_ambiguity → refine_spec"]
  R0 -- no --> R1{"spec_precision = ambiguous<br/>and work_kind not in review, security_review, explore, plan?"}
  R1 -- yes --> REF["R1: refine_spec<br/>back to the coordinator; no worker"]
  R1 -- no --> R2{"work_kind in implement, debug, test<br/>and (independent_seams >= 3 or est_context_tokens > 150000)?"}
  R2 -- yes --> R2a{depth = 0?}
  R2a -- yes --> DEC["R2: decompose<br/>sub-coordinator P2; run the tree on each child at depth 1"]
  R2a -- no --> DEC2["R2b: refine_spec<br/>no nested sub-coordinators"]
  R2 -- no --> R3{work_kind}

  R3 -- plan --> PL{risk_domains not empty?}
  PL -- yes --> PLa["R3.0a: P4"]
  PL -- no --> PLb["R3.0b: P4M"]
  R3 -- coordinate --> CO["R3.1: P2"]
  R3 -- security_review --> P4s["R3.2: P4"]
  R3 -- review --> RV{risk_domains not empty?}
  RV -- yes --> P4b["R3.3: P4"]
  RV -- no --> P4Mb["R3.4: P4M"]
  R3 -- explore --> P0a["R3.5: P0"]

  R3 -- "mechanical_edit / docs / implement / test / debug" --> R4{"writes_code and risk_domains not empty?"}
  R4 -- yes --> CR{"critical domain, or an uncertain block?"}
  CR -- yes --> LOOP["R4a: review_loop"]
  CR -- no --> P3r["R4b: P3 plus independent review<br/>2 unresolved fix rounds → review_loop"]
  R4 -- no --> R5{"needs_code_understanding = false<br/>and verifier >= lint_build?"}
  R5 -- yes --> P1a["R5: P1"]
  R5 -- no --> R6{work_kind = debug?}
  R6 -- yes --> DB{verifier = failing_test_repro?}
  DB -- yes --> P3a["R6.1: P3"]
  DB -- no --> P4d["R6.2: review_loop (single P4 if writes_code is false)"]
  R6 -- no --> R7{"verifier in none, human_read?"}
  R7 -- yes --> NV{novelty}
  NV -- pattern_exists --> P2a["R7.1: P2 plus independent review"]
  NV -- adapt_pattern --> P3ba["R7.2: P3b plus independent review"]
  NV -- novel --> P4Mc["R7.3: P4M plus independent review"]
  R7 -- no --> V{"spec_precision and novelty"}
  V -- "exact and pattern_exists" --> P2Lb["R8.1: P2L"]
  V -- "novel or spec = partial" --> P3c["R8.3: P3"]
  V -- otherwise --> P2b["R8.2: P2"]
```

</details>

## Ordered rules

Rules are evaluated top to bottom and the **first match wins**. R8.3 is evaluated before R8.2, because R8.2 is the
catch-all. The rule ids below are the `id` fields of the `rules` section of the config, and the `rule` field of every
response.

| Rule | Condition | Result | Rationale |
| --- | --- | --- | --- |
| **R0** | `attempt >= 1` | With `prior_failure = worker_escalated_ambiguity`: `refine_spec`. Otherwise compute the attempt-0 result **including U0**; if it is `single` or `decompose`, step that profile up `attempt` times. Past P4, at `attempt >= 3`, or from an off-ladder override (effective effort `xhigh` or `max`): `human`. A code-writing `single` block stepped into P4 becomes a `review_loop` (rule `R0`); a `review_loop` retried at `attempt >= 1` is `human`, never another loop. | Escalate one rung on evidence. The override sets the escalation starting point, and the stepped result uses the new profile's ladder effort. A `decompose` base escalates its P2 sub-coordinator P2, P3, P4 and then `human`, keeping the pattern `decompose` under rule `R0`; a `refine_spec` base is returned unchanged with its own rule id. |
| **R1** | `spec_precision = ambiguous` and `work_kind` not in {review, security_review, explore, plan} | `refine_spec` | The spec is the defect, not the model. |
| **R2** | `work_kind` in {implement, debug, test}, and (`independent_seams >= 3` or `est_context_tokens > 150000`), and `depth = 0` | `decompose`, with a P2 sub-coordinator | Large blocks are split, not given more effort. |
| **R2b** | The same size test with `depth > 0` | `refine_spec` | No nested sub-coordinators. |
| **R3.0a** | `plan` with a non-empty `risk_domains` | P4 | The plan fixes every later model and effort choice, so planning risky work gets the strongest profile. |
| **R3.0b** | `plan` | P4M | Planning is the reasoning-heavy work a coordinator delegates; Opus at medium is the floor. |
| **R3.1** | `coordinate` | P2 | Coordination is bookkeeping; planning and review are separate sessions. |
| **R3.2** | `security_review` | P4 | Security judgment gets the strongest automatic profile. |
| **R3.3** | `review` with a non-empty `risk_domains` | P4 | Risky diffs get high-effort review. |
| **R3.4** | `review` | P4M | Review without risk, at medium effort. |
| **R3.5** | `explore` | P0 | Read-only and cheap to re-run. The rationale flags `est_context_tokens > 100000` (`flag_context_over`), because a large context can move into a higher price tier. |
| **R4a** | `writes_code`, a non-empty `risk_domains`, and either a critical domain (`critical_domains`: `security`, `auth`, `crypto`, `secrets`) or an ordinary domain on an *uncertain* block | `review_loop` | Mistakes in critical domains are silent and tests rarely catch them, so they always loop, however certain the block looks. Uncertain ordinary-risk work loops too. |
| **R4b** | `writes_code` and a non-empty `risk_domains` (reached only when R4a did not match: ordinary domains, certain block) | P3 plus review | A tested, well-specified block in an ordinary domain does not need Opus to write it: Sonnet at high implements, Opus at high reviews, Sonnet at medium fixes. `review_policy` records this. |
| **R5** | `needs_code_understanding = false` and `verifier >= lint_build` | P1 | Mechanical and machine-verified. |
| **R6.1** | `debug` with `failing_test_repro` | P3 | The repro is the oracle; Sonnet at high iterates cheaply against it. |
| **R6.2** | `debug` otherwise | `review_loop` (a single P4 when `writes_code` is false) | Debugging without a repro needs deliberation and an independent check of the fix. |
| **R7.1** | `verifier` in {none, human_read}, `pattern_exists` | P2 plus review | No verifier, but a pattern to copy. |
| **R7.2** | `verifier` in {none, human_read}, `adapt_pattern` | P3b plus review | Judged by reading: Opus at low does better than Sonnet at high without a verifier. |
| **R7.3** | `verifier` in {none, human_read}, `novel` | P4M plus review | Novel and unverifiable. |
| **R8.1** | Verified, `spec_precision = exact` and `pattern_exists` | P2L | The cheapest code-aware profile behind a verifier. |
| **R8.3** | Verified, `novel` or `spec_precision = partial` | P3 | Hard but checkable. |
| **R8.2** | Verified, otherwise (the catch-all) | P2 | Default build. |

### R4: critical and ordinary risk, certain and uncertain blocks

R4 splits code-writing blocks that carry a risk domain on the domain and on whether the block is *certain*:

- **Uncertain** means any of `novelty = novel`, `spec_precision = partial`, or a `verifier` weaker than `unit_tests`
  (`none`, `human_read`, `lint_build`). `ambiguous` specs never get here: R1 sends them to `refine_spec`.
- **Certain** means an `exact` or `clear` spec, `pattern_exists` or `adapt_pattern` novelty, and `unit_tests` or a
  stronger verifier (`failing_test_repro` and `integration_tests` count as certain).
- **Critical domains** (the `critical_domains` section) are `security`, `auth`, `crypto` and `secrets`.
  `data_migration`, `billing`, `public_api`, `concurrency` and `infra_deploy` are **ordinary** risk domains.

The response echoes the three inputs that decided the result (novelty, spec precision, verifier) in its rationale,
so a reviewer can challenge a descriptor that claimed certainty it did not have.

The scenarios below each have a descriptor and a real output in the [use cases](../use-cases/_index.md).

| # | Scenario | Rule | Result |
| --- | --- | --- | --- |
| 1 | Any critical domain, any certainty | `R4a` | Review loop ([risky code](../use-cases/risky-code.md)) |
| 2 | Ordinary risk domain only, uncertain (novel, partial spec or weak verifier) | `R4a` | Review loop |
| 3 | Ordinary risk domain only, certain | `R4b` | Single plus review: Sonnet at high implements, Opus at high reviews, Sonnet at medium fixes; the loop after 2 unresolved fix rounds |
| 4 | Critical and ordinary domains together | `R4a` | Treated as critical |
| 5 | Review loop, novel block | `R4a` | The implement step runs at Opus-medium ([review loop](../use-cases/review-loop.md)) |
| 6 | Review loop, block that is not novel | `R4a` | The implement step runs at Opus-low |
| 7 | Debug with a risk domain | `R4a` | R4 matches before R6, so scenarios 1 to 4 apply ([debugging](../use-cases/debugging-and-escalation.md)) |
| 8 | Debug, no risk, no repro | `R6.2` | Review loop |
| 9 | Debug, no risk, failing repro | `R6.1` | A single Sonnet-high worker, no mandatory review |
| 10 | Code-writing block escalated by R0 into P4 | `R0` | Review loop |
| 11 | Review loop already run | `R0` | Human; no further model |
| 12 | Security review | `R3.2` | Opus-high ([reviews](../use-cases/reviews-and-unchanged-paths.md)) |
| 13 | Review of a block with a risk domain | `R3.3` | Opus-high |
| 14 | Review of a block without a risk domain | `R3.4` | Opus-medium |
| 15 | `decompose` sub-coordinator | `R2` | Sonnet-medium (P2) |
| 16 | Explicit user override to P4 (U0) | `U0(R8.2)` | Opus-high, single |
| 17 | Novel work, no automatic verifier, no risk | `R7.3` | Opus-medium plus review |

## U0: the user override (a post-step)

After R0 to R8 are computed at attempt 0, a non-empty `user_override` is applied, unless the result is `human`. On a
retry, R0 steps up from the overridden result, so the override is never re-applied after escalation.

- `pattern = single` only lifts a decompose or refine result produced by **R2 or R2b**: R3 to R8 are then
  re-evaluated. R0 and R1 results stand.
- `pattern = decompose` at depth 0 forces R2's result (`decompose`, P2, rule `U0(R2)`) with the reason that
  decomposition was explicitly requested. It is a no-op at depth 1 or when the block is already decomposing.
- `profile` sets pattern `single` with that profile's ladder family and effort. Replacing a `review_loop` result keeps
  its review requirement (`requires_independent_review: true`). On an R2 or R2b result it first re-evaluates with
  R2 and R2b skipped, as `pattern = single` does, so the risk and review rules still apply.
- `effort` replaces the effort, **clamped** to the family's supported range, and is ignored for `refine_spec` and
  `human`. An effective `xhigh` or `max` is **off-ladder**: `next_on_failure` is `human` and a retry returns `human`.
- `rule` becomes `U0(<rule>)` only when the override changed the pattern, profile, rule or effective effort.

`pattern = decompose` combined with `profile` or `effort` is **rejected** (exit 2); neither request is silently
discarded. `pattern = single` combined with `profile` or `effort` is allowed.

Overrides are only ever set because a person asked. The adherence [audit](../audit/_index.md) takes the recorded ones with
`--overrides`, so a justified deviation is not reported as a mismatch.

## Execution location

After the profile is chosen, `execution_location` comes from the `execution` section. It is `cloud` only when
`cloud_enabled` is true, the descriptor has `local_only: false` (the default is `true`), the block is a
`child_session`, the pattern is `single`, the profile is P1, P2L or P2, and `work_kind` is not `coordinate` or `plan`.
Everything else (`review_loop`, `decompose`, task agents, P3 and above) is `local`; `refine_spec` and `human` give
`null`.

## Targets

Not every agent tool can spawn every family: Claude Code cannot spawn `mai`. Rather than a ladder per tool, the rules
keep one ladder and map families per tool with the `targets` section of the [config](../reference/config.md#targets). The
built-in `claude` target maps `mai` to `haiku`; the `copilot` target maps nothing.

The target is `--target`, else `RUNG_TARGET`, else the tool rung runs inside (`CLAUDECODE=1` is `claude`, a set
`COPILOT_AGENT_SESSION_ID` is `copilot`), else none; [commands](../commands.md#targets) has the details. The mapping is the
last step:

1. The rules, the user override (U0) and escalation (R0) select as described above, with the ladder's own families.
   The rule, the profile, `next_on_failure` and every `escalates_to` are profile ids and are not touched.
2. Every family in the response is mapped: the block's own, a review loop's coordinator and steps, and a review
   policy's reviewer and fixer.
3. A mapped effort is clamped to the new family's range in `families`. An unmapped family keeps its effort.

When the block's own family changes, the response keeps the family the rules chose in `selected_family`, names the
target in `target`, and the rationale says what runs instead. Without a target neither field appears, and the response
is the one described in [schema](../reference/schema.md#response). `rename.json` is a mechanical edit, which R5 sends to P1:

```json
{"id": "rename-fields", "work_kind": "mechanical_edit", "writes_code": true, "needs_code_understanding": false,
 "verifier": "lint_build", "spec_precision": "exact", "novelty": "pattern_exists", "risk_domains": [],
 "independent_seams": 1, "est_context_tokens": 20000, "depth": 0, "attempt": 0}
```

```sh
rung select --target claude < rename.json
```

```json
{
  "id": "rename-fields",
  "pattern": "single",
  "profile": "P1",
  "model_family": "haiku",
  "model_id": null,
  "effort": "low",
  "loop_cap": 2,
  "requires_independent_review": false,
  "next_on_failure": "P2L",
  "unit": "child_session",
  "pr_target": "integration",
  "execution_location": "local",
  "rule": "R5",
  "rationale": "mai-low (P1) via R5: mechanical edit that needs no code understanding and is machine-verified. Target claude runs mai-low as haiku-low.",
  "target": "claude",
  "selected_family": "mai"
}
```

Inside Claude Code the same block gets the same answer without the flag:

```sh
CLAUDECODE=1 rung select --fields model_family,selected_family,target < rename.json
```

```json
{"model_family":"haiku","selected_family":"mai","target":"claude"}
```

The [audit](../audit/audit-report.md#verdicts) applies the target named after each session's source, so a Claude Code spawn on
haiku for a P1 block is what it expects.

## Effort by kind of work

Effort buys deliberation where nothing else catches a mistake, and work behind a verifier needs less, because the
verifier is cheaper than thinking. The rules decide, but they follow this shape:

| Work kind | Effort | Why |
| --- | --- | --- |
| Top-level coordinator session | chosen by the user | Outside the selector; it does not plan. Planning is a child (`plan`, R3.0a and R3.0b). |
| Planning (`plan`) | medium (P4M), high with any risk domain (P4) | The plan fixes every later pair, so deliberation pays here. |
| Coordination (`coordinate`, `decompose`, `review_loop`) | medium (P2, Sonnet) | Effort is per session; keep these short and event-driven. |
| Review and security review | medium (no risk), high (risk, security) | Reviewers are the last line of defence. |
| Debug without a repro | high | Nothing else catches a wrong hypothesis. |
| Implementation | low to high by verifier and novelty | More effort only where no verifier catches mistakes or the work is novel. |
| Renames, formatting, bumps | low (P1, R5) | Verified by lint or build; no code understanding needed. |
| Docs | low to medium by verifier and novelty (R7.1 P2, R7.2 P3b, R7.3 P4M) | Verified only by reading, so independent review applies. |
| Read-only exploration | low | Cheap and re-runnable. |

**Opus-low or Sonnet-high.** Neither dominates. With a fast verifier choose Sonnet-high (P3); when correctness is
judged by reading choose Opus-low (P3b) plus independent review. Not for security work, which is P4.

## Decomposition

R2 decomposes `implement`, `debug` and `test` blocks with **3 or more independent seams** or **more than 150,000
estimated context tokens** at depth 0. The planner names the seams, and the breakdown reaches a **P2 sub-coordinator**
that delegates the children (selected at **depth 1**) and does no planning of its own. A child that is still too large
at depth 1 hits R2b (`refine_spec`): there are no nested sub-coordinators. The thresholds are a starting point to tune
(change them in both R2 and R2b). A person may override with `user_override.pattern`.

## Escalation, loop cap and `human`

- `loop_cap = 2`: a worker returns to the coordinator after 2 validation failures.
- The coordinator re-spawns with `attempt + 1` and the `prior_failure` reason. R0 steps one rung up per attempt,
  following `escalates_to`: P0 and P1 to P2L, P2L to P2, P2 to P3, P3 to P4, P4 to `human`; P3b to P4M to P4 to `human`.
  A `decompose` sub-coordinator climbs P2, P3, P4 and then `human`. For a code-writing block the step into P4 is the
  `review_loop` instead (`next_on_failure: review_loop`), and a loop is never retried as another loop.
- At most 3 attempts: `attempt >= 3` is `human`.
- `worker_escalated_ambiguity` never escalates a model: it returns `refine_spec`.

## Review requirements

`requires_independent_review` is `true` when the rule says so (R4a, R4b, R7.1 to R7.3) or when a code-writing block
lands on P3b or P4 (`review_when_code_profiles`), including via R0 or a U0 profile override. Blocks routed to the loop
get their reviews from the loop itself (a fresh-context reviewer at each step), not from a separate pass. An override
never removes a review the re-evaluated rule demands. A separate review pass is itself a `review` block:

- reviewed block with a non-empty `risk_domains`: R3.3, P4;
- otherwise: R3.4, P4M.

It runs after the block's pull request is merged, on the integration branch, not as a gate before the merge; its
findings become [added blocks](../use-cases/added-blocks.md) at `attempt: 0`. For R4b and `review_loop` blocks the review
inside the block, finished before the pull request is ready, is the "plus review", and no second review is scheduled.

## Changing the default of a profile

Each profile is a one-row change to the `ladder` section with no rule changes; see
[changing the rules](../reference/changing-the-rules.md).

## Known gaps

- **Descriptor honesty is the weak point.** The selector is only as good as the descriptor. A retry steps up the
  ladder, so an under-estimate corrects itself at the price of one failed attempt; nothing checks descriptors in a plan
  automatically.
- The thresholds (R2 seams and context, the loop cap, which profile is the scout) are starting points to tune from
  real use.
