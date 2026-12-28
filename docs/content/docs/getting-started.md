---
title: "Getting started"
description: "Install rung, run a first selection and install the skill."
icon: "rocket_launch"
weight: 10
---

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

A release binary checks for a newer release once a day and installs it, using your `gh` login. Set
`RUNG_NO_UPDATE_CHECK=1` to turn that off, or run `rung update` to update now.

## Select for a block

Describe a block of work as JSON and pipe it to `rung select`:

```sh
echo '{"id":"B1","work_kind":"explore","writes_code":false,"verifier":"human_read","spec_precision":"clear",
  "novelty":"adapt_pattern","risk_domains":[],"independent_seams":1,"est_context_tokens":15000,"depth":0,
  "attempt":0}' | rung select
```

For many blocks at once, put the descriptors in an array:

```sh
rung table --file blocks.json   # table of the selections, markdown when piped
rung plan --file blocks.json    # hierarchical plan
rung ladder                     # each profile's model, effort and escalation
rung audit --dry-run            # compare what was spawned with what was selected
```

The [request and response reference](reference/schema.md) explains every field, and the [worked examples](selection/worked-examples.md)
show descriptors going in and selections coming out.

## Teach an agent to use rung

Install the skill that the binary carries:

```sh
rung skill install --target claude    # ~/.claude/skills/rung
rung skill install --target copilot   # ~/.copilot/skills/rung
```

Inside Claude Code or Copilot, `--target` can be left out. A newer `rung` rewrites the installed copies; see
[the skill](commands.md#skill).

## Next

- [Commands](commands.md) lists every command, flag and exit code.
- [Selection criteria](selection/selection-criteria.md) explains how a descriptor becomes a selection.
- [Changing the rules](reference/changing-the-rules.md) shows how to write and check your own config.
