---
title: "Contributing"
description: "Build, test and change rung."
icon: "group"
weight: 500
---

## Build and test

Requires Go (the version is pinned in `mise.toml`) and [Task](https://taskfile.dev). The Go module is in
`projects/rung/`; run `task` from the repository root.

```sh
task test    # gofmt, go vet, race tests and an 85% coverage gate
task build   # static binary at artifacts/rung
task dev     # build a development version and install it to ~/bin
gol build projects   # what CI runs: test, release files for every platform, smoke test
```

The files in `schemas/` are generated from the Go types and a test fails when they are stale. Regenerate them with
`go test ./internal/schemagen -update` in `projects/rung`.

## Documentation

This site is a [Hugo](https://gohugo.io) site in `docs/`, using the
[arcane-docs](https://github.com/duplicateguid/arcane-docs) theme. Hugo and Dart Sass are pinned in `mise.toml`.

```sh
task docs:serve   # live-reloading site at http://localhost:1313
task docs:build   # build to docs/public; fails on any warning
```

Pages are Markdown files under `docs/content/docs/`. The sidebar follows the folders there and each page's `weight`.
Link to another page by the relative path to its file (`[config](reference/config.md)`). A build adds a line to `docs/go.mod`; do not commit it.
See `docs/README.md` for more.

## Releases

`version.yaml` holds the version that builds report and releases publish.

Every pull request into `main`, other than a docs-only one, raises the version in `version.yaml`. A push to `main`
publishes that version as a GitHub release with a binary for each platform, through
[golem](https://github.com/duplicateguid/golem)'s shared workflow. It builds them all on Linux and smoke-tests the Linux
one, and publishes only when the tests pass, on Windows and macOS too. It also tags the commit
`projects/rung/vX.Y.Z`, the tag Go uses to resolve the module's version.
