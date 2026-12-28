---
title: "Use cases"
description: "Scenarios, each with a descriptor and the output rung produced for it."
icon: "work"
weight: 300
---

Each scenario below has a descriptor and the output `rung` produced for it with the built-in rules. The descriptors
are invented; the commands and outputs were run for this documentation. Outputs are shown in brief: `--fields` keeps the
fields a page is about, and `rung select` prints the whole response when it is not given.

| Page | Scenarios |
| --- | --- |
| [Risky code](risky-code.md) | 1 to 4: critical and ordinary risk domains, certain and uncertain blocks (R4a, R4b) |
| [The review loop](review-loop.md) | 5 and 6, and the loop's steps, limits and escalation |
| [Debugging and escalation](debugging-and-escalation.md) | 7 to 11: debug blocks, R0 stepping into P4, a loop that already ran |
| [Reviews and unchanged paths](reviews-and-unchanged-paths.md) | 12 to 17: reviews, decomposition, overrides and unverified work |
| [Added blocks](added-blocks.md) | Review fixes, merges and re-runs added mid-flight |
| [Auditing a multi-PR coordinator](audit-multi-pr-coordinator.md) | One audit per pull request; reading the comment rounds |

The scenario numbers are those of the table in
[selection criteria](../selection/selection-criteria.md#r4-critical-and-ordinary-risk-certain-and-uncertain-blocks).
