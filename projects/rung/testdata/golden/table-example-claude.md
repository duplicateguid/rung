| ID | Pattern | Unit | Location | Profile | Model family | Effort | Review | Next on failure | Rule |
|---|---|---|---|---|---|---|---|---|---|
| L1 | single | task_agent | local | P0 | haiku | low | no | P2L | R3.5 |
| L2 | decompose | child_session | local | P2 | sonnet | medium | no | P3 | R2 |
| L3 | single | child_session | cloud | P1 | haiku (from mai) | low | no | P2L | R5 |
| L4 | single | child_session | local | P4M | opus | medium | no | P4 | R3.0b |
| L5 | review_loop | child_session | local | - | - | - | yes | human | R4a |
| L2a | single | child_session | cloud | P2 | sonnet | medium | no | P3 | R8.2 |
| L6 | single | child_session | local | P3 | sonnet | high | yes | review_loop | R4b |
| L2b | single | child_session | local | P3 | sonnet | high | yes | review_loop | R4b |
| L2c | single | child_session | local | P2 | sonnet | medium | no | P3 | R8.2 |
| L7 | single | task_agent | local | P4 | opus | high | no | human | R3.2 |
| L8 | single | child_session | local | P3 | sonnet | high | yes | review_loop | R4b |
| L10 | review_loop | child_session | local | - | - | - | yes | human | R4a |
| L9 | single | task_agent | local | P2 | sonnet | medium | yes | P3 | R7.1 |
