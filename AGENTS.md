# Working on rung

A Go CLI that selects the model and effort for delegated work and audits what was spawned. The Go module is in
`projects/rung/`, not the root. Run `task` from the root and `go` from `projects/rung/`. The README has a package map
("Layout"); `docs/content/docs/contributing.md` covers building and releasing.

## Commands

```sh
task test         # validation: gofmt, go vet, race tests, 85% total coverage
task docs:build   # validation for docs/; any Hugo warning fails
go test ./internal/engine -run TestVectors      # one test, from projects/rung
go test ./internal/schemagen -update            # regenerate schemas/, from projects/rung
```

- Unset `RUNG_NO_SKILL_REFRESH` before testing: with it set, two `TestUpdate...` tests in `cmd` fail.
- `task build` first deletes all of `artifacts/`. `task dev` and `task install` write to `~/bin`, `~/.config/rung` and
  `~/.bashrc`; do not use them just to try a change, use `RUNG_NO_SKILL_REFRESH=1 go run . <command>`
  (without that variable, the development build overwrites the installed rung skill in your home directory).

## Things that change together

- **Selection output is pinned byte for byte**, rationale strings included, to the Python selector rung was ported from
  (`projects/rung/testdata/vectors.json` and `responses.json`). A parity failure usually means the code is wrong; change
  the fixtures only for an intended policy change.
- **Default rules**: `internal/rules/default.yaml` must match `internal/rules/testdata/rules.json`. Prices are instead
  checked against the table in `internal/rules/load_test.go`.
- **Go types in `internal/model` and `internal/rules`** generate `schemas/`. Never edit those files by hand.
- **Commands, flags and descriptor fields** are also described in `internal/skill/SKILL.md`, and tests compare the two.
  That file is the skill rung ships to its users, not instructions for this repository.
- **Golden files** in `projects/rung/testdata/golden/` have no update flag; edit them deliberately.
- **Diagrams**: edit `docs/diagrams/`, run `task docs:diagrams`, and commit the rebuilt `docs/static/diagrams/` too.

## Conventions

- Tests in `cmd` that touch user files call `sandbox(t)`, so they never see the real home directory, config or `gh`
  login.
- `internal/skill/lock_*.go` is written per operating system. `task test` covers only yours; CI runs the lock tests on
  Windows and macOS.
- Building the docs adds a `require` line to `docs/go.mod`. Do not commit it.
- If the docs build panics with `Invalid deprecation id`, an older `sass` comes before the one pinned in `mise.toml` on
  `PATH`.

## Pull requests

- The PR title and every commit subject follow Conventional Commits; CI checks both.
- Raise the version in `version.yaml`, unless the PR only touches `docs/`, root `*.md` files or `.gitignore`. Merging to
  `main` publishes that version as a release.
- CI skips PRs that touch only those paths, so the check `main` requires never reports on them. That is not a failure
  to fix; leave the merge to a maintainer.
