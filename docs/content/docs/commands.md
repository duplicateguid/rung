---
title: "Commands"
description: "Every command, flag and exit code."
icon: "terminal"
weight: 20
---

| Command | Does |
|---|---|
| `rung select [--file blocks.json] [--rules path] [--target name]` | Selects for one descriptor or an array. JSON in, JSON out. |
| `rung table --file blocks.json [--format auto\|markdown\|json] [--rules path] [--target name]` | Table of the selections: styled on a terminal, markdown when piped. |
| `rung plan --file blocks.json [--format markdown\|json] [--rules path] [--target name]` | Work blocks, with a section for each block a sub-coordinator runs. |
| `rung ladder [--format auto\|markdown\|json] [--rules path] [--target name]` | Each profile's name, model family, effort and escalation: a styled table on a terminal, markdown when piped. |
| `rung schema request\|response\|config` | The JSON schema of the request, response or config file. |
| `rung config init [--force]` | Writes the built-in rules to the user config file. |
| `rung config path` | Prints where the user config file is read from. |
| `rung config show [--rules path]` | Prints the rules in effect, as YAML. |
| `rung audit ...` | Audits a coordinator session's spawns. `--dry-run` prints the comment, needs no `--pr` and skips the readiness gate. See [Audit](audit/_index.md) and [the close-out audit run](audit/audit-run.md). |
| `rung skill install [--dir DIR \| --target name] [--dry-run] [--force]` | Writes the [agent skill](#skill) where an agent tool reads user skills. |
| `rung skill show` | Prints the skill as `skill install` writes it. |
| `rung version`, `update`, `completion`, `man`, `commands` | Version, self-update, shell completion, man page, command list. |

## Input

A descriptor is described by `rung schema request`, and field by field in [schema.md](reference/schema.md). `select` reads one object or an array from standard input, or
from `--file`, which must hold an array. `table` and `plan` need `--file`. Unknown fields are rejected, and an error
names the JSON path of the problem, such as `$[3].user_override`.

## Output

- `--json` prints JSON instead of markdown, text or YAML. `select` and `schema` print JSON anyway.
- `--wide` shows full ids and timestamps instead of abbreviating them.
- `--format` picks the form of `table` and `ladder`: `auto` (the default) is a styled table when standard output is a
  terminal and markdown otherwise, `markdown` is markdown even on a terminal, and `json` is the same as `--json`.
  `NO_COLOR` turns the colour of the styled table off. `plan` has `--format markdown|json` only.
- `--fields a,b` keeps only those fields. For `table` and `ladder` it prints a plain table of them, or JSON with
  `--json`. For the other commands it prints JSON. `plan` has the fields `blocks` and `sections`.

## Rules

`--rules` names a rules file to use instead of the user config file, which is
`$XDG_CONFIG_HOME/rung/config.yaml`, else `~/.config/rung/config.yaml`. Without either, the built-in rules apply. Each
top-level section of a rules file replaces the built-in section as a whole.

`config init` writes every section, so the file stops following changes to the built-in rules. Delete the sections you
have not changed. Its first line points editors with a YAML language server at the config schema.

## Targets

`select`, `table`, `plan` and `ladder` map model families onto the agent tool that will spawn the work, using the
`targets` section of the rules. The first of these decides the target:

1. `--target name`; `--target ''` turns the mapping off.
2. `RUNG_TARGET`; set but empty, it turns the mapping off.
3. The tool rung runs inside: `CLAUDECODE=1` is `claude`, a set `COPILOT_AGENT_SESSION_ID` is `copilot`. A detected
   tool that the rules define no target for maps nothing.
4. Otherwise there is no target, and nothing is mapped.

A name given by the flag or the variable must be a target the rules define (`rename.json` is the descriptor in
[selection criteria](selection/selection-criteria.md#targets)):

```sh
rung select --target cursor < rename.json
```

```text
error: --target: unknown target "cursor"; targets: claude, copilot
# exit status 2
```

A mapped response carries `target` and `selected_family` (see [selection criteria](selection/selection-criteria.md#targets)), and
`table`, `plan` and `ladder` show a mapped family as `haiku (from mai)`, in the styled table as in markdown.

## Skill

The binary carries an agent skill named `rung`, which teaches an agent how to use this command line: when to ask, how
to fill a descriptor, how to read the response, how to escalate and how to audit. `skill install` writes it as
`SKILL.md` into `--dir`, else into the user skills directory of the [target](#targets):

| Target | Directory |
|---|---|
| `claude` | `~/.claude/skills/rung`, or `$CLAUDE_CONFIG_DIR/skills/rung` |
| `copilot` | `~/.copilot/skills/rung`, or `$COPILOT_HOME/skills/rung` |

Without `--dir` and without a target with a directory, it is an error. `--dry-run` says what would happen
(`would create`, `would update` or `unchanged`) and writes nothing.

The installed file records the version that wrote it and a digest of its content in its frontmatter. A file without
that record, or edited since, is not overwritten unless `--force` is given.

### Keeping installed copies current

The installed copies follow the binary, however it was replaced: by the daily self-update, `rung update`, `task dev`,
`go install` or by hand. `skill install` records each directory it writes in `skills.json` beside the user config file.
As a command starts, it compares the recorded copies with the skill the binary carries, rewrites those that another
`rung` wrote, and prints one line per copy to standard error:

```text
refreshed /home/me/.claude/skills/rung/SKILL.md to rung 0.4.0
```

`rung update` does this at once, by running the new binary. Only recorded directories are looked at; the disk is not
searched. A copy without the stamp of `rung` is skipped, and an edited one is left alone with a warning that is
printed once. A copy that cannot be read or written is warned about once too, and tried again on later runs: none of
this changes the exit code. Shell completion and `skill install` do not refresh. Set `RUNG_NO_SKILL_REFRESH=1` to turn
it off.

If `skills.json` is not valid, `skill install` fails before it writes anything; delete the file and install again.

Only one `rung` changes `skills.json` and the copies at a time, by locking `skills.json.lock`. A command starting while
another holds the lock skips its refresh without a word and never waits. `skill install` and `rung update` wait up to
three seconds and then name the lock file: `skill install` fails, while `rung update`, whose new binary is already
installed, only warns and leaves the refresh to the next command.

The holder releases the lock when it has finished its change, or when its process exits, however it exits; another
`rung` never takes it over. If a `rung` hangs while holding it, kill that process. Do not delete `skills.json.lock`:
the hung process keeps its lock on the deleted file while the next `rung` locks a new one, so the two are no longer
kept apart. A file left behind by a killed process blocks nothing and need not be deleted.

Two `rung` binaries of different versions on one machine each rewrite the copies when they run.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | Success; for `audit`, no findings |
| 1 | Audit findings |
| 2 | Invalid input or arguments (an unknown target included), an invalid rules file, or any other error |
| 10 | `audit`: the pull request is not ready |
