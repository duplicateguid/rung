**Level 1: Work Blocks**

| ID | Title | Unit | Location | Pattern | Runs as (model / effort) | Rule | PR target | Deps |
|---|---|---|---|---|---|---|---|---|
| L1 | Mapping how holds expire today | task_agent | local | single | haiku / low | R3.5 | none | - |
| L2 | Splitting the overdue notice flow | child_session | local | decompose | sub-coordinator sonnet / medium, see §L2 | R2 | feature/lending-example | L1 |
| L3 | Renaming the shelf code fields | child_session | cloud | single | haiku / low (from mai) | R5 | feature/lending-example | - |
| L4 | Planning the catalogue import | child_session | local | single | opus / medium | R3.0b | none | - |
| L5 | Migrating the loan history table | child_session | local | review_loop | sub-coordinator sonnet / medium, see §L5 | R4a | feature/lending-example | L3, L4 |
| L2a | Queueing the overdue reminders | child_session | cloud | single | sonnet / medium | R8.2 | feature/lending-example | - |
| L6 | Publishing the branch \| opening-hours endpoint | child_session | local | single | sonnet / high | R4b | feature/lending-example | L3 |
| L2b | Charging late fees | child_session | local | single | sonnet / high | R4b | feature/lending-example | L2a |
| L2c | Covering the reminder schedule with tests | child_session | local | single | sonnet / medium | R8.2 | feature/lending-example | L2a, L2b |
| L7 | Locking down staff sign-in | task_agent | local | single | opus / high | R3.2 | none | L5 |
| L8 | Rolling out the kiosk deployment | child_session | local | single | sonnet / high | R4b | feature/lending-example | L6, L7 |
| L10 | Encrypting patron contact records | child_session | local | review_loop | sub-coordinator sonnet / medium, see §L10 | R4a | feature/lending-example | L5 |
| L9 | Writing the volunteer guide | task_agent | local | single | sonnet / medium | R7.1 | none | L2, L8 |

**Level 2: Sub-coordinator sections**

> #### §L2 — Sub-coordinator: Splitting the overdue notice flow
>
> | Spec | Value |
> |---|---|
> | Persona | `coordinator` |
> | Model / effort | sonnet / medium |
> | Branch | `l2`, from the integration branch |
> | PR target | `feature/lending-example` |
> | Pattern | decompose, one descriptor per child at depth 1 |
> | Risk domains | - |
>
> | ID | Title | Unit | Location | Pattern | Runs as (model / effort) | Rule | PR target |
> |---|---|---|---|---|---|---|---|
> | L2a | Queueing the overdue reminders | child_session | cloud | single | sonnet / medium | R8.2 | feature/lending-example |
> | L2b | Charging late fees | child_session | local | single | sonnet / high | R4b | feature/lending-example |
> | L2c | Covering the reminder schedule with tests | child_session | local | single | sonnet / medium | R8.2 | feature/lending-example |

> #### §L5 — Sub-coordinator: Migrating the loan history table
>
> | Spec | Value |
> |---|---|
> | Persona | `sub-coordinator` |
> | Model / effort | sonnet / medium |
> | Branch | `example/loan-history`, from the integration branch |
> | PR target | `feature/lending-example` |
> | Pattern | review_loop, max 2 fix cycles plus closing review |
> | Exit | accepted by Opus (high) → open PR. Exhausted → report open findings to parent → human. |
> | Risk domains | data_migration |
>
> | # | Step | Unit | Model / effort | Input | Output | Repeats |
> |---|---|---|---|---|---|---|
> | 1 | Implement | task_agent | opus / medium (novel block) | brief | commits | once |
> | 2 | Review | task_agent (`reviewer`) | opus / high | diff + brief | findings | ≤ 3 |
> | 3 | Fix | task_agent | sonnet / medium | findings | fixups | ≤ 2 |

> #### §L10 — Sub-coordinator: Encrypting patron contact records
>
> | Spec | Value |
> |---|---|
> | Persona | `sub-coordinator` |
> | Model / effort | sonnet / medium |
> | Branch | `l10`, from the integration branch |
> | PR target | `feature/lending-example` |
> | Pattern | review_loop, max 2 fix cycles plus closing review |
> | Exit | accepted by Opus (high) → open PR. Exhausted → report open findings to parent → human. |
> | Risk domains | crypto |
>
> | # | Step | Unit | Model / effort | Input | Output | Repeats |
> |---|---|---|---|---|---|---|
> | 1 | Implement | task_agent | opus / low | brief | commits | once |
> | 2 | Review | task_agent (`reviewer`) | opus / high | diff + brief | findings | ≤ 3 |
> | 3 | Fix | task_agent | sonnet / medium | findings | fixups | ≤ 2 |
