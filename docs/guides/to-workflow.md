# The to workflow

`to` is the minimal engine: three phases, one artifact, and a small
bookkeeper binary. It keeps onto's coding standards — grounded plans,
reviewed diffs and real verification, with configurable adversarial review — without onto's
evidence gates, spec deltas, or dependency graph.

Use `to` as the everyday development engine for an entire product. For example,
you can build a side project from the first feature through later releases
with one plan per change. A feature can span repositories and sessions.
Comparison: [workflows](workflows.md). Command details:
[to reference](to-reference.md). Design rationale:
[to-framework-design.md](../to-framework-design.md).

## Two halves

| | Owns |
|---|---|
| **`to` binary** | `to-state.yaml`, the one forward transition, archiving, status, handoff, doctor. |
| **`to-*` skills** | Planning, implementation loops, review, verification, delivery. |

The binary [checks the completion record](to-reference.md#to-done) before
archiving. The `to-done` skill requires a real
verification run and the configured final-skeptic policy. The default is one
completed pass; disabling it does not bypass explicit review requirements.

## Install

```toml
[workflow]
final_skeptic = "auto" # optional shared fallback for to, onto, and no

[workflow.final_skeptic_by_engine]
to = "one" # optional override for to

[engines.to]
source = "builtin:to"
scope  = "project"

[subagents.homonto.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.to-explorer.opencode]
model = "anthropic/claude-haiku-5-5"
[subagents.to-implementer.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.to-reviewer.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.to-skeptic.opencode]
model = "anthropic/claude-opus-5-5"
```

```sh
homonto apply
to init          # creates docs/tasks/ and docs/tasks/archive/
```

## The flow

```text
 to new ─▶ plan ──to phase──▶ do ──to done --verified --evidence "…"──▶ done (archived)
            │                  │
            │                  └ tasks implemented, reviewed, committed, checked off
            └ plan.md written

 any phase ──to abandon──▶ abandoned (archived)
```

From OpenCode:

```text
/to cap the note cache at 100 entries
```

The coordinator runs plan, do, and done in one invocation, through
verification, archive, integration, and authorized publication, stopping only
for an endpoint you named, a real decision, or a hard blocker.

## The plan contract

`plan.md` is the change's single durable record — planning, decisions, review
outcomes, and final evidence all live here. For a larger feature, group tasks
by independently testable outcome and keep the final check end to end.

```markdown
# tune-cache

Goal: cap the note cache at 100 entries.
Approach: evict the oldest entry on insert past the cap.
Boundary: no other eviction policy changes; no config knob.

- [ ] Cap cache size
  - Files: `cache.go` (`Cache.Put`), `cache_test.go`
  - Change: drop the oldest entry when the 101st is added
  - Verify: `go test ./... -run TestCacheCap` — ok
- [ ] Log evictions at debug level
  - Files: `cache.go`
  - Change: one debug line per eviction with the evicted key
  - Verify: `go test ./...` — ok

Final Verify: `go test ./... && go vet ./...` — both exit 0

## Notes
- Considered LRU; rejected: access order isn't tracked today.

## Verification
```

Rules:

- One concrete outcome per task. Code and its focused tests stay in the same
  task.
- Every task has `Files:`, `Change:`, and `Verify:` (exact command and passing
  signal). Multi-repository tasks also name `Repo:` and an absolute `Cwd:`.
- **The list is live during `do`.** Discovered work is appended with the same
  contract, suffixed `(discovered <date>)`, before `Final Verify:` and
  before its code is written.
- A task made unnecessary is checked as `- [x] SUPERSEDED: <reason>`, never
  deleted.
- Each task is checked off in the commit that completes it.
- Declined review findings and decisions go under `## Notes`.
- `## Verification` gets the literal `Final Verify:` result, coverage gaps,
  the skeptic verdict, and the verified commit and tree IDs.

More task examples ship in the `to-plan` skill's `references/task-examples.md`.

## Phase by phase

### plan (`/to-plan`)

The coordinator grounds the approach in the code (dispatching `to-explorer`
for multi-file questions), writes `plan.md`, de-slops it, and advances:

```console
$ to new tune-cache
created change "tune-cache" at docs/tasks/tune-cache
  docs/tasks/tune-cache/to-state.yaml
  docs/tasks/tune-cache/plan.md
$ to phase tune-cache
change "tune-cache" advanced plan → do
```

If planning starts growing design documents, cross-change dependencies, or
evidence tables, that's onto-shaped work — the skill says so rather than
rebuilding onto inside a plan.

### do (`/to-do`)

For each unchecked task:

1. `to-implementer` makes the change in **one repository** and runs the
   task's `Verify:`; it returns edits and evidence, never commits.
2. The coordinator re-runs the check against the repository.
3. One `to-reviewer` checks the task contract, immediate consumers and
   whether the test would catch an incorrect result.
4. Findings are fixed or declined in writing (`## Notes`).
5. The coordinator commits the code and the checkoff together.

Independent repositories run in parallel; each checkout has one writer.

### done (`/to-done`)

1. Run `Final Verify:` on the final candidate (reusing earlier output only if
   inputs are unchanged).
2. Apply the [final-skeptic policy](configuration.md#workflow-records--workflow)
   to that exact candidate: `off`, `one` (default), `two`, or risk-based
   `auto`. Give each dispatched skeptic a complete evidence pack. If dispatch
   is unavailable, record a direct review as such — never label it a skeptic
   pass. Explicit independent-review requirements still apply.
3. Triage findings. An in-scope defect becomes a new task, and the flow goes
   back to `do` in the same invocation; any code change invalidates the
   previous verification and verdict.
4. Record the policy, selected and completed pass counts, candidate identity,
   rationale where applicable, and outcomes under `## Verification`.
5. Finish:

```console
$ to done tune-cache --verified --evidence "go test ./... && go vet ./... ok; to-skeptic: no blocking findings"
change "tune-cache" done, archived at docs/tasks/archive/2026-10-27-tune-cache
delivery unknown; check the requested endpoint (to status --delivery)
```

6. Complete authorized integration and publication. An archived task may
   still owe a merge or PR; the dispatcher detects that on the next `/to` and
   resumes the first missing action without re-archiving.

## Specialists in to

| Agent | Role | Concurrency |
|---|---|---|
| `to-explorer` | Read-only codebase questions with cited conclusions | one per question |
| `to-implementer` | One repository assignment; returns edits and evidence | parallel across repos, serial per checkout |
| `to-reviewer` | Focused task review | one per task by default |
| `to-skeptic` | Fresh-context attempt to refute "it works" | configured policy; one completed by default |

Bookkeeping — `plan.md` edits, checkoffs, commits — stays with the
coordinator and is never concurrent.

## Multi-repository changes

```console
$ to new release-2 --repo api --repo web --dir /work/control
```

State and `plan.md` live in the records root; tasks name their `Repo:` and
`Cwd:`. Before `to done`, every selected repository must be clean and its Git
state readable. Schema 2 adds frozen bases (`--base api=main`) and
registered worktrees. See [workspaces](workspaces.md).

For schema 0/1 without `--repo`, `to done` records the current commit if
available and skips the cleanliness check.

## Recovering

```console
$ to status
tune-cache	do	1/3	first open: plan.md:9
$ to handoff tune-cache
change: tune-cache
phase: do
created: 2026-10-27
next: resume implementation with `/to-do` for tune-cache; first open task at plan.md:9 (1/3 checked); check prerequisites
next argv: ["to" "status" "--json" "--dir" "…"]

plan.md:
# tune-cache
…
```

The pack contains the plan head, every unchecked task contract, `Final
Verify:`, and bounded notes/verification. Check dependencies before selecting
the first executable task.

If the session stopped during `to done` or delivery, look up the task across
active and archived generations. Run both commands from the config root:

```sh
to status --delivery --json
homonto workflow handoff --workflow to --change tune-cache --identity "$ID" --json
```

Set `ID` to the `identity` matching the original task. A name can be
reused. Read the plan at `workflowRoot` + `change.path` to confirm the source,
candidate and destination. Treat `completionHeads` as a cross-check only.

| Observation | Next step |
|---|---|
| All tasks checked, phase `do` | Check `Final Verify:` and complete the configured review. |
| `recoveryAction: complete-archive` | Recover pending managed history first, inspect `to doctor`, then run `to done tune-cache --verified` to finish the interrupted move. |
| `recoveryAction: reconcile-delivery` | Check the archive commit, receiving tree and requested destination. Resume only the first missing authorized step. |

For abandoned or bypassed history use `homonto workflow snapshot --json`.
These records are excluded from `--delivery`.

`completed` describes the archive. `verifyResult: asserted` records the caller's
claim. Local records leave `delivery: unknown` even if a PR has already merged.
After a lost creation response, check the known PR number or search all states
and compare repository IDs, refs and the pinned delivery commit before retrying.
If the requested endpoint is already satisfied, report what you observed.

## Growing out of to

Keep using `to` as the project grows. If a change requires onto's formal
record, the coordinator asks for a scope decision. For an eligible active
change without registered worktree bindings, you can convert explicitly:

```console
$ to promote tune-cache --yes
```

The whole to workspace is preserved under the new onto change's
`.workflow/snapshots/`, and a fresh proposal-only onto change starts at
`open`. `onto demote` converts back.

## Emergency bypass

Only when you ask, via `/to-bypass`:

```sh
to bypass tune-cache --to done --reason "released manually during outage"
```

`done` and `archive` record `verified: false`; every use is logged in
`.to/bypass.json`.
