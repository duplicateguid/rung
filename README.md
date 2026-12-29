<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-dark.svg">
    <img alt="rung" src="docs/assets/logo-light.svg" width="380">
  </picture>
</p>

https://github.com/user-attachments/assets/1b9aaf0a-6220-4db8-a94f-c670da382323

<p align="center">
  <a href="https://github.com/duplicateguid/rung/tree/golem-stats"><img src="https://github.com/duplicateguid/rung/raw/golem-stats/stats.svg" alt="Builds of rung in the last 30 days"></a>
</p>

A Go CLI that selects the model and effort for a unit of delegated work, and audits what was actually spawned.

## Install

Each release has one standalone binary per platform:

| Platform | Release file |
|---|---|
| Linux x64, any distribution | `rung` |
| macOS, Apple silicon | `rung-darwin-arm64` |
| macOS, Intel | `rung-darwin-amd64` |
| Windows x64 | `rung.exe` |

Download the one for your platform with [`gh`](https://cli.github.com) into a directory on your `PATH`, under the name
`rung` (`rung.exe` on Windows).

Linux:

```sh
gh release download --repo duplicateguid/rung --pattern rung --dir ~/.local/bin
chmod +x ~/.local/bin/rung
```

macOS (on an Intel Mac, use `rung-darwin-amd64`):

```sh
mkdir -p ~/.local/bin
gh release download --repo duplicateguid/rung --pattern rung-darwin-arm64 --output ~/.local/bin/rung
chmod +x ~/.local/bin/rung
```

Windows (PowerShell):

```powershell
gh release download --repo duplicateguid/rung --pattern rung.exe --dir "$HOME\bin"
```

The binaries are not signed, so macOS and Windows may block or warn about one downloaded with a browser.

Or build it with Go (such a build reports `dev` and does not update itself):

```sh
go install udit.ca/rung@latest
```

To build from a checkout and install it on Linux, run `task dev` (or `task install` to install the binary `task build`
made). It copies `rung` to `~/bin`, adds `~/bin` to `PATH` in `~/.bashrc` if it is missing, writes bash completion to
`~/.config/rung/rung.completion` and sources it from `~/.bashrc`. Running it again changes nothing in `~/.bashrc`. A
`rung` found elsewhere on `PATH` is reported, never removed. The build reports the version in `version.yaml` with a
`-dev-<commit>` suffix, which sorts below the release of that version, so `rung update` and the daily check replace it
with that release when it comes out.

A release binary checks for a newer release once a day and installs it, using your `gh` login. Set
`RUNG_NO_UPDATE_CHECK=1` to turn that off, or run `rung update` to update now. An update also rewrites
`~/.config/rung/rung.completion` (the path `~/.bashrc` sources, even when `XDG_CONFIG_HOME` is set), so the completion
stays in step with the binary.

The [agent skill](#use) that `rung` installed follows the binary: after an update, or any other replacement, the next
`rung` command rewrites the installed copies and says so on standard error. Copies you edited are left alone. Set
`RUNG_NO_SKILL_REFRESH=1` to turn that off; see [the skill](docs/content/docs/commands.md#keeping-installed-copies-current).

## Use

```sh
echo '{"id":"B1","work_kind":"explore","writes_code":false,"verifier":"human_read","spec_precision":"clear",
  "novelty":"adapt_pattern","risk_domains":[],"independent_seams":1,"est_context_tokens":15000,"depth":0,
  "attempt":0}' | rung select

rung table --file blocks.json   # table of the selections, markdown when piped (blocks.json is an array of descriptors)
rung plan --file blocks.json    # hierarchical plan
rung ladder                     # each profile's model, effort and escalation
rung audit --dry-run            # compare what was spawned with what was selected
```

To teach an agent tool to use `rung`, install the skill that the binary carries:

```sh
rung skill install --target claude    # ~/.claude/skills/rung
rung skill install --target copilot   # ~/.copilot/skills/rung
```

Inside Claude Code or Copilot, `--target` can be left out. A newer `rung` rewrites the installed copies; see
[the skill](docs/content/docs/commands.md#skill).

See [Commands](docs/content/docs/commands.md) for every command, flag and exit code, and
[Worked examples](docs/content/docs/selection/worked-examples.md) for descriptors and the selections `rung` makes for them.

## Documentation

The documentation is a Hugo site in `docs/`. Run `task docs:serve` to read it locally at http://localhost:1313, or browse
the Markdown pages below.

| Page | Contents |
|---|---|
| [Overview](docs/content/docs/_index.md) | Index of the documentation |
| [Selection criteria](docs/content/docs/selection/selection-criteria.md) | The ladder, the ordered rules, the override, escalation and review |
| [Rationale](docs/content/docs/selection/rationale.md) | Why the default rules look the way they do |
| [Schema](docs/content/docs/reference/schema.md) | The request and the response, field by field |
| [Config](docs/content/docs/reference/config.md) | The sections of the config file |
| [Changing the rules](docs/content/docs/reference/changing-the-rules.md) | Writing your own config and checking it |
| [Worked examples](docs/content/docs/selection/worked-examples.md) | Descriptors in, selections out |
| [Use cases](docs/content/docs/use-cases/_index.md) | Risky code, the review loop, debugging, reviews, added blocks |
| [Audit](docs/content/docs/audit/_index.md) | The adherence audit; see also [the close-out audit run](docs/content/docs/audit/audit-run.md) and [the adherence report](docs/content/docs/audit/audit-report.md) |

## Config

The default rules are embedded in the binary from `projects/rung/internal/rules/default.yaml`, which explains the intent of each
section and rule. Your own file is `$XDG_CONFIG_HOME/rung/config.yaml` (`~/.config/rung/config.yaml`); `rung config init`
writes the defaults there, `rung config show` prints the rules in effect, and `--rules path` uses another file instead.
A user rules file replaces whole top-level sections of the defaults (`rules`, `ladder`, `pricing`
and so on). Nothing is deep-merged, so an overridden section must be complete. The merged result is decoded strictly
and validated, so a missing, unknown or null key is an error. See [Config](docs/content/docs/reference/config.md) for the sections and
[Changing the rules](docs/content/docs/reference/changing-the-rules.md) for how to change them.

## Copilot session data

The audit reads GitHub Copilot's local data:

- `~/.copilot/session-state/<id>/`: `events.jsonl` (spawn calls, archived children, usage) and `workspace.yaml`
  (session metadata). This is the primary source.
- `~/.copilot/session-store.db`: the session store. The audit opens it read-only and never changes its data. It is a
  fallback and may be missing, partial or out of date.

A child session that the coordinator's log does not show is still found when its first message names a block and it
was created after the coordinator. Usage of a session comes from its own log, else from the store, never both.

## Development

Requires Go 1.27.5 (see `mise.toml`) and [Task](https://taskfile.dev).
The Go module is in `projects/rung/`; run `task` from the repository root.

```sh
task test    # gofmt, go vet, race tests and an 85% coverage gate
task build   # static binary at artifacts/rung
task dev     # build a development version and install it to ~/bin
gol build projects   # what CI runs: test, release files for every platform, smoke test
```

The files in `schemas/` are generated from the Go types and a test fails when they are stale. Regenerate them with
`go test ./internal/schemagen -update` in `projects/rung`.

## Layout

| Path | Contents |
|---|---|
| `projects/rung/cmd/` | The command line, built on [base-cli](https://github.com/duplicateguid/base-cli) |
| `projects/rung/internal/model/` | Domain types: the selection request (descriptor), response and enums, with strict decoding and validation |
| `projects/rung/internal/rules/` | The rules config types (ladder, typed rule predicates, templates, price table), their validation, loading and the embedded defaults (`default.yaml`) |
| `projects/rung/internal/engine/` | The selection engine: the first matching rule, then the user override (U0), then escalation on a retry (R0), producing a response byte-identical to the Python selector's |
| `projects/rung/internal/audit/` | The spawn audit: the spawn and usage records shared by the Claude Code and GitHub Copilot readers, and the adherence report (matching, verdicts, cost, PR-comment rounds; see [Audit report](docs/content/docs/audit/audit-report.md)) |
| `projects/rung/internal/schemagen/` | Schema generation |
| `projects/rung/internal/skill/` | The embedded agent skill (`SKILL.md`), its version stamp, install directories and startup refresh |
| `projects/rung/internal/source/claude/` | Reads Claude Code transcripts into the audit records; desktop child sessions are linked through the app's session metadata |
| `projects/rung/internal/render/` | The markdown table and the hierarchical plan (markdown and JSON) |
| `projects/rung/internal/source/copilot/` | Reads GitHub Copilot sessions for the audit |
| `projects/rung/internal/github/` | The pull request gate, pull request scope and audit comment, using your `gh` login |
| `schemas/` | Generated JSON schemas of the request, response and config file |
| `projects/rung/testdata/` | Test fixtures |
| `docs/` | The documentation site (Hugo); pages are in `docs/content/docs/` |

## Releases

`version.yaml` holds the version that builds report and releases publish.

Every pull request into `main`, other than a docs-only one, raises the version in `version.yaml`. A push to `main` publishes that version as a GitHub release
with a binary for each [platform](#install), through [golem](https://github.com/duplicateguid/golem)'s shared workflow. It
builds them all on Linux and smoke-tests the Linux one, and publishes only when the tests pass, on Windows and macOS too. It also tags the commit `projects/rung/vX.Y.Z`, the tag Go uses to
resolve the module's version.

## License

rung is licensed under the [Apache License 2.0](LICENSE).
