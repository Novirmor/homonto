---
name: to-done
description: Finish an existing to change after its tasks land. Verify the final candidate, apply the configured skeptic policy, then archive and complete authorized integration.
---

# to-done — Phase 3: Done

Finish honestly. The binary checks the completion record. You establish
whether the verification actually passed.
Apply the shared [autonomous workflow policy](../homonto/references/autonomy.md),
including workspace roots and dirty-work decisions, even on direct entry.

## Entry check

For an archived done change with `verified: true`, first follow
[delivery recovery](../to/references/recovery.md). Validate its recorded candidate
and evidence, then resume at step 6 or 7 as needed; the active-do checks and
steps 1–5 below apply only before archive. Never rerun archival or edit the archive
to record new delivery evidence. Exclude abandoned and bypassed archives.

For multirepository work, per-repository candidate reviews precede combined
interface review and matching configured integration checks under the shared
[execution policy](../homonto/references/execution.md#parallel-repository-assignments).
Commit candidates and pause participating writers before checks. Inspect task
results on resume and rerun stale evidence. Configured failures cannot be
silently replaced by fallback; fallback applies only when no check matches.
Ask before partial delivery. Native to completion requirements still apply.

- `to status --json` shows the change at `phase: do`. Check `plan.md` for
  completed tasks with Files/Change/Verify, or a single `No changes:` reason
  without tasks. Both paths require `Final Verify:` and actual verification.
- Commit only verified assigned implementation changes in each selected source
  execution root. Schema 2 has no implicit config repo; configRoot may be
  non-Git. The clean gate uses registered bindings where present, not arbitrary
  clean checkouts. Inspect dirt and honor the existing preserve/isolate/cleanup
  decision; preserve is not a gate waiver or permission to commit user work.

## Steps

1. **Validate the plan's `Final Verify:` evidence**, not merely a task's nested
   check. Follow [candidate-bound verification](../homonto/references/execution.md#candidate-bound-verification):
   run the command unless matching evidence has unchanged provenance and inputs,
   and read its output. Compare coverage with the original criteria, including
   joined behavior across repos. Record any unavailable or
   skipped checks as gaps rather than treating one green command as universal
   proof.
2. **Review the final candidate.** Read the policy with
   `homonto final-skeptic to --config "<configRoot>/homonto.toml"`. If the command
   is unavailable, use `one` and record the fallback. Any other failure is a
   blocker, not a default. Choose the required number of fresh-context
   `to-skeptic` passes:
   - `off`: zero, intentionally disabled.
   - `one`: one.
   - `two`: two independent passes, one for conformance and one for robustness.
   - `auto`: two if the complete diff from the frozen base touches a
     security-sensitive surface, public API, schema or dependencies, or spans
     multiple source repositories. Otherwise zero only for documentation or prose
     with no executable instructions, configuration or behavior change;
     otherwise one. If risk or the complete diff cannot be determined, use two.
     Higher-risk criteria take precedence. Record the criteria and rationale.

   User or applicable policy requirements for independent review override a
   lower count, including `off`. `off` never skips tests, final verification,
   or separate reviews. If dispatch or the worker is unavailable,
   follow the shared [capability policy](../homonto/references/execution.md#dispatch-capability):
   perform the claim/gap checks directly and record the unavailable independent
   pass in `## Verification`. Explicit independent-review requirements still block;
   denial, blocked evidence, or an unsuccessful worker are not absence. Never
   label direct review a completed skeptic pass.
   Apply shared [review triage and bounded rechecks](../homonto/references/review-triage.md).
   Give each dispatched skeptic a complete evidence pack: the complete `plan.md` (including `## Notes`),
   each source alias and absolute cwd, frozen base and final candidate OIDs,
   exact diff and supporting files, literal Final Verify command, exit status
   and full output, the current user request and assignment boundary (even when
   narrower than the original PR), supported scenarios, explicit non-goals, accepted decisions,
   prior finding IDs/dispositions, and coverage gaps. Materialize
   worker-readable absolute paths or paste the full contents; a claim or the
   coordinator's earlier tool output is not a pack. Require confirmation that
   it read the pack. Skeptics are read-only; dispatch independent passes
   concurrently when possible, each with a distinct lens.
    - Only a literal `Status: complete` is a completed pass. Run a blocked,
      missing, or unrecognized status's technical probes and resolve factual
      questions yourself; ask the user only for missing product intent. Then
      re-dispatch against the same candidate with the literal evidence.
      `Evidence requests: none` and `Questions: none` are compatible with
      `Status: complete`.
   - If accepted findings change code, the previous verdict describes an old
     tree. Re-run `Final Verify:`, then re-dispatch against the new final
     candidate with a bounded repair recheck under the shared triage policy.
     Reclassify `auto` and refresh every required pass. Keep only completed
     verdicts for the tree being archived.
3. **Triage its findings.** Apply shared [proportionality and scope approval](../homonto/references/review-triage.md#proportionality-before-repair)
before creating repair tasks. Verify each finding against the candidate. A real
in-scope source defect becomes a new unchecked repair task with the complete
Owner/Repo/Cwd/Files/Change/Verify contract, appended to `plan.md` before code
changes. **Load `to-do` and continue in the same invocation**; its per-repository loop
re-dispatches `to-implementer` for the repair. Do not stop at a skeptic finding
or ask the user to continue when the repair is technically clear and in scope.
The coordinator owns scope and severity. Dismiss unsupported, duplicate or
out-of-scope findings with the contract/evidence or prior ID justifying the
disposition; this does not waive a confirmed in-scope defect. A code change
invalidates both the previous `Final Verify:` result and skeptic verdict; repeat
steps 1–2 on the new candidate before finishing.
   Before archival, identify each receiver needed for authorized integration.
   Prefer preallocating `homonto worktree receiver <name> --workflow to --repo <alias> --json`
   while active, before writing the final record below. Record the receiver
   identity, target and absolute path in that plan/handoff record. No receiver
   is needed when an authorized clean target checkout already exists. Do not
   make receiver allocation the first post-archive action.
4. **Record the outcome** under `## Verification` at the bottom of `plan.md`:
   the literal verify command and result, coverage gaps or skipped checks, and
   policy, candidate identity, selected and completed counts, auto rationale or
   fallback, and each verdict (including declined findings). Distinguish disabled,
   completed, and unavailable reviews; record any permitted unavailable-pass gap
   and direct-review findings. Edit the prose for clarity, but
   record each verified source candidate OID and tree OID plus its intended
   integration target and canonical publication identity for recovery; to has
   no onto integration sidecar or receipt API. Do not replace those OIDs with
   the current tip on resume. Then
   in managed mode checkpoint it before archiving with
   `homonto workspace checkpoint --path tasks/<name>/plan.md --message "Record final verification"`.
   In existing mode leave this final record for the archive commit below.
5. **Assert and archive:**
   `to done <name> --verified --evidence "<the literal verify command and its result>" --dir "<configRoot>"`.
   `--evidence` is required on first completion. The archived state records
   it verbatim. Compare `completion_heads` when present with the verified
   source candidates before delivery; investigate mismatches. An archive-time
   commit snapshot is not proof that the checks ran against that commit.
   The change moves to `<workflow-root>/tasks/archive/<date>-<name>/`.
6. **Record the archived result.** Managed `to done` automatically checkpoints
   the terminal state and directory move; do not manually stage managed records.
   Existing mode retains the manual commit of `## Verification`, terminal state,
   and archive move in the records' Git owner. Source integration remains in
   each source repo, never a merge of workflow history.
7. **Integration verification before push.** Integrate only the recorded verified
   candidate when integration/publication is authorized; this step grants no new
   push permission. Follow the shared [publication contract](../homonto/references/publication.md).
   Use the recorded
   candidate, not a moving branch tip. Use the authorized clean target checkout,
   or validate and reuse the receiver path recorded before archive. For already
   archived recovery without a receiver, use the supported identity-checked
   terminal `homonto worktree receiver <name> --workflow to --repo <alias> --json`;
   do not demand impossible preallocation on resume or recreate state. An older
   active-only API with no safe receiver is a blocker. An occupied target requires exact-path
   inspection and an explicit release decision, never automatic checkout/cleanup.
   After joining isolated source commits,
   rerun `Final Verify:` in the actual receiving checkout and inspect the final
   tree before any push. If target changes or conflict resolution changes the
   reviewed tree, reclassify `auto` and repeat all required final passes under the same capability policy with the
   full evidence pack for that integrated candidate. Pin its commit/tree and push only that
   reverified candidate. Do not treat pre-merge tests or `--verified` as proof
   of a new integration tree. Record recovery evidence outside immutable archives
   in the handoff/publication report; never invent an onto receipt for to.
8. **Clean up after confirmed delivery.** Only after integration verification
   passes and every source's delivery is confirmed, run
   [terminal cleanup](../homonto/references/execution.md#terminal-cleanup)
   without asking. If verification or delivery is blocked, retain execution
   worktrees, receivers and scratch for recovery. `to cleanup apply` removes
   the registered worktrees and the change's scratch; an unmerged PR keeps its
   commits on the retained branch.

On completed recovery, discover the archive by canonical PR identity and source
candidate/target evidence even when local PR HEAD is not ahead of upstream.
Completed source work may still be isolated and not locally integrated. Compare
its candidate with local receiving and remote heads, reconcile latest feedback,
and resume integration, verification, or delivery at the first missing step.
Only remaining authorized feedback needs a new continuation; do not duplicate
the archived work or edit the archive to absorb it.

Before reporting completion, confirm the requested endpoint under
[delivery recovery](../to/references/recovery.md), including exact-head remote
checks when a review-ready PR was requested. Local verification and archival
alone do not establish remote readiness.

## Rules

- **Never pass `--verified` before steps 1–4 are done.** The checkbox is
  self-asserted by design; asserting it without the work is lying in writing,
  in a reviewable artifact.
- If verification fails, stay in `do`, investigate the root cause, add or repair
  the task contract, fix it, and repeat the final pass. Stop only for a hard
  blocker or a scope decision that genuinely needs the user.
- Never hand-edit `to-state.yaml`; archiving is the binary's move, not `mv`.
