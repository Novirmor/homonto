# Final skeptic policy

Read the policy from `homonto final-skeptic <engine> --config CONFIG`
for the selected engine. If the command is unavailable, use `off` for `no`,
`one` for `to` and `two` for `onto`. Record the fallback. An invalid
configuration or another command failure is not unavailability; fix it or
report a blocker.

- `off`: zero passes, intentionally disabled.
- `one`: one independent pass covering both claims and gaps.
- `two`: two independent, fresh-context passes, with conformance and robustness
  lenses, dispatched concurrently where possible.
- `auto`: the coordinator selects zero to three passes using the first
  matching row below. Record the deciding facts. Fixed counts stay fixed.

## Automatic count

Inspect the complete change from each frozen source base to its final candidate,
including earlier commits, tests and repairs. Count changed source repositories,
not the number of registered aliases. File size does not
determine this count.

| First match | Passes |
|---|---|
| At least two independent material risks with distinct failure scenarios and probes, one suited to a focused third lens | 3 |
| Incomplete diff, unknown base or unresolved risk | 2 |
| Security-sensitive behavior, public API, schema, dependencies, concurrent state changes, irreversible writes or changes across multiple source repositories | 2 |
| Only explanatory prose, without executable instructions, configuration or behavior changes | 0 |
| Everything else, including tests or executable examples alone | 1 |

For three, name at least two failure paths and what different observation
would expose each. Give the highest-impact risk needing a separate probe to
a named lens of the same engine skeptic. Robustness covers the remaining
risks. Cap `auto` at three, even for more risks. A single schema
migration touching two repos is still one risk if both probes test the same
compatibility failure. Add an independent crash-recovery risk with its own
probe and three are warranted: conformance, recovery under robustness, and
old-reader compatibility. Multiple labels alone never earn a third pass.

A one-line permission change requires two. Agent instructions are not
prose-only. A selected count cannot resolve a scope or verification blocker.

## Whole-change review

After final checks and before normal delivery or push, give each selected
skeptic the same complete candidate and the assignment below for its lens.
Run distinct lenses concurrently when possible. This is the main review of
the integrated result, including earlier tasks and their interactions.
Give every lens the boundaries of the others. Conformance checks the stated
claims; the assigned risk owner investigates the additional failure probe.

- **Conformance:** compare base to final behavior for each requirement.
  Trace changed contracts through actual consumers and side effects across
  task and repo boundaries. Identify a wrong result that would still pass
  the checks and test whether the evidence rules it out.
- **Robustness:** assume the happy path works. Trace failures and recovery
  across changed boundaries. Try an ordering, input or partial result that
  could break a supported invariant. Leave any separately assigned risk to
  its named lens.
- **Combined:** one skeptic performs both assignments in that order.
- **Named risk:** investigate only the assigned failure path. Give the
  triggering state, distinguishing probe and expected versus actual outcome
  or request the missing evidence. This is a separate lens, not a third
  general review.

Require a brief account of the paths checked and gaps for each lens. Check
their combined coverage against the complete diff and original request.
For each proposed defect, independently test reachability, caller guards,
downstream guarantees and pre-change behavior before triage. Distinguish a
static trace from an observed run. Missing proof is an evidence request.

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
