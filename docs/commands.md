# Commands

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
| `rung audit ...` | Audits a coordinator session's spawns. See [audit.md](audit.md) and [audit-run.md](audit-run.md). |
| `rung version`, `update`, `completion`, `man`, `commands` | Version, self-update, shell completion, man page, command list. |

## Input

A descriptor is described by `rung schema request`, and field by field in [schema.md](schema.md). `select` reads one object or an array from standard input, or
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
[selection criteria](selection-criteria.md#targets)):

```sh
rung select --target cursor < rename.json
```

```text
error: --target: unknown target "cursor"; targets: claude, copilot
# exit status 2
```

A mapped response carries `target` and `selected_family` (see [selection criteria](selection-criteria.md#targets)), and
`table`, `plan` and `ladder` show a mapped family as `haiku (from mai)`, in the styled table as in markdown.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | Success; for `audit`, no findings |
| 1 | Audit findings |
| 2 | Invalid input or arguments (an unknown target included), an invalid rules file, or any other error |
| 10 | `audit`: the pull request is not ready |
