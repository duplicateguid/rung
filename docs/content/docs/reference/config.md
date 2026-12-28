---
title: "Config reference"
description: "The sections of the rules file."
icon: "settings"
weight: 220
---

The rules are a YAML file with a fixed set of top-level sections. The built-in file is
[`default.yaml`](https://github.com/duplicateguid/rung/blob/main/projects/rung/internal/rules/default.yaml); its comments say what each section and rule is for.
The shape of the file is the JSON schema [`schemas/config.schema.json`](https://github.com/duplicateguid/rung/blob/main/schemas/config.schema.json), which
`rung schema config` prints. An editor that runs a YAML language server validates a config file against it; the first
line that `rung config init` writes points at it. How a file is found and layered is in
[changing the rules](changing-the-rules.md#where-the-rules-come-from).

A file is decoded strictly and validated when it loads. An unknown key, a missing key, a value outside its enum, a
profile that is not on the ladder is an error that exits 2, and the message names the file and the key. A rules list
with no catch-all loads, but `rung select` fails (exit 2) for a descriptor that no rule matches.

## Sections

| Section | Purpose |
| --- | --- |
| `version` | The config format version. |
| `loop_cap` | Validation failures a worker works through before it hands back to the coordinator (default 2). |
| `effort_order`, `verifier_order` | The orderings, lowest first, used to clamp efforts and to compare verifiers (`verifier_gte`, `verifier_lt`). |
| `defaults` | Values assumed for the optional request fields a descriptor leaves out: `needs_code_understanding`, `prior_failure` and `user_override`. |
| `families` | Per model family, the `min_effort` and `max_effort` it accepts. A requested effort outside the range is clamped. |
| `ladder_order` | Every ladder key, lowest first. "Latest in ladder order" resolution uses it, never the order of keys in a file. It must list the same keys as `ladder`. |
| `ladder` | Profile to `{name, model_family, effort, escalates_to}`. `escalates_to` is a profile or `human`. |
| `review_when_code_profiles` | Profiles that force an independent review for code-writing blocks (default P3b and P4). |
| `critical_domains` | Risk domains that always route code-writing blocks to the review loop (R4a). Every entry must be a valid `risk_domains` value. |
| `unit_rules` | How `unit` and `pr_target` are derived: `child_session_work_kinds`, `child_session_patterns`, and the `pr_target_placeholder` used when a descriptor names no `integration_branch`. |
| `execution` | Cloud routing for `execution_location`: `cloud_enabled` (the master switch), `cloud_profiles`, `cloud_patterns` and `cloud_excluded_work_kinds`. |
| `patterns` | The shape of `decompose` (persona, coordinator profile, reason) and `review_loop` (persona, coordinator profile, the implement profile by novelty, the review and fix steps, `max_cycles`, `closing_review` and `on_exhausted`). |
| `escalation` | R0: `max_attempt`, the ambiguity failure value and the text for each outcome, `code_loop_profile` and `code_loop_pattern` (the profile whose step becomes a review loop), and `off_ladder_efforts`. |
| `override` | U0: the rule skipped by `pattern: single` (`single_skips`), the rule forced by `pattern: decompose` and its reason, and the notes. |
| `rules` | The ordered list of rules. Each has an `id`, a `when` predicate, a `then` action and a `why`. |
| `targets` | Per agent tool, the model families it runs in place of ones it cannot spawn; optional. See below. |
| `pricing` | The audit's price table; optional. See below. |

A file that overrides a section replaces it whole. Writing only `critical_domains` changes only that section; writing
`ladder` with a profile that `ladder_order` does not list (the built-in one, when you do not override it) is an error.

## Rules

Each entry of `rules` has this shape:

```yaml
- id: R4b
  when:
    all:
      - {field: writes_code, op: eq, value: true}
      - {field: risk_domains, op: nonempty}
  then:
    pattern: single
    profile: P3
    review: true
  why: "certain code in an ordinary risk domain: single implementer with an independent review"
  echo_inputs: true
```

- **`when`** is a predicate: `all: [...]` (every child holds; an empty list always holds, which makes the catch-all),
  `any: [...]` (some child holds), or a leaf `{field, op, value}`. A leaf compares a descriptor field with an
  operator against an inline `value`, or against a named list with `value_ref` (`critical_domains`).
- **Operators** are `eq`, `in`, `not_in`, `gte`, `gt`, `nonempty`, `empty`, `intersects` (a list field shares a value
  with the given list), `verifier_gte` and `verifier_lt` (compare a verifier with `verifier_order`).
- **`then`** holds `pattern` (`single`, `decompose`, `review_loop`, `refine_spec` or `human`), and optionally
  `profile`, `review: true`, `review_policy` (`reviewer_profile`, `fix_profile`, `max_fix_rounds`, `on_unresolved`) and
  `code_pattern` (the pattern used instead when `writes_code` is true; R6.2 uses it for the review loop).
- **`why`** is the reason text that appears in the response's `rationale`. `flag_context_over` adds a note when
  `est_context_tokens` is above the value, and `echo_inputs: true` echoes the novelty, spec precision and verifier
  that decided the rule.
- Rules are evaluated in order and the first match wins. The last rule must be a catch-all (`when: {all: []}`).

The [selection criteria](../selection/selection-criteria.md#ordered-rules) describe the default rules one by one.

## Pricing

`pricing` is the table the [audit](../audit/audit-report.md#cost) prices calls with, in US dollars per million tokens. It has
`rates` (a named row of `input`, `cached_input`, `output`, optional cache-write rates, an optional `long_prompt` tier
and an optional `fast` rate), `models` (an ordered list of `{match, rate}` patterns; the first match on the lower-cased
model id wins; a model that matches nothing is unpriced) and `modifiers` (the speed and inference-geography values that
change a call's price). The comments of the default file give the source and the date of its figures; prices change,
so check them before relying on a cost.

## Targets

`targets` maps model families per agent tool. The ladder and the rules are shared by every tool, and a selection is
mapped only after the rules, the user override and escalation have made it, so a target changes which family runs a
profile, never which profile is chosen. Each target has one key, `families`, from a family the tool cannot spawn to
the family it runs instead; a family without an entry is unchanged. The built-in targets:

```yaml
targets:
  claude:
    families: {mai: haiku}
  copilot:
    families: {}
```

A target name matches `[a-z][a-z0-9-]*`. Both sides of a mapping must be families, and the family mapped to must have
limits in `families`, because the effort is clamped to its range. Which target applies, and how the response shows the
mapping, is in [selection criteria](../selection/selection-criteria.md#targets).

Like any section, a `targets` in your file replaces the built-in one whole, so list every target you use. To run the
mai profiles on Sonnet in Claude Code:

```yaml
# Claude Code runs the mai profiles on sonnet instead of haiku.
targets:
  claude:
    families: {mai: sonnet}
  copilot:
    families: {}
```

```sh
rung ladder --rules rules-targets.yaml --target claude
```

| Profile | Name | Model family | Effort | Escalates to |
|---|---|---|---|---|
| P0 | Scout | haiku | low | P2L |
| P1 | Mechanical | sonnet (from mai) | low | P2L |
| P2L | Build-lite | sonnet (from mai) | medium | P2 |
| P2 | Build | sonnet | medium | P3 |
| P3 | Build+ (verifiable) | sonnet | high | P4 |
| P3b | Judge-lite (no verifier) | opus | low | P4M |
| P4M | Reason-lite | opus | medium | P4 |
| P4 | Reason | opus | high | human |

## Look at the rules in effect

```sh
rung ladder
```

Run outside an agent tool, or with `--target ''`, it prints the ladder with no target. Inside Claude Code it maps the
families for `claude`, as `rung ladder --target claude` does.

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

```sh
rung config show --rules rules-critical.yaml | head -n 12
```

```yaml
version: "0.4"
loop_cap: 2
effort_order:
  - low
  - medium
  - high
  - xhigh
  - max
verifier_order:
  - none
  - human_read
  - lint_build
```

`rung ladder --json` and `rung config show` print the same data for scripts and for copying into a new file.
