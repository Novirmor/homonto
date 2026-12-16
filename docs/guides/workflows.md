# Workflows — choosing and how they behave

homonto ships three engines and one workflow package. This page compares
them, shows how a request is routed, and describes the behavior they all
share. Each has its own page: [onto](onto-workflow.md), [to](to-workflow.md),
[no](no-workflow.md), [h](h-workflow.md).

[Experts](experts.md) supply architecture, UI/UX, database and security knowledge
independently of these execution choices. Their analysis/design can stand alone;
implementation passes their skills and criteria to the selected engine's writer,
with domain review supplementing its existing review passes.

## At a glance

| | **onto** | **to** | **no** | **h** |
|---|---|---|---|---|
| Kind | engine | engine | engine | workflow |
| Phases | `open → design → build → verify → close` (+ `light` preset) | `plan → do → done` | none | per skill |
| Binary | `onto` (owns state, enforces gates) | `to` (owns state, light gates) | — | — |
| Records | Proposal, tasks, verification and evidence; full adds design, detailed plan and applicable spec deltas | `tasks/<name>/plan.md` and state | session evidence and applicable workspace metadata | none of its own |
| Verification | scenario evidence and receipts, two final skeptics by default for both paths | real checks, `--verified --evidence`, one final skeptic by default | checks + reviewer; final skeptic off by default | per engine used |
| Best for | formal handoff or audit | ongoing product development with resumable plans | implementation and review without lifecycle records | project tickets and GitHub PRs |
| Escalation | light → full within onto | scope decision if requirements conflict | scope decision if requirements conflict | — |

### Which path fits this change?

Consider a notes app. Choose by what you need to keep and what the change risks:

| Request | Recommendation | Why |
|---|---|---|
| Fix a typo and review the diff in this session. | `no` | No persistent development plan needed. |
| Build my side project, starting with search across the API and UI. | `to` | A plan, decisions, checks and Git history are enough to continue development across sessions. |
| Repair a sorting bug and provide formal regression evidence for handoff. | `onto light` | A reproduced bug within one module and an existing contract fits the preset. |
| Change who can read shared notes. | Full `onto` | A permission change needs close scrutiny even if the diff is one line. |

You can keep using `to` through the entire life of the app. A new capability
rules out `onto light`, but it can fit `to`. Choose full `onto` when you need
formal design review, specification tracking or evidence gates.

## How a request is routed

The following routing is for implementation. An expert-only analysis, design or
review finishes at its requested deliverable without creating a lifecycle task.

```mermaid
flowchart TD
    A[Your request or slash command] --> B{Existing task or change matches?}
    B -- yes --> R[Resume in its recorded engine<br/>no new question]
    B -- no --> C{Path chosen explicitly?}
    C -- "/to, /no, /onto-light, /onto-open" --> E[Use that path]
    C -- "/onto (family only)" --> F[Ask once: light or full]
    C -- "no choice" --> G[Ask once: recommend among viable<br/>no, to, onto light, full onto]
    F --> E
    G --> E
    E --> H[Load the engine's dispatcher<br/>drive to the endpoint]
```

Rules behind the diagram:

- The question is asked **once**, using OpenCode's `question` or Claude Code's `AskUserQuestion`,
  **before** any task is created — never again on resume, after compaction,
  at a phase boundary, or on automatic preset upgrade.
- The recommendation follows inspected scope and risk, not "shortest path".
  Small work may fit `to` or `onto light`; both are offered.
- Options that can't be used are excluded with a reason (engine not
  installed, repository policy, preset limit). Answering never installs an
  engine or waives a gate.
- An informational question ("how does onto verify work?") never starts a
  change.

### Preset eligibility

| Path | Fits when | Upgrades to full onto when |
|---|---|---|
| `onto light` | A reproduced bug or bounded edit in one module, within an existing contract. Uses the configured final skeptic policy (default two for onto). | Cross-module coordination, architecture/schema/dependency change, new public API or capability, changed requirement, a security-sensitive surface, or unresolved scope or risk |
| full `onto` | You ask for its record, or design/evidence obligations require it | never downgraded |
| `to` | Product development with a resumable plan and no requirement for onto's formal gates | incompatible obligations → asks you; stays `to` |
| `no` | Implementation and review without lifecycle records | incompatible scope → asks you; stays `no` |

