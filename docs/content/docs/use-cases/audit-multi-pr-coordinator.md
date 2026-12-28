---
title: "Auditing a multi-PR coordinator"
description: "One audit per pull request, and how to read the comment rounds."
icon: "account_tree"
weight: 360
---

One coordinator session can drive more than one pull request, for example a feature split into two integration
branches. The [audit](../audit/_index.md) is per pull request, not per coordinator, so each pull request gets its own run
and its own comment.

## Running it per pull request

All the pull requests share one coordinator, one `blocks.json` and one session log; `--pr` is what separates them.
Once a pull request is green, with its threads resolved and its block pull requests merged, audit it by naming it with
`--pr owner/repo#number`. Each run:

1. applies the gate to **that** pull request only (checks, threads, open pull requests targeting its head branch);
2. keeps only the blocks whose merged pull request names them, plus the review-fix blocks that address that pull
   request, so spend on one pull request never appears in the comment on another;
3. numbers the rounds from that pull request's own review submission times;
4. updates its own marker comment on that pull request.

If the first pull request is ready and the second is not, audit the first now. An early run on the second prints
`NOT_READY` (exit 10), or with `--force` posts a provisional comment that the next run replaces.

## Reading the comment rounds

The numbers below are **illustrative**, not output of a run. Round 1 is work spawned after the first review was
submitted, round 2 after the second:

| Round | Block | Unit | Passed pair | Actual pair (calls) | Calls | Cost | Rule |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | R1-review-fixes | child | sonnet / low | sonnet / low (41) | 41 | $2.10 | R8.1 |
| 1 | R1-lint | task | sonnet / low | sonnet / low (12) | 12 | $0.45 | R8.1 |
| **Round 1 subtotal** | | | | | 53 | $2.55 | 6.4% of total |
| 2 | R2-review-fixes | child | opus / medium | opus / medium (28) | 28 | $4.80 | undeclared_added_block |
| **Round 2 subtotal** | | | | | 28 | $4.80 | 12.0% of total |
| **Total** | | | | | 81 | $7.35 | 18.4% of total |

What to take from it:

- Round 1 is cheap and cites a rule: the added blocks got a selector result before they were spawned.
- `R2-review-fixes` is the problem. It has no row in `blocks.json`, so the audit raises `undeclared_added_block` (exit 1)
  and shows no rule. Its Opus pair may be right, but it was a hand-pick. Add the row, run the selector, and record an
  override with a reason if the pair differs, as described under [added blocks](added-blocks.md).
- The total share (18.4% here) is how much of the whole fleet's cost went on addressing review comments.
- In-process agents (`R1-lint`) appear because the coordinator's log records them.
