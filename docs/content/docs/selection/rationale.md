---
title: "Rationale"
description: "Why the default rules look the way they do."
icon: "lightbulb"
weight: 120
---

This page explains why the default rules look the way they do. The rules themselves are in
[selection criteria](selection-criteria.md); worked scenarios are in the [use cases](../use-cases/_index.md).

## Cost is context times calls times retries

Per-token price differences are real, but they are dwarfed by how long a session runs. In a fleet of delegated blocks
the expensive sessions are the ones that read a large context on every call and make hundreds of calls, whatever their
effort level. The default rules therefore do three things:

- start at the cheapest profile whose failure is cheaply detectable;
- escalate one rung on evidence (a failed attempt), not on suspicion;
- decompose large blocks rather than raise effort.

## Why risky code is split in two

A rule that sent every code-writing block with any risk domain to one strong model plus a review would make a block
with an exact spec, an existing pattern and unit tests as expensive as a novel, partly specified one. Two facts pull in
opposite directions:

- **Mistakes in `security`, `auth`, `crypto` and `secrets` are silent.** Tests rarely catch them, so the only defence
  is independent review of a careful implementation. These are the **critical domains**, and they *always* get the
  [review loop](../use-cases/review-loop.md) (R4a), however certain the block looks.
- **Mistakes in `data_migration`, `billing`, `public_api`, `concurrency` and `infra_deploy` are usually caught by
  tests**, provided the block really is verifiable. A *certain* block (an exact or clear spec, a pattern to follow,
  `unit_tests` or stronger) in one of these domains is written by Sonnet at high effort and reviewed by Opus at high
  effort (R4b). If the block is *uncertain* (novel, partial spec, or a verifier weaker than unit tests) the cheap safety
  net is missing, so it loops too.

Descriptor honesty matters most here: calling a block certain moves it from the loop to R4b. The response echoes the
three deciding inputs in its rationale, and the [audit](../audit/_index.md) is where a reviewer can challenge a claim.

## Why a review loop rather than a bigger single model

A single strong session that writes, reviews its own work and fixes it carries one long, expensive context, and a model
reviewing its own output is the weakest check. The loop separates the roles:

- The long-lived context (pull request churn, CI, rebases, conversation with the parent) sits on **Sonnet at medium
  effort**, which is cheap per token.
- **Opus** runs only in short, fresh-context agents that do the novel thinking and the judgment. It implements (medium
  effort when the block is novel, low otherwise) and, separately and at high effort, reviews with no memory of having
  written the code.
- **Sonnet at medium effort** applies the review findings. Fixing enumerated findings is verifiable work.
- The loop is bounded: at most two fix cycles plus a closing review, then it stops and hands to a human. A failed loop
  is never retried as another loop.

## Why Opus at medium effort appears where it does

P4M is used for the loop's implementer on novel blocks, for reviews of blocks with no risk domain, for the planner's
floor (R3.0b) and for novel unverified work. In each case judgment is needed, but the stakes or the verifier do not
justify high effort. Effort buys deliberation where nothing else catches a mistake, and `xhigh` and `max` are never
selected automatically.

## Why coordinators run Sonnet and planning is a separate Opus session

Coordinators (top-level, `decompose` and `review_loop`) run Sonnet at medium effort: their work is bookkeeping, merging
and reconciliation, and a long-lived context is the expensive part. Deep reasoning goes to a separate planner (Opus at
medium effort, or at high effort when the work carries a risk domain) or to a review block, instead of running inside
the coordinator. The planner owns the plan, the descriptors and the selector runs; the coordinator adopts them and
records only mechanical added blocks (review-fix rounds, merges, retries). A planner is read-only and opens no pull
request.

## Why every added block gets a descriptor

Work added mid-flight (review fixes, merges, re-runs) is easy to spawn by hand on whatever model is to hand, and that is
where cost drifts: P2-shaped work ends up on a strong model because nobody ran the selector. Review-fix, merge and
rework blocks are real blocks; [added blocks](../use-cases/added-blocks.md) shows the descriptors they get and the pairs
that result. The [audit](../audit/_index.md) reports any spawn with no matching block.

## What these defaults do not claim

The defaults change who writes the code and who reviews it. They do not guarantee that reviews pass first time, and the
numbers in them (the decomposition thresholds, the loop cap, the scout profile) are starting points to tune from your
own results. Change them in the [config](../reference/config.md).
