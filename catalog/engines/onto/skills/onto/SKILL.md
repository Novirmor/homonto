---
name: onto
description: Dispatch an explicitly selected onto workflow or resume an existing onto change. Discover state and route full or light phases. Unselected new work goes through homonto workflow selection; informational questions do not start a change.
---

# onto — Workflow Dispatcher

## Purpose and entry

Route a selected onto change through open → design → build → verify → close.
Light owns its preset lifecycle. The dispatcher performs no phase work.
Use it for an explicit onto choice or a matching existing onto change. Answer
informational questions without creating workflow state.

Follow [autonomy](../homonto/references/autonomy.md), including the native question tool (OpenCode's built-in `question` tool, Claude Code's `AskUserQuestion`, Antigravity's `ask_question`) for required decisions. Continue through the full success endpoint:
verification, archival, integration and authorized publication. An explicit earlier
endpoint, pause, blocking decision or hard blocker can stop the invocation.
At entry [capture the endpoint](references/delivery.md#capture-the-endpoint) and
[check prerequisites](references/delivery.md#check-delivery-prerequisites-early).
Read only the routed skill and applicable policy sections. Defer verification
protocols, close lint and publication detail until those actions are due.

## Required inputs

- Request and any explicit path/endpoint or recorded decisions.
- Generated `references/workspace.md` for exact config, records and source roots;
  inspect the active configuration if absent or stale.
- Shared [workspace policy](../homonto/references/workspace-policy.md) before writes.
  Keep all workflow calls that accept it on `--dir "<configRoot>"`.
- `onto` binary and installed framework; only the binary writes state/sidecars.

## Ordered actions

### 1. Preflight

Inspect the workspace and workflow records separately from source code.
If behavior ownership, callers or test coverage need discovery, dispatch
`onto-explorer` before reading source or tests, including during light setup.
Use the returned citations to ground the proposal.

Run `onto version` and check the framework-install gate at configRoot. For missing
or incompatible tooling, follow [bootstrap recovery](../homonto/references/autonomy.md#root-and-bootstrap).
No handwritten state or fabricated installation directories. Required failures
block mutations; authorized investigation can continue.

Read generated `references/tooling.md` and run declared provider probes; optional
provider failures warn and proceed. Use `references/tmp.md` when present for
transient evidence. Check actual dispatch using
[execution policy](../homonto/references/execution.md) before creation.

### 2. Discover and select

Inspect the selected onto inventory before new work. Read
[discovery](references/discovery.md) for active/archive matching, dependencies,
dirty-work attribution and first-use bootstrap. Resume a unique matching change;
ask through the native question tool only for unresolved identity or scope conflicts.

For genuinely new work, apply [workflow selection](../homonto/references/workflow-selection.md).
`/onto` selects the onto family, not light or full: recommend the viable path and
ask once unless a path was specified. `/onto-open` and `/onto-light` select
explicit paths. Never reopen selection on resume or silently downgrade
full onto to a preset. Selection and escalation use that reference's eligibility
table; verification risk is assessed separately by `onto-verify`.

### 3. Derive

For a quick routing check on an active change use `onto next <name> --json
--dir "<configRoot>"`. Follow `skill` and `step`; the first `blocker` applies
to the recorded phase, which may be ahead of the work. `review-exit` calls
for the phase checklist. Use the same routing rules below when you already
have current state and gates; no extra query is required.

Read `onto state <name> --json --dir "<configRoot>"` and the referenced artifacts.
Use its `derived_phase` and `phase_mismatch`, not conversation history. On resume,
read `onto handoff <name>` and any truncated source artifacts before acting.
Recover constraints, pending checks and blockers from the current proposal,
tasks and notes. Follow state field references only for fields in question.

Files win downward; gates win upward. For mismatches, missing state, preset
upgrades or a defect after a passing report, follow
[recovery](references/recovery.md) before routing. The routed skill accepts the derived phase
and skips `onto advance` when recorded phase is already ahead.
Only `onto set workflow <name> full` records an objective preset upgrade; never
hand-edit state or use a backward phase write.

### 4. Route

| Selected workflow / derived state | Load |
|---|---|
| light, any phase | `onto-light`; its resume map selects setup/build/verify/close |
| full, open | `onto-open` |
| full, design | `onto-design` |
| full, build | `onto-build` |
| full, verify | `onto-verify` |
| full, close | `onto-close` |
| done | Follow the delivery loop's endpoint check; native done alone does not prove PR readiness |

Respect a preset's recorded open/design setup even if empty scaffolds derive
build. Phase completion loads the next phase in this invocation; implementation
checkoffs alone are not completion. Ticket intake carries its authorized delivery
target and integration mode into the workflow before close; publication still
uses the [shared contract](../homonto/references/publication.md).

## Delegation

| Task | Worker |
|---|---|
| Locate behavior or investigate a bounded question | `onto-explorer` |
| Implement an assigned source task | `onto-implementer` |
| Review a candidate diff | `onto-reviewer` |
| Challenge final evidence | `onto-skeptic`, lenses from `onto-verify` |

The coordinator owns planning, scope, decisions, workflow calls, records and
commit validation. Workers never prompt the user. Supply Owner, Repo, absolute
Cwd and complete readable evidence. Follow the shared execution policy for
unavailable dispatch; never treat a denial or blocked worker as absence.

Schema 2 same-repo writers stay serial in their validated bindings. Legacy schema
0/1 combined workflows may use disjoint task worktrees only under
[subagent-protocol.md](../onto-build/references/subagent-protocol.md)'s five
conditions. Read-only questions may run concurrently with bounded, distinct
assignments. In direct mode the coordinator edits; in subagent mode workers edit
only assigned source tasks and return edits and evidence. The parent owns all commits.

## Completion evidence and next route

Run `onto gate <name> --json` for the recorded phase. Resolve `blocking: true`
entries before advancing. A missing artifact, unfinished task or dependency
needs work, not a dialog. Use `set_argv` only when present and supported by
evidence. Record build and TDD choices before implementation; do not invent
them retroactively to clear a non-blocking entry. Perform the review, then
record its result; a token does not imply personal user approval.
Select technical defaults from evidence under autonomy. Never invent evidence,
accept deviations, waive obligations or abandon a change without required intent.

Phase skills own their exit checklists and the next route. Edit retained prose
for clarity using `onto-no-slop`; no separate style receipt is required. Preserve
machine-read markers, task identifiers, normative requirements and literal output.
At the final endpoint confirm `done` derives from completed integration, not
merely an archived directory, then establish the requested delivery facts under
the delivery loop. Report blockers with evidence and preserved state.