For `onto light` only, above five files or 200 changed lines, excluding tests and workflow bookkeeping,
the coordinator [reassesses the scope](onto-reference.md#onto-scale-change---json---set).
For example, updating six translations of one message can stay light with a
reason. A one-line permission change requires full onto.

### One engine per task

All engines can be installed together. A task uses exactly one and keeps it
for its whole life. The coordinator never mixes artifacts or silently
switches engines; if new obligations don't fit the chosen engine, it asks you
for a scope decision. [Promotion](to-reference.md#to-promote) and
[demotion](onto-reference.md#onto-demote-change---as-name---yes) are explicit
manual conversions for eligible active changes. Both require `--yes` and
refuse registered worktree bindings.

## What counts as a completed task?

`no`, `to`, `onto light` and full `onto` use the same [task loop](../adr/0112-review-each-task-outcome.md).
The unit of review is an observable outcome. For example, an empty-query
fix and its regression test go to review together, once the test passes.

1. The writer implements the outcome. The coordinator checks the actual diff
   and the verification results against the original request.
2. With edits paused, the engine's reviewer checks correctness and completeness.
   Direct implementation still gets review. If the reviewer is unavailable,
   the coordinator records the gap and checks directly. An explicit requirement
   for independent review still blocks completion.
3. If the writer repairs a defect, the coordinator reruns affected checks and
   the reviewer rechecks the repair. Only then can dependent work start.

The coordinator follows these instructions even when no CLI tracks the work.
`no` keeps the result in the session, `to` checks off `plan.md`, and `onto`
checks off `tasks.md`. Final verification and any configured skeptic passes
assess the whole change after task review.

### What happens after a finding?

`Status: complete` means the reviewer finished the assigned check. A completed
review can still identify a blocking defect. The coordinator tracks each
defect by ID and records the evidence for fixing or dismissing it.

- **Missing evidence:** supply the requested output and retry the blocked
  pass. Keep other completed reviews if the candidate and their conclusions
  still hold.
- **Changed implementation or tests:** verify and review the fix, including
  affected interfaces and adjacent regressions. If the final candidate changed,
  repeat final verification and every [required skeptic pass](configuration.md#workflow-records--workflow)
  on the new candidate. Reassess `auto` against the whole diff.

## Who does what

```text
                 ┌──────────────────────────────┐
  you ──────────▶│ homonto (coordinator)        │  owns: engine choice, state changes,
                 │ loads onto / to / no / h-*   │  commits, integration, publication,
                 └──────┬───────────────┬───────┘  every question to you
                        │ delegates     │ delegates
          ┌─────────────▼───┐   ┌───────▼──────────────────────────────┐
          │ implementers    │   │ explorers · reviewers · skeptics ·   │
          │ (write code,    │   │ h-spike · h-review                   │
          │ run checks)     │   │ (read-only, many in parallel)        │
          └─────────────────┘   └──────────────────────────────────────┘
```

- Specialists never ask you anything. They return `Questions:` and
  `Evidence requests:`; the coordinator investigates, runs the probe, or asks
  you once.
- Implementers return edits and evidence; the coordinator verifies and
  commits.
- Only the coordinator runs `onto`, `to`, and `homonto` mutations.
- `/no` and the standalone commands run in whatever agent you're using; the
  rest run in `homonto`.

## Shared behavior

These policies live in the shared `homonto` skill and apply to every engine.

### Drive to the endpoint

A command continues through implementation, verification, review triage,
repair, re-verification, archive, integration, and authorized publication in
one invocation. A checked-off task list, a passing test, or a phase boundary
is a checkpoint, not completion. The coordinator returns to you only for:

- the success endpoint;
- an endpoint you named ("plan only", "stop before PR");
- a decision only you can make (product intent, scope, a waiver,
  destructive ambiguity);
- a hard blocker after permitted recovery, reported with evidence and the
  next action.

### Permission blocks come back to the coordinator

When a worker's tool call is denied, or you reject one of its prompts, the
worker stops and returns the exact command and why it needs it. The coordinator
checks whether the action is needed, runs what its own authority covers, and
asks you once about the rest. You can let it run the command, send it the
output or the missing information, continue without it, or change scope. The
work then resumes with a fresh worker. A prompt you rejected is never re-run
without your answer ([ADR 0077](../adr/0077-hand-worker-permission-blocks-to-the-coordinator.md)).

### Decide before asking

Technical choices with safe, reversible defaults are made from repository
evidence: where to work, how to isolate, which checks to run. Questions are
reserved for intent, scope, authorization, and dirty work no earlier answer
covers.

### Explore before guessing

The coordinator dispatches the engine's **explorer** for meaningful
discovery — unfamiliar code before planning, unclear impact before
implementing, disputed finding origin during triage — with independent
questions in parallel and cited answers checked. Trivial, already-grounded
work stays direct.

### Parallel by write scope

Read-only agents run concurrently wherever work is independent. Writers are
limited to **one per checkout**; independent repositories can each have one
implementer at the same time. Workflow-record edits are serial and belong to
the coordinator.

### Dirty work is classified, never swept away

Before writing, the coordinator inspects status, staged and unstaged diffs,
and untracked files, and shows you the exact paths. You choose once:

- **Preserve** — leave edits in place; work around them (clean-tree gates
  still apply).
- **Isolate** — work in a registered worktree from a committed base; the
  dirty checkout is untouched.
- **Specific cleanup** — an approved, named action on named paths.

Nothing is stashed, reset, deleted, committed, or copied (`.env`, secrets)
automatically. The choice carries into delegated tasks and handoffs.

### Review findings are triaged, proportionately

Every skeptic or reviewer finding gets a disposition: repair, evidence probe,
justified dismissal, or a blocking decision for you. Repairs are judged
against **your current request**, including their cumulative size: routine
in-scope repairs proceed without asking; a repair that materially widens
behavior, scope, or risk needs your approval first. For a conflict-resolution
request, only regressions caused by the resolution are in scope. Optional
improvements are recorded as follow-ups. A reviewer's severity label does not
expand the acceptance criteria; real data loss and credential exposure stay
blocking.

### Verification is bound to a candidate

Evidence describes an exact commit. A code change after verification
invalidates the result and the skeptic verdict; both are redone on the new
candidate. Recheck after a repair is bounded to the affected claims and
adjacent risks.

### Publication is explicit

- `h-resolve-ticket` delivers locally or publishes a verified PR/MR according
  to project policy. `h-address-feedback` pushes verified changes and a summary.
- `h-resolve-conflicts` resolves only merge conflicts and authorizes its verified
  same-PR push; no comments, thread resolution or PR merge by default.
- Review comments and spike briefs are posted only after you approve the
  exact draft shown. Shell permission and past approvals are never consent.
- A requested **review-ready PR** means: open, not draft, required checks
  passing on the delivered head, no confirmed in-scope blocking findings.
  Local `done` or a PR receipt alone doesn't prove it.

### Context loss is survivable

All ground truth is on disk: state files, `tasks.md`/`plan.md`, notes, and
evidence. A fresh session re-derives the phase and resumes at the first
unchecked task. `onto handoff`, `to handoff`, `homonto workflow handoff`, and
the harness's workflow context help the coordinator resume.

### Finished work is cleaned up by the binaries

After an onto or to change closes, the coordinator reads
`<engine> cleanup list`, previews the generation it just finished, and runs
`cleanup apply` without asking: closing authorizes it. That removes the
change's worktrees (branches are kept, so an unmerged PR loses nothing) and its
scratch folder. It never deletes workflow directories, edits registries, or
force-removes checkouts itself. A blocked cleanup is reported
as blocked. See [cleaning up terminal workflows](workflow-cleanup.md).

## Driving workflows by hand

The binaries work without an agent. That's useful for scripting, CI checks,
and understanding what the coordinator does:

```sh
onto status                      # active onto changes and derived phases
onto gate add-search             # blockers, decisions and warnings
to status --all                  # to and onto changes together
homonto workflow snapshot --json # both workflows, machine-readable
onto doctor --quiet; echo $?     # exit status only, for hooks
homonto workflow cleanup list    # what finished work can be cleaned up
```

## Further reading

- [onto workflow](onto-workflow.md) · [onto reference](onto-reference.md)
- [to workflow](to-workflow.md) · [to reference](to-reference.md)
- [no engine](no-workflow.md)
- [h workflow](h-workflow.md)
- [Principles](principles.md) — YAGNI and KISS as the skills apply them
