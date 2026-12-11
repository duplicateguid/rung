# rung

A Go CLI that selects the model and effort for a unit of delegated work, and audits what was actually spawned.

rung is under construction: the binary currently only prints its version.

## Development

Requires Go 1.27.4 (see `mise.toml`) and [Task](https://taskfile.dev).
The Go module is in `projects/rung/`; run `task` from the repository root.

```sh
task test    # gofmt, go vet, race tests and an 85% coverage gate
task build   # static binary at artifacts/rung
```

## Layout

| Path | Contents |
|---|---|
| `projects/rung/cmd/` | Command line |
| `projects/rung/internal/model/` | Domain types: the selection request (descriptor), response and enums, with strict decoding and validation |
| `projects/rung/internal/rules/` | The rules config types (ladder, typed rule predicates, templates, price table) and their validation |
| `projects/rung/internal/engine/` | The selection engine |
| `projects/rung/internal/audit/` | The spawn audit, with the spawn and usage records shared by the Claude Code and GitHub Copilot readers |
| `schemas/` | Generated JSON schemas |
| `projects/rung/testdata/` | Test fixtures |
| `docs/` | Documentation |

## Releases

Until `version.yaml` exists, builds report `dev`, nothing is released and the version check passes. Adding the file turns releases on.

Every pull request into `main`, other than a docs-only one, raises the version in `version.yaml`. A push to `main` publishes that version as a GitHub release
with the Linux binary attached. It also tags the commit
`projects/rung/vX.Y.Z`, the tag Go uses to resolve the module's version.
