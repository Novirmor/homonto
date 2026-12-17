# Review triage and bounded rechecks

The coordinator owns finding scope and severity. Before a finding blocks the
requested endpoint, identify its supported scenario, violated requirement or
existing safety invariant, concrete evidence and impact. Ground implicit
invariants in actual behavior; a reviewer's label does not create a requirement.

Supply reviewers and skeptics the supported environments/scenarios, explicit
non-goals, accepted decisions and prior finding IDs/dispositions alongside the
candidate and full evidence pack. Missing evidence is a request to investigate
or run a discriminating probe, not proof of a defect.

## Review results

For engine task reviews and final skeptic passes, bind the response to the
assigned candidate (per repo OID or exact uncommitted diff), task or lens and
evidence read. `Status: complete` means the assigned review finished; triage
its findings before accepting anything. `Status: blocked` identifies missing
evidence or intent. Resolve missing, contradictory or stale results before
counting a review. A failed worker is not an independent review.

Keep one stable finding ID per defect across reviewers and repair rounds.
Merge duplicates by violated requirement and failure scenario, preserving any
new evidence. Record the supported scenario, location, impact, severity and
disposition with a reason or closure check in the existing task record or
session evidence. Keep evidence requests separate from confirmed defects.

## Proportionality before repair

Judge each proposed repair against the **current user request**, not the whole
PR's ambitions or everything a skeptic can improve. Before treating a finding as
repair work, establish whether it was introduced by the assigned change or is
necessary to satisfy that request. A pre-existing defect or weak test is not
automatically part of the assignment merely because it is in the same PR.
When origin, impact or the repair boundary is unclear, use the selected engine's
explorer under [focused exploration](execution.md#focused-exploration) to establish
those facts before accepting the finding or asking the user a technical question.

For a **conflict-resolution-only** request, preserve the intended behavior of both
sides and verify the resolution. Repairing a regression caused by the resolution
is in scope; tightening otherwise unchanged PR tests, unrelated bug fixes,
refactors and general hardening are not. Running a relevant check or bounded
diagnostic probe does not authorize changing everything it uncovers.

Check **cumulative repair scope**, not just each small finding: extra rounds must
not turn a narrow task into a broad cleanup. If a proposed repair materially
expands behavior, acceptance criteria, affected components, effort or risk beyond
the request, ask through the native question tool (OpenCode's built-in `question` tool, Claude Code's `AskUserQuestion`, Antigravity's `ask_question`) **before appending or
dispatching repair tasks** or making those edits. Explain the finding, why the
larger repair is needed, its expected scope/cost, and the bounded alternative
(including leaving it as a follow-up). Wait for explicit approval; no answer is
not consent. Routine necessary, proportionate in-scope repairs still proceed.

Record optional unrelated improvements as follow-ups without implementing them;
do not interrupt for every suggestion. A blocking finding does not authorize its
repair outside the agreed scope: report the blocker and ask for the needed scope
decision rather than silently expanding the task or claiming a clean result.

## Finding dispositions

- Confirmed in-scope defect: record a repair task and continue through its owning
  engine, then refresh affected evidence. Real data loss, credential exposure and
  failed core acceptance remain blocking even for a local-only tool.
- Unsupported scenario, out-of-scope demand or duplicate: record the contract,
  evidence or prior finding ID that justifies dismissal and continue.
- Evidence request: supply readable artifacts or the exact probe's command,
  inputs, exit status and output; then triage the result.
- Speculation that remains ungrounded after investigation: dismiss with the
  reason. Do not silently accept a known defect as if it were speculation.

Existing engine rules govern acceptance of deviations and non-waivable defects.
For repairs that pass the proportionality and scope check above, ask only when
accepting a lower-severity deviation is justified by a user-owned constraint;
otherwise repair. An authorized in-scope finding or unfinished check is remaining
work, not an endpoint or a reason to ask whether to continue.

## After a repair

| What changed | What to repeat |
|---|---|
| Missing evidence supplied, same candidate | Return the probe and result to the blocked worker. Revisit any other conclusions invalidated by that evidence. Keep independently completed, unaffected work. |
| Task implementation or tests | Verify affected behavior and return the repair to task review before acceptance. Include dependent tasks and joined interfaces when affected. |
| Final candidate changed, including a tree-changing integration | Repeat final verification under the engine's rules. Reclassify `auto` on the entire new diff and refresh **every** required final pass. No earlier verdict transfers to the new candidate. |

Apply all relevant rows. For example, a repair after two completed skeptics
needs task review and then all final passes selected for the new candidate,
even if only one skeptic found the defect. Supply the complete updated pack,
stable IDs, repair evidence and prior dispositions. Focus fresh investigation
on the fix, affected claims and adjacent regression risks. Reuse check output
only under [candidate-bound verification](execution.md#candidate-bound-verification).
Preserve native report and receipt requirements.

When a repair restores a file to HEAD, its empty diff does not identify the
other inputs tested. Match the rest of the checkout, including any new QA
test. If those inputs and the repaired source still match after read-only
review, keep the post-repair result. Never carry the pre-repair pass forward
for the changed behavior.

Do not reopen a dismissed finding without new evidence or changed scope. Expand
a recheck only when repair impact justifies it, not into an unrestricted new
audit. This bounds scope, not the number of real defects that may be reported.
