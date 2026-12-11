**Level 1: Work Blocks**

| ID | Title | Unit | Location | Pattern | Runs as (model / effort) | Rule | PR target | Deps |
|---|---|---|---|---|---|---|---|---|
| E1 | - | child_session | local | single | sonnet / medium | R8.2 | integration | - |
| E\|2 | Café → naïve 😀 <a&b> "q" \\ back new cr lf	tab     \\u2028     | child_session | local | single | sonnet / medium | R8.2 | integration | E\|1, x y |
| E3 | Splitting with no children | child_session | local | decompose | sub-coordinator sonnet / medium, see §E3 | R2 | f\|b | - |
| E4 | Out of attempts | - | - | human | - | R0 | none | - |
| E5 | - | child_session | local | single | opus / medium | R3.0b | none | - |
| E6 | - | child_session | local | review_loop | sub-coordinator sonnet / medium, see §E6 | R4a | integration | - |

**Level 2: Sub-coordinator sections**

> #### §E3 — Sub-coordinator: Splitting with no children
>
> | Spec | Value |
> |---|---|
> | Persona | `coordinator` |
> | Model / effort | sonnet / medium |
> | Branch | `x\|y`, from the integration branch |
> | PR target | `f\|b` |
> | Pattern | decompose, one descriptor per child at depth 1 |
> | Risk domains | secrets |
>
> | ID | Title | Unit | Location | Pattern | Runs as (model / effort) | Rule | PR target |
> |---|---|---|---|---|---|---|---|

> #### §E6 — Sub-coordinator: E6
>
> | Spec | Value |
> |---|---|
> | Persona | `sub-coordinator` |
> | Model / effort | sonnet / medium |
> | Branch | `feature/x`, from the integration branch |
> | PR target | `integration` |
> | Pattern | review_loop, max 2 fix cycles plus closing review |
> | Exit | accepted by Opus (high) → open PR. Exhausted → report open findings to parent → human. |
> | Risk domains | auth |
>
> | # | Step | Unit | Model / effort | Input | Output | Repeats |
> |---|---|---|---|---|---|---|
> | 1 | Implement | task_agent | opus / medium (novel block) | brief | commits | once |
> | 2 | Review | task_agent (`reviewer`) | opus / high | diff + brief | findings | ≤ 3 |
> | 3 | Fix | task_agent | sonnet / medium | findings | fixups | ≤ 2 |
