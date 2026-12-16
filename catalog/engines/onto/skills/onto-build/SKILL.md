---
name: onto-build
description: Build an active full onto change from its confirmed design with reviewable tasks, focused commits and candidate-bound verification. Light work returns to onto-light; pause after planning only on explicit request.
---

# onto-build — Phase 3: Plan and Build

Turn the confirmed design into a plan, then the plan into committed code —
one small, verified task at a time.
Apply the shared [autonomous workflow policy](../homonto/references/autonomy.md),
including workspace roots and dirty-work decisions, even on direct entry.
Follow the [delivery loop](../onto/references/delivery.md); checked tasks lead to
verification, repairs and the requested endpoint in the same invocation.

## Entry check

- `onto state <name> --json` reports recorded phase or dispatcher-routed derived
  phase `build`.
- `workflow: full` → a `design.md` marked `Status: Confirmed` must exist; if
  it doesn't, the design phase isn't done — route back through `/onto`.
- Light changes enter build directly after open-lite.
- If dispatched here for a light change, return to `onto-light` step 2.
  The planning steps below are full-workflow steps; preset repairs retain their
  inline contracts and existing mode, with no new design or plan requirement.
- On a downward mismatch, repair the build artifacts while leaving the later
  recorded phase unchanged. After tasks are checked, return through `/onto`
  instead of advancing an already-ahead state.
- Read `notes.md` at entry when present — recorded decisions and
  directives govern how tasks execute.
- **Resume from a pause**: if `onto state <name> --json` shows
  `build_pause: plan-ready`, `plan.md` is already written — do NOT re-run the
  planning step. A new build or resume invocation is the signal to continue:
  run `onto set build-pause <name> clear`, derive the build config, and proceed
  without asking again.
- On resume (fresh session, context loss): run `onto dirt <name> --json`
  FIRST (falling back to `git status` on an old binary).
  - Dirt classified `source` or `own` is usually an interrupted task's partial
    work. Reconcile it before continuing per the dispatcher's
    `onto/references/dirty-workspace.md`: preserve it under the existing choice,
    or ask once for preserve/isolate/cleanup with exact paths if none exists.
    Never reset partial work automatically. Explicitly include approved task input.
  - Dirt classified `change` belongs to another change — leave it.
  - Never build on top of partial edits unknowingly — the same rule the subagent
    protocol enforces for fresh agents. Then find the first unchecked task in
    `tasks.md`/`plan.md` and continue from there, honoring any recorded
    prerequisite override in notes; never redo committed tasks.

## Steps

### 1. Write the plan

Write `<workflow-root>/changes/<name>/plan.md` from the canonical template
`references/plan.md`: one `## Task N.M` detail block per `tasks.md` item,
**numbered to match it**, each with exact file paths, what to do, and how to
verify it; mark tasks needing extra scrutiny `(risk: high)`. A task that can't
state its verification isn't ready. Follow the shared
[execution policy](../homonto/references/execution.md) for task granularity,
focused commits, dispatch fallback and candidate-bound evidence. Split distinct
outcomes, not a fixed line count. Read `notes.md` first if present.

`tasks.md` owns completion state; `plan.md` owns the detail. Connect the
proposal's scenarios and any supplied criterion IDs to plan checks, keeping
native task and trace numbers separate. Every item must
have its task and every task its item — a number in one file and not the
other is drift, and the close lint checks for it.

Each dotted task item also keeps its unique `[trace #N]` marker. It is not part
of the plan heading: `1.1` pairs with `## Task 1.1`, while `#N` is passed to
`onto evidence record --task N` and appears in `onto trace`.

### 2. Plan review and build config

Review the plan against `tasks.md` and the confirmed design, repair drift, and
surface a concise summary while continuing. On resume reuse the recorded
build and TDD modes while their inputs hold. Derive missing settings from
the plan, not the size of the remaining edit:

- `onto set build-mode <name> subagent` when real dispatch capability exists
  and the plan has non-trivial executable tasks; use `direct` for trivial work
  or when dispatch is unavailable
- `onto set tdd-mode <name> tdd` for testable behavior; use `direct` for
  content, configuration values, and documentation-only deliverables

Isolation was chosen before entering build. Reuse the recorded task choice and
per-repo exceptions. If absent, ask once under the shared execution policy before
allocation, then resolve uncovered dirty work. Build work must never run unisolated.

Pause only when the user explicitly asks to stop after the plan. In that case,
run `onto set build-pause <name> plan-ready` and end the invocation before
execution. Otherwise never set the pause. Record the selected config and its
basis in `notes.md`; record any explicit directive verbatim with `onto set
directive`.

