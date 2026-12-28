---
title: "Overview"
description: "What rung does and where to read about it."
icon: "home"
weight: 1
---

rung is a command-line tool, written in Go, that selects the model family and effort for a unit of delegated work, and
audits what a coordinator actually spawned, in Claude Code or GitHub Copilot.
You describe a block (what kind of work it is, how well it is specified, how it is verified, what could go wrong), and
`rung select` answers with a profile, a pattern and the reason. The rules that decide are data, so you can read them,
change them and check a change.

## Start here

| Page | Read it to |
| --- | --- |
| [Getting started](getting-started.md) | install rung and run it |
| [Commands](commands.md) | see every command, flag and exit code |
| [Selection criteria](selection/selection-criteria.md) | learn the ladder, the ordered rules, overrides, escalation and review |
| [Rationale](selection/rationale.md) | understand why the default rules look the way they do |
| [Worked examples](selection/worked-examples.md) | see descriptors go in and selections come out |
| [Request and response reference](reference/schema.md) | fill in a descriptor and read a response |
| [Config reference](reference/config.md) | read the sections of the rules file |
| [Changing the rules](reference/changing-the-rules.md) | write your own config and check it |
| [Use cases](use-cases/_index.md) | follow one scenario at a time: risky code, the review loop, debugging, reviews, added blocks |
| [Audit](audit/_index.md) | compare what was spawned with what was selected, price the calls and keep one comment on the pull request up to date |

The audit has two further pages: [the close-out audit run](audit/audit-run.md) (detection, the readiness gate, the comment) and
[the adherence report](audit/audit-report.md) (matching, verdicts, cost, pull-request scope).

## The idea in a minute

Cost follows context times calls times retries far more than the price of a token. So the default rules start at the
cheapest profile whose failure is cheap to detect, escalate one rung on evidence, and split large blocks rather than
raise effort. Work with no automatic verifier, or in a domain where mistakes are silent, gets an independent review.

Selection is one function of the descriptor: the first matching rule wins, then an optional user override, and on a retry
the result steps up the ladder. Last, a [target](selection/selection-criteria.md#targets) maps families the spawning tool cannot
run, such as `mai` in Claude Code, onto ones it can. The schemas in [`schemas/`](https://github.com/duplicateguid/rung/tree/main/schemas) describe the request, the response and the
config file; `rung schema` prints them.
