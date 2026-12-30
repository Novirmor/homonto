# Task execution and evidence

Use this policy for the selected engine. The dispatcher chooses the path; the phase
owns its actions; this reference owns dispatch fallback, task granularity, and
evidence reuse. Follow [autonomy](autonomy.md) and the
[workspace policy](workspace-policy.md) throughout.

## Carry requirements forward

Start with the user's request or the caller's validated brief. Reuse decisions
and investigation that still apply. For a direct request, the conversation can
be the source. Do not require a ticket, a planning pass or another approval.

- Keep the source reference and revision when available, accepted decisions,
  boundaries, open blockers and requested endpoint. Distinguish accepted
  constraints from proposals, expert advice and technical hypotheses. A brief
  grants no permissions and satisfies no engine gate.
- Preserve supplied criterion IDs. Connect each in-scope criterion to an
  observable outcome, the responsible repo(s) and a check with an expected
  result. Without IDs, use the behavior itself. Give the writer and reviewer
  the relevant decisions, criteria, evidence and unresolved risks. For a
  cross-repo criterion, assign each part to its own checkout and check the
  combined behavior before claiming coverage.
- On resume, match the original assignment and read existing work first.
  Recheck relevant sources, blockers and bindings. Refresh stale findings and
  affected tasks or checks only. Resolve technical gaps from evidence; stop
  for a blocking dependency or conflicting product decision. Do not silently
  widen scope, repeat settled questions or count research as verification.

Use the engine's existing records. Keep private details in authorized context;
use safe references or sanitized outcomes in shared records. If a necessary
decision cannot be recovered, ask for that decision rather than guessing.

## Task loop

