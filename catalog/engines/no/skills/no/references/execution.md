# No task execution

For `/no` and callers such as `/h-resolve-ticket`, the parent owns commits,
integration and publication. This task selects `no` exclusively, including on
resume. Never invoke onto/to or create their lifecycle records.

## Before writing

Use the request or caller's brief directly. [Carry requirements forward](../../homonto/references/execution.md#carry-requirements-forward)
in the assignment and private handoff. Pair supplied criteria with checks and
results in session evidence, without writing a separate plan. On resume, first reconcile the existing task,
candidate and delivery as described below.

Read `references/workspace.md` when generated, otherwise inspect the active
configuration. Inspect affected checkouts. Preserve unrelated work; ask once
about exact dirty paths without a disposition. Never initialize Git, stash,
reset, copy private inputs or commit user edits as automatic setup.

Ask once about existing checkouts versus worktrees, including per-repo exceptions,
unless already chosen. Reuse the choice on resume. If isolation is impossible,
report the blocker. For schema 2 with declared repos, use the workspace steps
below even for one repository.

Use the native question tool (OpenCode's built-in `question` tool, Claude Code's `AskUserQuestion`, Antigravity's `ask_question`) for every question to the user, including
clarifications, free-form input and confirmations. Always display the native dialog
box, including on standalone entry. If unavailable, denied or dismissed, preserve
state and report the pending input; do not fall back to chat or shell prompts or
infer consent. Workers return questions to the parent, never prompt the user.

## Implement, check and review

Follow the [task loop](../../homonto/references/execution.md#task-loop) for
each outcome. Keep acceptance in session evidence, without adding a checklist.

1. Give `no-implementer` the outcome, acceptance criteria, verification, engine,
   writable alias, absolute checkout, base and declared read paths. Include any
   consulted expert's skill and findings. Keep one repository per implementer
   assignment and one writer per checkout. Only the assigned checkout is
   writable; this is a rule, not a sandbox or cross-session lock.
   Follow [worker availability](../../homonto/references/execution.md#worker-availability)
   for dispatch, gaps and blockers.
2. Inspect the returned diff and check results against each criterion. Reuse
   [candidate-bound evidence](../../homonto/references/execution.md#candidate-bound-verification)
   only when coverage and inputs match. Run missing or invalidated checks.
3. Pause writers in each completed checkout for `no-reviewer`. Give it the
   criteria, base, candidate and evidence. Resolve findings and recheck repairs
   before dependent work. For multiple
   repos, [coordinate independent assignments](../../homonto/references/execution.md#parallel-repository-assignments)
   around blockers, pause dependents, review candidates in parallel, then review
   combined interfaces and integration evidence. Ask before partial delivery.
4. After verification (including applicable workspace checks), resolve the
   [final skeptic policy](../../homonto/references/final-skeptic.md) for `no`.
   It defaults to `off`: keep `no-implementer` and `no-reviewer`, and dispatch
   `no-skeptic` only for required passes. Experts never replace `no-reviewer`.
   [Triage findings](../../homonto/references/review-triage.md), repair in-scope
   defects and recheck affected claims. Repeat verification and all required
   skeptic passes on the new candidate, including after a tree-changing
   integration and before push.

## Workspace steps (schema 2 with declared repos only)

The parent passes the actual `--config` path to each command:

- **Before writes:** `homonto workspace task create NAME --engine no --repo ALIAS --isolation MODE`
  (repeat `--repo`), then `homonto workspace task inspect NAME`. On resume
  inspect instead of creating. Ask about dirty verification inputs; only use
  `--isolation-override ALIAS=worktree` for an explicitly approved clean snapshot.
- **Before final review:** commit candidates, pause participating writers and run
  `homonto workspace task check NAME --writers-paused`. A change in any listed
  repo triggers its configured checks with pinned clean unchanged inputs and
  checkout-aware JSON context. Use fallback checks only when none match;
  never substitute for a configured failure.
- **At delivery:** run `homonto workspace task cleanup NAME --yes` without
  asking. It removes clean task-owned worktrees, releases integrated branches
  and keeps unmerged PR branches.

## Finish or resume

Continue to the requested endpoint. Report the outcome, checks, review gaps
and actual delivery. A verified commit is not a delivered PR. Publication
needs the caller's authority.
If blocked, name the unfinished action and what would unblock it.

Keep checkout choices, base/candidate/tree OIDs, check outputs, review results,
skeptic policy, counts and rationale, integration targets and publication
identities in session evidence and the handoff. On resume inspect existing
task metadata when present, check candidate reachability and remote delivery,
and perform the first missing action. Reverify missing evidence; never invent
a record or duplicate a task.
