# Final skeptic policy

Read the policy from `homonto final-skeptic <engine> --config CONFIG`
for the selected engine. If the command is unavailable, use `off` for `no`,
`one` for `to` and `two` for both `onto` workflows. Record the fallback. An invalid
configuration or another command failure is not unavailability; fix it or
report a blocker.

- `off`: zero passes, intentionally disabled.
- `one`: one independent pass covering both claims and gaps.
- `two`: two independent, fresh-context passes, with conformance and robustness
  lenses, dispatched concurrently where possible.
- `auto`: use the first matching row below. Record the deciding facts.

## Automatic count

Inspect the complete change from each frozen source base to its final candidate,
including earlier commits, tests and repairs. Count changed source repositories,
not the number of registered aliases. File size and the workflow preset do not
determine this count.

| First match | Passes |
|---|---|
| Incomplete diff, unknown base or unresolved risk | 2 |
| Security-sensitive behavior, public API, schema, dependencies or changes across multiple source repositories | 2 |
| Only explanatory prose, without executable instructions, configuration or behavior changes | 0 |
| Everything else, including tests or executable examples alone | 1 |

For example, changing a permission check in one line requires two. A Markdown
file that controls agent behavior is not prose-only. This count cannot resolve
an outstanding scope or verification blocker.

## Count completed passes

Explicit user or applicable policy requirements for independent review override
a lower count, including `off`. This setting never skips testing, verification,
or separate reviews. Supply each skeptic a complete readable pack including
candidate and base OIDs, diff, task and scope, verification commands, status and
full output, supported scenarios, non-goals, and prior findings. Confirm pack
consumption. Apply the [review result contract](review-triage.md#review-results).
Only literal `Status: complete` counts for the assigned candidate and lens.
Count each required lens once; a completed pass may still report a blocking defect.
Blocked or failed workers are not unavailable; resolve evidence requests and retry. If dispatch or the
worker is unavailable, follow the shared capability policy: record the gap and
perform direct checks without claiming a completed independent pass. Explicit
independent-review requirements still block.

Record the policy, chosen and completed counts, candidate identity, each outcome,
and auto rationale or fallback in the engine's final verification record (for
`no`, the session evidence and handoff). Distinguish intentionally disabled,
completed, and unavailable. Follow the [recheck rules](review-triage.md#after-a-repair)
when the candidate or its evidence changes.
