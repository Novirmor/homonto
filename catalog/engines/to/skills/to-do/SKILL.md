---
name: to-do
description: to phase 2 — do. Executes plan.md through implementer/reviewer loops, parallel across repositories and serial within each checkout, holding code to onto-grade standards.
---

# to-do — Phase 2: Do

Execute the plan in dependency order, parallelizing independent repositories. This is the code-writing skill: the flow
is simple, but the code written inside it is held to the full bar.
Apply the shared [autonomous workflow policy](../homonto/references/autonomy.md),
including workspace roots and dirty-work decisions, even on direct entry.

## Entry check

- `to status --json` shows the change at `phase: do`.
- For a task-free plan with `No changes:` and `Final Verify:`, verify the
  premise. If it holds, proceed to `to-done` without inventing edits. Otherwise
  repair the plan before implementing.
- `plan.md` has a task list whose entries state a concrete outcome and
  non-empty `Owner:`, `Repo:`, `Cwd:`, `Files:`, `Change:`, and `Verify:` fields, plus one non-empty
  `Final Verify:` line. If it does not, repair the plan before implementation;
  do not make the implementer invent the missing contract.
- Converted tasks must carry Owner/Repo/Cwd, not just Files/Change/Verify. Read
  snapshot evidence and validate the carried owner/root against current bindings.
  If any contract field is missing or ambiguous, route to `to-plan` for repair
  without changing recorded do; never infer ownership merely from conversion.
- On resume (fresh session, context loss): run `to handoff <name>` first, then
  find the first executable unchecked task in `plan.md`, honoring recorded
  prerequisites under the execution policy, and continue from there; never
  redo completed tasks. Compare the existing diff with the contract. If only
  verification remains, run missing checks yourself and continue to review
  within the requested endpoint. If a source edit remains under
  `Owner: implementer`, dispatch `to-implementer`
  with that contract, the partial result and outstanding checks. An interrupted
  session does not transfer ownership to the coordinator.

## The loop

Apply the shared [task loop](../homonto/references/execution.md#task-loop) to
each executable unchecked task in `plan.md`. Respect dependencies and serial
order within its repository; independent repositories may run together.

Route `Owner: coordinator` records tasks to the coordinator, however substantial.
It edits and verifies those named workflow records serially and obtains read-only
review, then checkpoints/commits them in their records owner. Never ask a
source-only implementer to edit records. Source tasks use the loop below.

1. **Execute under the shared [dispatch policy](../homonto/references/execution.md#dispatch-capability).**
   Apply shared [focused exploration](../homonto/references/execution.md#focused-exploration)
   before dispatching implementation when ownership, call paths or impact remain
   unclear. Reuse valid plan grounding; otherwise resolve the gap with `to-explorer`
   rather than asking the implementer to invent the contract.
   When dispatch is available, send `to-implementer` the complete task verbatim: outcome,
   files and symbols, behavioral contract, verification command, and expected
   passing signal. Include any directly relevant conclusion from the plan's
   grounding; do not silently add scope. One implementer per repository and one
   writer per checkout; independent repositories may run in parallel under the
   shared execution policy. Supply the exact source alias and validated execution
   binding, plus the existing dirt decision; configRoot and records root are
   not substitute source directories. Same-repo tasks are serial until
   task-level bindings exist. Only the coordinator calls workspace/worktree
   commands, and all workflow calls retain `--dir "<configRoot>"`.
   Supply the shared [implementer return contract](../homonto/references/execution.md#implementer-return)
   and [debugging protocol](../homonto/references/debugging.md), pasted or at a
   worker-readable absolute path; do not assume inherited context. The latter
   applies to unexpected failures, not the expected red test of a test-first task.
2. **Verify against the repository.** Compare the actual diff with the tested
   candidate before deciding which checks remain under the shared
   [verification policy](../homonto/references/execution.md#candidate-bound-verification).
   Check for the expected passing signal. An empty test selection is not a
   verified outcome.
3. **Review the candidate.** With dispatch available, send `to-reviewer` the original task contract, the resulting
   diff, and the verification result. Ask it to judge both correctness and
   whether the stated outcome is actually complete. Reviewers are read-only and
   may run concurrently — on a task worth more than one angle, dispatch several
   at once with distinct lenses (correctness, security, completeness) rather
   than one after another. Always **after** the implementer returns, never
   alongside it: reviewing a tree still being written reviews nothing.
4. **Act on findings.** Apply shared [review triage](../homonto/references/review-triage.md).
   Fix confirmed in-scope findings before moving on
   (re-dispatch the implementer for substantial fixes; apply trivial ones
   directly). Reverify affected behavior and return the repaired candidate to
   review before checkoff. Declined findings are recorded with a reason under `## Notes` in
   `plan.md` — never silently dropped.
5. **Check off the task** only when its stated outcome is present and its exact
   verification has the expected result. Resolve technical subagent questions
   from repository evidence; ask the user only if product intent is missing.
   Land focused commits under the shared execution policy, naming every included
   task and its verified outcome. Edit the message for clarity. In managed mode checkpoint the checkoff and
   notes separately with `homonto workspace checkpoint --path tasks/<name>/plan.md --message "Record task completion"`.
   Existing combined mode keeps source and plan in the current manual commit
   pattern; separate existing records get a named records commit.

Small tasks assigned to the coordinator (a rename, a doc line) may run directly.
When dispatch is unavailable,
the coordinator executes and reviews the task, recording the missing independent
review; an explicit review requirement still blocks. A denied or blocked worker
is not unavailable dispatch. Never skip verification or landing the changes.

**The plan is live state.** Discovered work — a missing edge case, a
prerequisite, a forgotten test — is APPENDED to `plan.md` as a new unchecked
task (full contract: Owner/Repo/Cwd/Files/Change/Verify, outcome line suffixed
`(discovered <date>)`, placed before `Final Verify:`) **before** its code is
written; append-then-do, never do-then-maybe-note. Check off only at the
task's landing commit; keep completed history — a task made unnecessary is
checked as `- [x] SUPERSEDED: <reason>`. A fresh session resumes from the
first executable unchecked task under the shared dependency policy, so if the checkboxes ever stop describing reality, fix
the plan before writing more code. Work that breaks the plan's stated
boundary is not "discovered work" — confirm the scope change with the user
first.

## Code-writing standards (every task, no exceptions)

- Read the surrounding code before changing it; match its style, naming,
  idioms, and comment density.
- The smallest change that satisfies the task; no unrelated refactors.
- Behavior changes get focused tests, added or updated in the same task.
- Run the narrowest useful verification and read its output; a green run you
  didn't read is not verification.
- When something fails unexpectedly, follow
  [systematic debugging](../homonto/references/debugging.md) before attempting a fix.

## Exit

All tasks checked → load the
`to-done` skill and continue in the same invocation unless the user named do as
the endpoint or asked to pause. Do not run `to done` from here; finishing is
`to-done`'s job.
Run `to abandon <name>` only after the user explicitly abandons the change.
Report a hard blocker instead of deciding that unfinished work is not worth
completing.
