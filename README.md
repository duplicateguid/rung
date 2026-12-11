# rung

A Go CLI that selects the model and effort for a unit of delegated work, and audits what was actually spawned.

rung is under construction: the binary currently only prints its version.

## Rules

The default rules are embedded in the binary from `projects/rung/internal/rules/default.yaml`, which explains the intent of each
section and rule. A user rules file replaces whole top-level sections of the defaults (`rules`, `ladder`, `pricing`
and so on). Nothing is deep-merged, so an overridden section must be complete. The merged result is decoded strictly
and validated, so a missing, unknown or null key is an error.

## Copilot session data

The audit reads GitHub Copilot's local data:

- `~/.copilot/session-state/<id>/`: `events.jsonl` (spawn calls, archived children, usage) and `workspace.yaml`
  (session metadata). This is the primary source.
- `~/.copilot/session-store.db`: the session store. The audit opens it read-only and never changes its data. It is a
  fallback and may be missing, partial or out of date.

A child session that the coordinator's log does not show is still found when its first message names a block and it
was created after the coordinator. Usage of a session comes from its own log, else from the store, never both.

## Development

Requires Go 1.27.4 (see `mise.toml`) and [Task](https://taskfile.dev).
The Go module is in `projects/rung/`; run `task` from the repository root.

```sh
task test    # gofmt, go vet, race tests and an 85% coverage gate
task build   # static binary at artifacts/rung
```

The files in `schemas/` are generated from the Go types and a test fails when they are stale. Regenerate them with
`go test ./internal/schemagen -update` in `projects/rung`.

## Layout

| Path | Contents |
|---|---|
| `projects/rung/cmd/` | Command line |
| `projects/rung/internal/model/` | Domain types: the selection request (descriptor), response and enums, with strict decoding and validation |
| `projects/rung/internal/rules/` | The rules config types (ladder, typed rule predicates, templates, price table), their validation, loading and the embedded defaults (`default.yaml`) |
| `projects/rung/internal/engine/` | The selection engine: the first matching rule, then the user override (U0), then escalation on a retry (R0), producing a response byte-identical to the Python selector's |
| `projects/rung/internal/audit/` | The spawn audit: the spawn and usage records shared by the Claude Code and GitHub Copilot readers, and the adherence report (matching, verdicts, cost, PR-comment rounds; see [docs/audit-report.md](docs/audit-report.md)) |
| `projects/rung/internal/schemagen/` | Schema generation |
| `projects/rung/internal/source/claude/` | Reads Claude Code transcripts into the audit records; desktop child sessions are linked through the app's session metadata |
| `projects/rung/internal/render/` | The markdown table and the hierarchical plan (markdown and JSON) |
| `projects/rung/internal/source/copilot/` | Reads GitHub Copilot sessions for the audit |
| `projects/rung/internal/github/` | The pull request gate, pull request scope and audit comment, using your `gh` login |
| `schemas/` | Generated JSON schemas of the request, response and config file |
| `projects/rung/testdata/` | Test fixtures |
| `docs/` | Documentation |

## Releases

Until `version.yaml` exists, builds report `dev`, nothing is released and the version check passes. Adding the file turns releases on.

Every pull request into `main`, other than a docs-only one, raises the version in `version.yaml`. A push to `main` publishes that version as a GitHub release
with the Linux binary attached. It also tags the commit
`projects/rung/vX.Y.Z`, the tag Go uses to resolve the module's version.
