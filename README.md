# rung

A Go CLI that selects the model and effort for a unit of delegated work, and audits what was actually spawned.

rung is under construction: the binary currently only prints its version.

## Development

Requires Go 1.27.4 (see `mise.toml`) and [Task](https://taskfile.dev).

```sh
task test    # gofmt, go vet, race tests and an 85% coverage gate
task build   # static binary at artifacts/rung
```

## Layout

| Path | Contents |
|---|---|
| `cmd/` | Command line |
| `internal/` | Selection engine, rules, rendering and audit packages |
| `schemas/` | Generated JSON schemas |
| `testdata/` | Test fixtures |
| `docs/` | Documentation |

## Releases

Until `version.yaml` exists, builds report `dev`, nothing is released and the version check passes. Adding the file turns releases on.

Every pull request into `main`, other than a docs-only one, raises the version in `version.yaml`. A push to `main` publishes that version as a GitHub release
with the Linux binary attached.
