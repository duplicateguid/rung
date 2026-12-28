---
title: "Changing the rules"
description: "Write your own config and check it."
icon: "edit"
weight: 230
---

All selection policy is data. Ordinary changes need no code change: write a config file, check it, and use it.

## Where the rules come from

1. The built-in rules, embedded in the binary (the file is
   [`default.yaml`](https://github.com/duplicateguid/rung/blob/main/projects/rung/internal/rules/default.yaml), whose comments explain each section and rule).
2. Your user config file, `$XDG_CONFIG_HOME/rung/config.yaml` (`~/.config/rung/config.yaml` without
   `XDG_CONFIG_HOME`). `rung config path` prints where it is read from.
3. A file named with `--rules`, which is used **instead of** the user config file.

A file replaces whole top-level sections of the layer below it. Nothing is deep-merged, so a section you override must
be complete. The merged result is decoded strictly and validated, so a missing, unknown or null key is an error.

```sh
rung config path
```

```text
~/.config/rung/config.yaml
```

## Start from the defaults

`rung config init` writes every built-in section to the user config file, with its first line pointing editors that run
a YAML language server at the config schema. A file written like that stops following changes to the built-in rules, so
delete the sections you did not change.

```sh
rung config init
```

```text
~/.config/rung/config.yaml
```

Running it again refuses to overwrite the file:

```sh
rung config init
```

```text
error: ~/.config/rung/config.yaml already exists; pass --force to overwrite it
# exit status 2
```

`--force` overwrites an existing file. `rung config show` prints the rules in effect, as YAML, with your sections
applied.

```sh
rung config show | head -n 14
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
  - unit_tests
  - failing_test_repro
```


## Change a section

To treat `billing` like the critical domains, write a file with only that section:

```yaml
# Treat billing like the critical domains.
critical_domains: [security, auth, crypto, secrets, billing]
```

Without it a certain block in an ordinary domain is R4b. With it, the same block loops (R4a):

```sh
rung select --fields id,pattern,rule < s3.json
```

```json
{"id":"invoice-rounding","pattern":"single","rule":"R4b"}
```

```sh
rung select --rules rules-critical.yaml --fields id,pattern,rule < s3.json
```

```json
{"id":"invoice-rounding","pattern":"review_loop","rule":"R4a"}
```

A rules file is checked when it loads, and an invalid one exits 2 with a message that names the file and the key:

```sh
rung select --rules rules-bad-domain.yaml < s3.json
```

```text
error: rules-bad-domain.yaml: rules: "bogus" is not a valid risk_domain; allowed values: security, auth, crypto, secrets, data_migration, public_api, concurrency, infra_deploy, billing
# exit status 2
```

```sh
rung select --rules rules-unknown.yaml < s3.json
```

```text
error: rules-unknown.yaml: rules: unexpected field 'bogus'; allowed fields: version, loop_cap, effort_order, verifier_order, defaults, families, ladder_order, ladder, review_when_code_profiles, critical_domains, unit_rules, execution, patterns, escalation, override, rules, targets, pricing
# exit status 2
```

## Common changes

- **Change the model or effort of a profile** (for example the scout): edit the profile's row in `ladder`. Because
  `ladder` is replaced as a whole, copy the whole section from `rung config show` and edit the row.
- **Add a model family**: add it to `families` with its effort bounds, and point a `ladder` row at it.
- **Run a family on another one in one tool**: edit that tool's entry in `targets` ([config](config.md#targets)); the
  ladder and the rules stay the same for every tool.
- **Add or change a profile**: edit `ladder` and add the profile to `ladder_order` too (they must list the same keys),
  then fix every `escalates_to` chain that should reach it.
- **Add or reorder a rule**: insert it in `rules` at the right priority with a unique `id` and a `why`. The order
  matters, because the first match wins and a rule after the catch-all never fires. Keep a catch-all last.
- **Move a risk domain between critical and ordinary**: edit `critical_domains`. Critical domains always loop (R4a);
  ordinary ones loop only when the block is uncertain, otherwise they take R4b.
- **Change the loop's models or length**: edit `patterns.review_loop` (`implement.by_novelty`, `review`, `fix`,
  `coordinator_profile`, `max_cycles`). The `steps` in the response follow from it, and so do the audit's expected
  pairs.
- **Change R4b's reviewer, fixer or round limit**: edit `rules` entry `R4b`, `then.review_policy`.
- **Tune the R2 thresholds**: change the `independent_seams` and `est_context_tokens` values in **both** R2 and R2b.
- **Force every block local**: set `execution.cloud_enabled` to `false`.
- **Update prices for the audit**: edit `pricing`; see the [adherence report](../audit/audit-report.md#cost).

The [config reference](config.md) lists every section.

## Check a change

1. `rung config show --rules my-rules.yaml` and `rung select --rules my-rules.yaml` use the file without installing
   it. A file that does not load is the first signal.
2. Run a blocks file with the old and the new rules and compare: `rung table --file blocks.json` against
   `rung table --file blocks.json --rules my-rules.yaml`.
3. Keep a blocks file of representative descriptors (one per rule you care about) as a regression set for the rules
   you maintain; a changed result is a policy change and should be deliberate.
4. If a text or tool copy of the ladder lives elsewhere (a planning prompt, an instructions file), update it from
   `rung ladder`, or better, replace the copy with the command.