Validate and reuse the isolation created during open/setup using
`references/worktree-protocol.md`, for schema 2 registered worktrees or legacy
combined isolation. Do not postpone schema-2 allocation until build: it must
follow `new` before any records/source commit. If setup is incomplete, repair it
without retargeting the frozen base; an advanced target is a blocker, not
permission to recreate state. Inspect before writes; unrelated dirt requires the
shared preserve/isolate/cleanup decision, not an automatic worktree or commit.
Checkpoint owned Markdown records in managed mode; retain named manual records
commits in existing mode. Never copy `.env` or untracked input automatically.
For branch isolation, create the source branch `<type>/YYYYMMDD/<change-name>`
only in its safe selected execution root. Type prefix: `feature` for full,
`light` for light; an escalated light change keeps its original branch
(the proposal's upgrade annotation records the lifecycle, not the branch
name).

### 3. Execute task by task

Use the shared [task loop](../homonto/references/execution.md#task-loop) in
both build modes. Review every outcome before checkoff. For an isolated batch,
review each task on the integrated candidate after the last join.

Apply shared [focused exploration](../homonto/references/execution.md#focused-exploration)
before dispatching implementation (or writing directly) when ownership, call paths
or impact remain unclear. Reuse design grounding when still valid rather than
re-exploring each task; an implementer should not have to guess the contract.

#### Who implements

**`build_mode: subagent`** → follow `references/subagent-protocol.md`: the
main session coordinates only — one fresh-context implementer agent per
task in one repository; the coordinator verifies edits, commits and checkoffs against the repository
(never the agent's report). If no real dispatch capability exists, fall back to
`build_mode: direct`, record it, announce it.

Substantial workflow-record tasks (specs, ADRs, guides, proposals, plans) use an
explicit `Owner: coordinator` lane, even in subagent mode. The coordinator
implements and verifies those named records serially and obtains read-only
review. Never dispatch records edits to a source-only implementer. Split a
mixed source/records task into linked tasks with distinct owners and roots.

#### Isolation and parallelism

**Schema 2:** same-repo implementation tasks are serial: the allocator supports
one binding per workflow/change/repo, not task-level bindings. Disjoint files do
not permit unregistered raw/native task worktrees, even with existing history.

Independent repositories may run in parallel under the shared execution policy.
**Legacy schema 0/1 combined:** isolated serial assignments remain supported for
disjoint-file tasks with `build_mode: subagent` and `isolation: worktree`, under
all five conditions in `references/subagent-protocol.md`: a worktree per worker,
no worker task/state writes, coordinator joins in plan order, serial coordinator
bookkeeping after joins, and final review after the last join. The coordinator's
combined change checkout remains the sole state owner. Never downgrade or use
legacy raw worktrees around a denial or failed schema 2 binding. Neither mode
automatically copies `.env` or dirty input. Read-only specialists may still fan out.

#### The direct-mode loop

**`build_mode: direct`** → for each task, in order:

1. **`tdd: tdd`** — write the failing test FIRST, run it, watch it fail for
   the expected reason; then write the minimal implementation; watch it
   pass. No production code without a failing test. Follow
   `references/tdd-protocol.md` — the discipline is in its defenses against
   "just this once", not the one-line rule.
   **`tdd: direct`** — implement, then run the task's stated verification.
2. After verification and review pass, commit the assigned source/test files in their
   source repo and check off `tasks.md`. In managed mode checkpoint the checkoff
   with `homonto workspace checkpoint --path changes/<name> --message "Record task completion"`.
   Existing combined mode retains one source-plus-checkoff commit per task;
   separate existing records get their own named commit. A permitted cohesive
   batch names and verifies each included task; never leave completed bookkeeping unrecorded.

#### Keep the task list live

**The task list is live state — append before doing, check off at landing.**
The checkboxes are the change's ground truth; a fresh session resumes from
them alone, so any drift between the list and the repository is how a session
gets lost. Four rules, no exceptions:

- **No work outside a written task.** Discovered work — a missing edge case,
  a prerequisite refactor, a test the plan forgot — is APPENDED as an
  unchecked `- [ ] N.M <task> [trace #K]` in `tasks.md` **and** a matching `## Task N.M` detail
  block in `plan.md`, in the same edit, **before** any of its code is written.
  Append-then-do, never do-then-maybe-note. A few lines inside the current
  task's stated scope belong to that task; anything more is a new task.
- **Check off at landing.** In existing combined direct mode, the `tasks.md`
  checkoff rides the task's implementation commit. In subagent mode, verify and
  commit the returned source edits, finish review, then check off in a separate
  coordinator-owned bookkeeping commit before the next dispatch. In managed mode
  use a records checkpoint instead of that manual bookkeeping commit; never put
  workflow records in source commits. For a legacy isolated batch, joins finish
  first, then the coordinator records every checkoff and bookkeeping commit
  serially before the next dispatch.
  Never check off unverified work or defer bookkeeping past the next task.
  `plan.md` has no checkbox to update.
- **Keep stable identifiers and completed history.** A task that becomes
  unnecessary is checked with a one-line reason
  (`- [x] N.N SUPERSEDED: <why> [trace #K]`); appended tasks take the next
  dotted number and trace ID. Record a dependency override before executing an
  appended prerequisite; resume the first executable unchecked task under the
  shared execution policy. Keep checkbox order and IDs stable rather than
  renumbering history.
- **Fix the list before writing more code.** If at any moment the checkboxes
  do not describe reality (an unchecked task is actually done, work happened
  that no task names), stop and reconcile the list first — that state is a
  live defect, not cleanup for later.

Appended tasks that touch the design's interfaces, components, or data flow
are not "discovered work" — they are scope changes; route them through
section 5 instead of appending silently.

#### Review

**Delegate review and parallelize independent tasks.** The reviewer role above
is the `onto-reviewer` subagent shipped with onto — hand it each task's diff (and
always the final diff), rather than reviewing inline. Its findings are input to
**evaluate, not execute**: apply `references/receiving-review.md` — verify each
finding against the code before acting, and push back with evidence on a wrong
one instead of implementing it. When `plan.md` marks tasks
in independent repositories, dispatch their reviews (and any needed
`onto-explorer` investigation) **concurrently** — one subagent invocation per
task — through the harness's worker dispatch (OpenCode's `task`, Claude Code's `Agent`);
send several independent read-only tasks in one turn so the harness runs them
as parallel subagents. The reviews then
proceed in parallel while you implement in unrelated repositories. Pause writers
in every reviewed checkout. Tasks in the same repository stay serial.

Legacy isolated-batch reviews wait for the last join and inspect the integrated
candidate; the serial review timing above does not override that fifth condition.

A diff worth more than one opinion gets **several reviewers at once, one per
lens** (correctness, security, contract/scope, clarity) rather than one
generalist pass when distinct coverage justifies the latency and token cost.
These lenses read **the diff**; verify's skeptic lenses attack **the running
system's claims** and are named differently for that reason
(`onto-verify/references/adversarial.md`). A reviewer pass never discharges a
skeptic pass.

This is the concrete wiring of the dispatcher's "Delegation, parallelization,
and dialogs" section. Under **`build_mode: direct`** the orchestrator (this
session) owns every edit and commit and the subagents only read and report;
under **`build_mode: subagent`** implementers return edits and evidence; the
orchestrator commits. It owns every `onto` binary call in both modes. Per-repo
reviews precede combined interface review and configured integration checks.
Technical review findings and in-scope discovered work are resolved without a
user round-trip. Ask only when a proposed change crosses the agreed product
scope.

### 4. Failure gate (systematic debugging)

On unexpected build/test failure or behavior, follow the shared
[systematic debugging protocol](../homonto/references/debugging.md) before
attempting a fix. It owns investigation, regression evidence, and when to stop
patching and reassess; an expected test-first failure follows the TDD protocol.

### 5. Mid-build scope changes

- Small (missing edge case, scenario): edit the delta spec + design.md
  inline, append a task, note it in the commit message.
- Medium (interface/component/data-flow changes within the agreed scope): revise
  the design automatically, then — **in this order, so the derivation table's
  `Under revision` row wins at every intermediate state** — (1) flip
  `design.md`'s status line to `Status: Under revision`, (2) if a
  `verification.md` exists, flip its `Result:` line to
  `Result: superseded (revision <date>)` and run `onto set verify-result
  <name> pending` (the cache must not keep claiming a pass the file has
  withdrawn), (3) the `Status: Under revision` marker now drives the
  dispatcher's derivation to `design` (files win downward) — no phase field
  is written; the next dispatch routes to design. A stale pass can then
  never teleport the revised change past build/verify. The derivation
  routes to design until the approach is selected again (new
  `Status: Confirmed` + date), after which build resumes.
- Large (new capability, or work beyond the agreed boundary): ask the user to
  choose between splitting into a new change or expanding this one. A larger
  technical decomposition that preserves the boundary is not a user question.

## Exit checklist

- [ ] Every `tasks.md` item checked (or explicitly marked deferred-to-close
      with the reason **and** a one-line statement of why it is non-runtime
      work — the close lint blocks runtime-behavior deferrals)
- [ ] Focused implementation commits identify each completed task; in subagent mode, separate
      coordinator bookkeeping commits are complete in existing mode, or named
      records checkpoints in managed mode. Selected source execution roots and
      owned records satisfy their clean gates; preserved dirt is not a waiver.
- [ ] Project build + test suite have candidate-bound passing evidence (commands,
      inputs and output recorded); verify may reuse it when unchanged
- [ ] Decisions recorded via `onto set isolation|build-mode|tdd-mode <name> …`
- [ ] If recorded phase is build, advanced build → verify via `onto advance
      <name>`; on a downward mismatch, skipped advance and returned to `/onto`
- [ ] Load `onto-verify` and continue in the same invocation unless the user
      named build as the endpoint or asked to pause
