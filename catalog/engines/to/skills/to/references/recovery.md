# Recover to delivery

Use this before creating new work and when resuming a named task or PR.
`to status --json` lists active tasks only; neither it nor `--all` lists archives.
From the config root run `to status --delivery --json` for verified generations.
Inspect `findings` before relying on an empty list. Use `homonto workflow
snapshot --json` for the full inventory, including bypassed and abandoned
history. Match the request to one generation, then run
`homonto workflow handoff --workflow to --change <name> --identity <id> --json`
with its exact `identity`. Inspect findings and the full `plan.md` and state at
`<workflowRoot>/<change.path>`; excerpts may be truncated. Archived generations
have no live source bindings. Never borrow a newer task's checkouts.

Checked tasks still need final verification. `verifyResult: asserted` records
the caller's claim. Check the actual result even when `verify.evidenceRecorded`
is true. `status: completed` means archived; `delivery: unknown` means inspect
the requested endpoint before acting, even when `nextSkill` is empty.

Match the requested task identity, selected source aliases, recorded base and
candidate/tree OIDs, and intended integration targets. Compare any archived
`completion_heads` (`completionHeads` in the handoff) with the verified candidates in the plan. Investigate
discrepancies before delivery; do not infer verification from a snapshot.
For PR work also match
canonical host/repository ID/number and head/base identity. Never choose an
archive by newest date, branch name alone or whether local HEAD is ahead of
upstream. Multiple plausible generations or missing candidate evidence require
investigation and a concrete identity decision if still ambiguous.

An abandoned archive is unsuccessful history, as is a bypassed archive. Never
use either as verified publication input or resume it without explicit new intent.
For `recoveryAction: reconcile-delivery`, locate the recorded verified source
candidate and compare it with the actual receiver
and remote. Keep these states separate:

| Observation | Route |
|---|---|
| Terminal state still in active tasks directory | Recover pending managed history with `homonto workspace recover`, inspect `to doctor`. For `complete-archive`, retry `to done <name> --verified` using the existing assertion. Respect the original abandonment or bypass intent otherwise. Refresh the snapshot. |
| Archived candidate not integrated | Load `to-done` at integration, validating the recorded candidate and receiving checkout |
| Integrated but not pushed / PR missing | Load `to-done` at the first missing authorized delivery action; reverify changed receiving trees |
| Push or PR creation may have succeeded | Before any retry, [reconcile the remote](../../homonto/references/publication.md#pin-and-reconcile), including closed and merged PRs |
| Delivered but requested remote readiness incomplete | Observe exact-head required checks and PR state; pending CI is not success |
| Requested endpoint already satisfied | Report the observed evidence; only genuinely new authorized work needs another task |

Archival alone is not completion. Confirm this generation is archived and no
longer active, then reconcile delivery before routing new work. Do not rerun `to done`,
assert fresh verification merely to finish a move, or edit an immutable archive.
Preserve source candidates and record post-archive observations in the handoff.
An in-scope source repair after archive uses a linked follow-up under the same
selected engine; it cannot replace the old archive's verified candidate.

When the requested endpoint is a review-ready PR, follow the shared publication
contract and observe its canonical identity, OPEN/non-draft status, delivered
verified head and required checks passing on that head. Establish which checks
are required; missing status data is not proof none are required. Watch pending
checks with a bounded timeout, investigate failures and repair in scope. Preserve
an explicitly requested draft. Report a concrete external wait or blocker when
readiness cannot be established; never report pending CI as completion.