Use this loop for each independently verifiable outcome in `no`, `to`, and
`onto`. Keep the engine's existing task and evidence format.
Report progress as `plan` (scope and approach), `implement` (the per-task loop),
`verify` (whole-change checks), or `finish` (reach the requested endpoint).
Include the engine's substage when it helps. Report `done` only after observing
the requested endpoint; an archived record alone does not establish delivery.
Apply [worker availability](#worker-availability) separately to implementation
and review. Direct implementation changes who edits, not who reviews.

1. **Implement.** On resume, inspect the existing diff first. If it covers the
   task, go straight to verification, even if its checkbox is open. The
   coordinator can run missing checks without starting an implementer. For
   remaining edits give the engine's implementer the outcome, acceptance criteria,
   owner, checkout, base, allowed files and expected check result. The coordinator
   handles records and any permitted direct edits. Respect the engine's TDD rule:
   a failing reproduction is evidence for the fix, not a finished outcome.
2. **Verify.** Inspect the actual diff and [check the evidence](#candidate-bound-verification)
   against the criteria. Run missing or invalidated checks. An unexpected failure
   returns to the writer for diagnosis and repair.
3. **Review.** Pause writers on that checkout. Give one read-only reviewer
   the task contract, exact task diff and verification results. Check the
   outcome, its immediate consumers and whether the check would catch a
   plausible wrong result. For a joined batch cover each task and the seams
   between them on the integrated tree. Independent checkouts may proceed
   in parallel. Use the [review result contract](review-triage.md#review-results).
   Even the last task stays local to its delta. The [final skeptic](final-skeptic.md)
   owns whole-change review; disabling it does not expand task review.
4. **Repair.** [Triage findings and bound rechecks](review-triage.md). Return confirmed in-scope
   defects to the writer. Set check ownership before dispatch: the writer
   reproduces and verifies the defect, the coordinator covers remaining checks.
   If the task requires the writer to run the suite, compare that result before
   scheduling it again. Have the reviewer assess the repair and adjacent risks
   on the new candidate.
5. **Accept.** Resolve blocking findings and account for every criterion before
   checking off the task or starting dependent work. On resume, finish any
   missing verification or review of existing edits before accepting them.
   A commit alone is not acceptance.

After the tasks, complete the engine's final verification using matching
evidence and any outstanding checks. Run the configured skeptic passes.
Neither a domain expert nor a final skeptic replaces task review.

## Dispatch capability

### Parallel repository assignments

Installations may contain onto, to and no together. A task selects exactly one
engine; preserve it on resume and ignore the other engines for that task.
`no next` routes session reports without writing a plan or lifecycle state.
Onto/to retain their native lifecycle gates and registered execution bindings.
Do not convert an active task into another engine.

The parent model chooses dependencies and concurrency, across repositories
first: exactly one repository per implementer assignment, one writer per
checkout. Supply selected engine, writable alias, absolute checkout, base,
contract and verification, plus all declared repository paths as readable
context. Assignment scope governs writes; it is not a runtime sandbox. There
is no scheduler or cross-session checkout reservation. Serialize same-repo work
and parent-owned workflow mutations. Continue independent assignments around
blockers while pausing their dependents.

Ask the user once per task for existing checkouts versus worktrees, with per-repo
exceptions, unless the request or recorded decision already selects them; reuse
that choice on resume and at every phase. Clean checkouts do not waive the choice.
Native onto `branch` means execution in the existing checkout on a safe source
branch; `worktree` uses registered allocations. Preserve per-repo exceptions in
workspace-task metadata rather than overwriting them with a phase default.
In schema 2, record it with
`homonto workspace task create NAME --engine ENGINE --isolation MODE --repo ALIAS`
(repeat `--repo`, add `--change CHANGE` for onto/to). Use the actual `--config`.
Inspect/resume with `homonto workspace task inspect NAME`, not a new allocation.
Dirty unchanged verification inputs require a user disposition; an approved
committed snapshot uses `--isolation-override ALIAS=worktree`. Never transport
dirty input silently. Shared metadata records checkout facts and results, not
plans or lifecycle phases. Follow native allocation ordering under workspace policy.

The parent owns all source commits, branch integration and publication. Workers
return edits and verification evidence. Review completed per-repo candidates in
parallel while those checkouts have no writers, then review the combined
interfaces and integration results. Commit candidates before integration checks.
Pause every participating writer; unrelated work may continue. Run
`homonto workspace task check NAME --writers-paused`. Named configured checks
match when ANY listed repo changes; unchanged participants stay pinned to their
clean committed revisions. Commands receive `HOMONTO_INTEGRATION_CONTEXT`, a
JSON file with actual checkout paths and revisions. Changes invalidate affected
results. Model-selected fallback applies only when no configured check matches,
never to a configured failure. Ask before delivering a partial subset.

At delivery, task cleanup removes clean owned allocations without asking; an
unmerged PR delivery keeps its branch. onto/to native bindings still require
their terminal lifecycle and terminal cleanup. No worker performs allocation or cleanup.

### Worker availability

Check actual host dispatch and the required worker before assigning work. Apply
the following table to implementation, review, and final skepticism in both
workflows, including re-verification after integration:

| Situation | Action |
|---|---|
| Dispatch and worker available | Use the phase's assigned worker; validate its result against the repository |
| Dispatch or worker unavailable | Coordinator implements or reviews directly; record which independent pass was unavailable and perform its checks without claiming an independent verdict |
| Repository or user explicitly requires independent review | Missing dispatch/reviewer is a blocker; ask only for a real authorization decision, never silently waive it |
| Tool permission denied | Triage it under [permission blocks](#permission-blocks); no direct execution or alternate tool as a workaround |
| Worker failed or returned blocked | Resolve evidence requests and retry with the complete pack; an unsuccessful attempt is not absence and is not a completed pass |

Use one worker per focused question, with bounded concurrency appropriate to
scope and cost. Choose direct work for small tasks only where the engine
permits it. On resume, preserve the current contract's writer and build mode.
The size of the remaining diff does not reassign the task. Reconcile any
in-flight worker and its edits before dispatching unfinished work. With dispatch available,
onto, to and no use their configured final skeptic policy (defaults: `two`
for onto, `one` for to, `off` for no). The task reviewer is separate.
Technical inability must be recorded as a gap, not a passing worker verdict.
An exhausted recovery is a factual blocker under autonomy.

Every worker receives Owner, Repo, absolute Cwd, relevant contract, exact candidate
or diff, and readable evidence. The coordinator owns records and workflow calls.
Source-only workers never edit records. Existing permissions and write scopes
remain binding in direct mode.

## Focused exploration

With dispatch available, default to `onto-explorer` or `to-explorer` for their respective engines and `no-explorer` for `no`. Use the selected explorer for
unresolved code questions in the selected engine, including resumed
repairs. Dispatch **before the first source or test read** for that question.
Listing paths for orientation is fine. Never combine preflight reads with a
loop over the implementation, tests or a full source diff. The question is
what triggers delegation, even if the whole project fits in one tool call.

- **Before planning:** map unfamiliar code, behavior ownership, existing tests and
  integration points before choosing affected files or an approach.
- **Before implementation:** resolve unclear call paths, dependencies, impact or
  competing existing patterns before handing an implementer an uncertain contract.
- **During finding triage:** investigate disputed behavior, whether a defect was
  introduced by this assignment, and the smallest repair boundary before accepting
  a review demand. Use fresh exploration when an unexpected failure's cause is
  unclear, not only after repeated speculative fixes.

For example, a wrong CLI result could originate in parsing, filtering or
rendering. Ask the explorer to trace that result before choosing a file to
edit. Reuse a validated caller brief when it answers the question. A failing check
stays in the selected engine. Do not start a standalone diagnosis workflow
or borrow another package's workers during investigation.

Assign one bounded question per explorer with the current request, explicit
non-goals, Repo/absolute Cwd, candidate and relevant evidence. Dispatch
independent questions concurrently. While they run, handle independent
preflight and wait for the answers before choosing files.

**Validate the conclusion once.** Ask for the decisive file and lines, affected
callers, regression test and remaining uncertainty. Spot-check the claim that
determines the change with a narrow read or a discriminating probe. For example,
if filtering drops valid results, check that branch and reuse the cited caller
path. Reopening the entire call chain duplicates the explorer's work. Widen the
check for a concrete missing link, conflicting evidence or changed inputs.

Carry the verified conclusion, scope and test location into the task. The
coordinator owns decisions and runs shell-only probes. Discovery is not final
verification. Explorers remain read-only and do not replace review or final skepticism.

Reuse grounded answers while their candidate and inputs remain valid; do not add
an explorer pass solely because the phase changed. Trivial, already-grounded work
may proceed directly. When dispatch is unavailable, investigate directly and state
the fallback; honor denials rather than routing around them. Exploration never
authorizes extra implementation or expands the user's request.

## Permission blocks

A worker whose tool call is denied, or whose prompt the user rejects, returns
instead of working around it. The block hands the assignment back to you; it
does not end the task. Read the worker's `Permission block` return. A rejected
prompt can end a worker before it returns anything; the workflow plugin then
adds a `Homonto worker permission blocks` notice to your context naming the
worker, the refused action and its exact command or resource.

Triage before you ask the user:

1. **Needed?** Check whether the assignment really requires the refused action.
   If a command inside the worker's permissions answers the same question (a
   read instead of a write, a focused test instead of a broad script, evidence
   you already hold), re-dispatch with that instruction.
2. **Role boundary or user refusal?** A static deny in the worker's permissions,
   such as a reviewer's shell or an implementer's push or workflow command, is a
   division of work, not a verdict on the action. If the action is inside your
   own permissions and task authority, run it yourself and re-dispatch with the
   result; that is ownership, not a workaround. A rejected prompt is the user's
   decision: never re-run that action on your own, by any tool.
3. **Ask once.** For a rejected prompt, or an action outside your own authority,
   use the native question dialog. Name the worker, the exact command or
   resource, why the task needs it and what is already done. Offer the viable
   choices, recommended first: you run it with the user's approval; the user runs
   it and sends you the output or the missing information; continue without it
   and record the gap; or change scope. Put simultaneous blocks in one dialog. A
   free-form answer is a valid resolution.
4. **Resume.** Inspect any partial edits the blocked implementer left before you
   re-dispatch; never discard them silently. Give a fresh worker the complete
   pack, the preserved task ID, and the resolution with its evidence. Do not ask
   again about a block the user already resolved for the same task and action.

Keep independent assignments moving while a block is pending. If the dialog is
unavailable, denied or dismissed, report the pending block with its exact command
and the choices above. The user resolves it by replying to you with a decision,
the output or the missing information, and the task resumes from that answer.
A block becomes a hard blocker only after triage, when the user refuses or no
answer is available.

## Terminal cleanup

Closing a change authorizes its cleanup: run it at close, without asking. As
soon as onto/to delivery is terminal (archived with integration recorded,
`to done`, or an explicit abandon), inspect `<engine> cleanup list --dir "<configRoot>" --json`,
preview the generation with `<engine> cleanup preview <name> --identity
<identity> --dir "<configRoot>" --json`, then run `<engine> cleanup apply <name>
--identity <identity> --yes --dir "<configRoot>" --json` and inspect its result.
Use `homonto workflow cleanup list --config "<config>" --json` for a cross-engine
inventory. A PR delivery does not wait for the merge: the retained branch keeps
its commits. The binaries own eligibility, blockers and cleanup-pending/complete
state; never infer them from checked tasks.

Cleanup removes the change's worktrees and its scratch folder
`<tmp>/<engine>/<name>/`. Do not delete workflow directories, edit registries or
force-remove checkouts yourself. Blocked cleanup remains reported and preserved,
never relabeled complete. Resolve the blocker under the dirty-work policy (a
decision about the user's own changes goes through the native question dialog)
and retry the same identity; archives and native branches remain. No-task
allocations run `homonto workspace task cleanup NAME --yes` at the same point.
`homonto tmp clean` previews, and with `--yes` empties, scratch that belongs to
no active change.

## Reviewable tasks and commits

Tasks describe independently verifiable outcomes. Split distinct outcomes or
uncertain ownership, not a fixed number of lines. Keep implementation and focused
tests together. Generated files can make a cohesive change large without creating
another task. Default to one focused commit per task; a cohesive commit may land
several tightly coupled small tasks if it names them and records each verification.
Never check off a task before its assigned work and evidence have landed. Keep
source and records ownership separate under the workspace policy.

Append discovered work before doing it. Keep stable task IDs and completed history;
do not renumber, delete, or rewrite completed tasks to hide prior decisions.
When a new prerequisite blocks the next task, record the dependency and next
executable task in notes before dispatch, without moving checkbox entries.
On resume, use that explicit dependency order; otherwise start at the first
unchecked task. Restore normal order once the prerequisite is complete. A
superseded task keeps its ID and reason. Onto keeps task/plan pairs in sync.

## Candidate-bound verification

1. **Compare.** Inspect the current base and changes, including staged,
   unstaged, relevant untracked files and any pre-existing edits the test
   exercised. Wait for the inspection result before running another check.
   Compare it with the worker's tested candidate, command, cwd, relevant
   inputs/environment, exit status and actual output. A diff summary or bare
   pass claim alone cannot establish a match.
2. **Decide.** Evidence from this invocation may satisfy multiple checkpoints
   when inputs are unchanged and coverage matches the claim. Run checks with
   missing or invalid evidence and any separately required independent checks.
   Do not rerun just because the agent or phase
   changed. For example, if the worker edited a renderer but the test also used
   a pending filter fix, match both changes before accepting the result.

Prefer the literal check command. When a wrapper must capture its status, use
`rc=$?` and propagate it with `exit "$rc"` (`status` is read-only in zsh).

After compaction, validate recorded provenance before reuse; uncertain provenance
requires a rerun. Changed source, test inputs, dependencies, environment, time-sensitive
external state, or merge/conflict resolution invalidates the affected evidence.

Each final phase checks coverage, runs missing or invalidated checks, and records
honest gaps. A final skeptic receives the complete final-candidate evidence pack;
an earlier task review does not replace it. Changed candidates require fresh final
review under the dispatch policy above. Onto's required scenario evidence, report
hashes and receipts still apply: regenerate affected reports/receipts, never claim
that an old artifact hash covers an edited report.

## Implementer return

The coordinator supplies this contract with each task, pasted or as a
worker-readable absolute path; do not assume inherited context. Return a concise
message for the coordinator, not a new report file or a claim that the workflow
is done. Include:

- **Outcome:** complete, partial, or blocked for this assignment, not the whole workflow.
  Name the task and preserve any handed task ID and trace marker.
- **Changes:** files changed, what changed and why. Identify the uncommitted
  candidate with its base and exact diff, including new files. The parent commits.
- **Verification:** for each check, identify the tested candidate, absolute cwd,
  literal command, relevant inputs/environment, exit status, and literal verification
  output or a readable output path. State which expected passing signal was
  observed and what it proves. Keep failure and skip information intact; an exit
  status of zero when no tests ran is not evidence that the behavior passed.
- **Gaps / discovered work:** checks that did not run, unavailable evidence,
  remaining failures, and needed work outside scope — reported, never done.
- **Permission block:** only when a tool call was denied or a prompt rejected.
  Give the tool, the exact command or resource, the denial text, why the task
  needs it, any allowed alternative, and the work done before the block. Return
  `blocked` or `partial`; never retry, rephrase or switch tools to get around it.
- **Questions:** only unresolved goal, scope, ownership or authorization decisions.
  Technical blockers belong with their evidence under gaps; do not invent a user
  decision. Return a unified diff if requested.

Illustrative returns (replace the sample evidence with the task's actual results):

> **Outcome:** complete — task 1.2, reject an empty name.
> **Changes:** parser.go and parser_test.go; uncommitted candidate at base `<SHA>`
> plus the supplied diff (including the new test file).
> **Verification:** that candidate, cwd `/work/app`, `go test ./...`, Go `<version>`,
> dependencies from go.sum, exit 0; output `ok example/app 0.012s`.
> The empty-name regression and package suite ran and passed.
> **Gaps / discovered work:** integration tests did not run; not required by this task.
> **Questions:** none.

> **Outcome:** partial — task 1.2; implementation present, verification incomplete.
> **Changes:** same uncommitted candidate and diff supplied above.
> **Verification:** cwd `/work/app`, `go test ./... -run '^TestEmptyNmae$'`,
> same candidate and inputs, exit 0; output `ok example/app 0.003s [no tests to run]`.
> No regression was exercised; this is not a passing verification of the fix.
> **Gaps / discovered work:** run the correctly named regression and required suite
> before completion. If still able to execute, correct the selector and run them
> before returning; an avoidable command typo is not a blocker.
> **Questions:** none.

The coordinator validates the diff and evidence against the actual candidate
under the verification policy above. A formatted worker report alone never
establishes completion.

## Domain expertise

For a task requiring installed domain expertise, load `expert` and the selected
domain skill. Give the selected engine's writer the skill, grounded analysis,
decisions and acceptance criteria. Obtain domain review of the actual candidate
when warranted. Experts supplement general review and required skeptics; they do
not own source writes, lifecycle mutations or publication. An expert-only design
or analysis stops at its requested deliverable without creating an engine task.
