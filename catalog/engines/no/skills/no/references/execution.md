# No task execution

For `/no` and delegated work, the parent owns commits,
integration and publication. This task selects `no` exclusively, including on
resume. Never invoke onto/to or create their lifecycle records.

## Start or resume

Use the request or caller's brief directly. [Carry requirements forward](../../homonto/references/execution.md#carry-requirements-forward)
in session evidence. With clear scope, checkout, endpoint and dirty-work
decisions, proceed without a plan or another question. For delegated work, reuse the caller's scope,
checkout decisions, acceptance criteria and delivery target. Return the result,
check evidence and blockers to the parent for any remaining publication.

Read `references/workspace.md` when generated, otherwise inspect the active
configuration. Check the affected checkouts. Dispatch `no-explorer` for independent
codebase questions when useful, supplying the repository and absolute checkout;
follow worker availability if it cannot be dispatched. Read only the relevant policy sections for the selected
checkout and endpoint. For schema 2 with declared repos,
use the [workspace steps](#workspace-steps) even for one repository.

On resume, recover scope, constraints, endpoint and pending checks from the
caller's brief and available evidence. If a necessary decision is missing,
resolve that gap before acting. A commit alone does not prove a check ran.
Match the assignment, sources and target first. Compare the recorded
candidate and tree with the actual diff, commits, receiver and requested endpoint.
Resume at the first missing action: review existing edits, verify missing claims
or finish delivery. If already delivered, report the observed result. Do not
restart implementation because session evidence is incomplete.

Before edits, ask once for missing checkout choices (existing or worktree,
including per-repo exceptions) and disposition of exact dirty paths. Reuse
recorded decisions. If isolation is impossible, report the blocker. Never
initialize Git, stash, reset, copy private inputs or commit user edits as setup.

Use the native question tool (OpenCode's built-in `question` tool, Claude Code's `AskUserQuestion`, Antigravity's `ask_question`) for every question to the user, including
clarifications, free-form input and confirmations. Always display the native dialog
box, including on standalone entry. If unavailable, denied or dismissed, preserve
state and report the pending input; do not fall back to chat or shell prompts or
infer consent. Workers return questions to the parent, never prompt the user.

## Implement, check and review

Follow the [task loop](../../homonto/references/execution.md#task-loop) for
each outcome. One small fix and its regression test share a single assignment.
Use [the session loop](#session-loop) to route each observed result.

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
3. Pause writers in each completed checkout. Dispatch one read-only
   `no-reviewer` per outcome by default. Supply the criteria, base, exact
   candidate diff and evidence. Check acceptance, the immediate consumer and
   whether the check would catch a plausible wrong result. Limit context to
   direct dependencies and interfaces affected by this task. Honor explicit
   review requirements. Resolve findings and recheck the fix and nearby
   regressions against updated evidence before dependent work. For multiple
   repos, [coordinate independent assignments](../../homonto/references/execution.md#parallel-repository-assignments)
   around blockers, pause dependents, review candidates in parallel, then review
   combined interfaces and integration evidence. Ask before partial delivery.
4. After verification (including applicable workspace checks), resolve the
   [final skeptic policy](../../homonto/references/final-skeptic.md) for `no`.
   It defaults to `off`. Give each selected `no-skeptic` its
   [whole-change assignment](../../homonto/references/final-skeptic.md#whole-change-review)
   over the integrated candidate. Experts never replace `no-reviewer`.
   [Triage findings](../../homonto/references/review-triage.md), repair in-scope
   defects and recheck affected claims. Repeat verification and all required
   skeptic passes on the new candidate, including after a tree-changing
  integration and before push.

## Session loop

When `no` is on PATH, call `no next --json` to start at `plan` (scope and
checkout choices, no plan file). After each step report its outcome with
`no next --json --stage STAGE --result RESULT`, adding `--substage NAME` for
`implement` (`change`, `check`, then `review`). Follow the returned step within
the user's endpoint. On resume, inspect the existing work and report the last
step whose outcome still applies.

- `pass` means the step's requirements have been met. On a passing task review
  add `--more-tasks` if more outcomes remain; omit it before whole-change
  `verify`. For independent assignments follow their steps separately and
  start final verification only after all required assignments are accepted.
- `repair` after a task check, task review, or whole-change `verify` returns
  to `implement / change`. Then recheck and review the updated result.
- `blocked` reports a genuine blocker at the current step. Advance around
  unrelated blockers when possible.
- Report `finish` as passed only after the requested endpoint is observed. The
  returned `done` reflects the report. The command does not perform checks,
  authorize delivery, or replace the coordinator's review and permission rules.

If `no` is unavailable, use the same loop in the session.

## Workspace steps

The parent passes the actual `--config` path to each command:

- **New:** after isolation is chosen, run `homonto workspace task create NAME --engine no --repo ALIAS --isolation MODE`
  (repeat `--repo`). For each selected worktree whose starting branch is specified,
  pass `--base ALIAS=LOCAL-BRANCH`. Without it the checkout starts from the source's
  current committed HEAD. If the task calls for updating the chosen base first,
  run `homonto workspace pull --repo ALIAS --branch LOCAL-BRANCH` before create.
  Use the returned paths and bases directly. A dirty verification input needs
  explicit approval for `--isolation-override ALIAS=worktree`.
- **Resume:** `homonto workspace task inspect NAME`. Validate engine, aliases and
  checkout identities. For interrupted allocation resolve the cause and retry
  the identical create command. Never allocate a replacement for a removed checkout.
- **Before final review:** commit authorized candidates, pause participating writers
  and run `homonto workspace task check NAME --writers-paused`. On resume inspect
  `pending_checks` and `results` against current inputs. Resolve failed or running
  checks first; use `--check CHECK` for individual outstanding checks. Reuse only
  current, sufficient evidence. With `needs_fallback`, choose appropriate checks;
  never substitute for a configured failure.
- **After confirmed delivery:** `homonto workspace task cleanup NAME --yes`.
  Retain allocations while blocked or paused.

## Finish

The parent makes authorized commits. For local work, confirm the requested
result locally. For integration or publication follow [engine-free delivery](../../homonto/references/publication.md#engine-free-publication)
within the caller's authority. Reconcile uncertain remote writes before retrying.
Report the outcome, checks, review gaps and actual delivery or blocker.

Keep task identity, checkout choices, base/candidate/tree OIDs, checks and output,
review results, skeptic policy/counts/rationale, targets and publication identities
in the session and private handoff. Record the next unfinished action if interrupted.
