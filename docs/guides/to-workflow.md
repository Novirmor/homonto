# The `to` engine: a plan you can resume

Use `to` for everyday development. Each change gets one file, `plan.md`, that
holds the goal, the tasks, the decisions and the final test results. You can
close the session, come back next week and continue from the first unchecked
task. [Compare the engines](workflows.md)

`to` has two parts. The **agents** plan, write and review the code. The
**`to` binary** tracks the phase and archives finished work.

## Install

Install the [`homonto` and `to` binaries](installation.md#homonto-and-to) from
the same release. If the project has no `homonto.toml`, run `homonto init`
to create it and the Git ignore rules. Add this to `homonto.toml`:

```toml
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

For OpenCode, use model IDs your provider offers. For Claude Code alone,
put `harnesses = ["claude"]` **before the first table** and omit the
`[subagents.*.opencode]` blocks to inherit the session model.

```sh
homonto plan
homonto apply
to init          # creates docs/tasks/ and docs/tasks/archive/
```

## Your first request

Type this in your assistant, not in the terminal:

```text
/to cap the note cache at 100 entries
```

The coordinator runs all three phases. To stop earlier, say so: "plan only",
for example.

## The flow

```text
plan ──────▶ do ──────▶ done (archived)
write        implement  verify the whole change,
plan.md      and review then deliver
             each task
```

| Phase | Command to run it | It ends when |
|---|---|---|
| plan | `/to-plan` | `plan.md` is written |
| do | `/to-do` | Every task is implemented, reviewed, committed and ticked |
| done | `/to-done` | The final check passes, the record is archived and the result delivered |

You can abandon a change in any phase with `to abandon`. It's archived too.

## The plan contract

`docs/tasks/<name>/plan.md` is the only document `to` keeps for a change. The
agents write it, and you can edit it.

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

- **Tasks are outcomes.** Code and its tests belong to the same task. Each one
  has `Files:`, `Change:` and `Verify:`, the exact command and its passing
  result. In a change across repositories, tasks also name `Repo:` and an
  absolute `Cwd:`.
- **The list grows during `do`.** The coordinator adds newly discovered work before
  `Final Verify:`, marked `(discovered <date>)`, before anyone codes it.
- **Unneeded tasks stay visible.** They become `- [x] SUPERSEDED: <reason>`.
- **`## Notes`** holds decisions and declined review findings.
- **`## Verification`** holds the result of `Final Verify:`, any coverage gaps,
  the skeptic's verdict and the verified commit and tree IDs.

The `to-plan` skill includes more examples in `references/task-examples.md`.

## Phase by phase

The examples show the commands the coordinator runs for you.

### plan

The coordinator reads the code, sends `to-explorer` to answer larger
questions, and writes the plan:

```console
$ to new tune-cache
created change "tune-cache" at docs/tasks/tune-cache
  docs/tasks/tune-cache/to-state.yaml
  docs/tasks/tune-cache/plan.md
$ to phase tune-cache
change "tune-cache" advanced plan → do
```

If the plan starts to need design documents or dependencies on other changes,
the coordinator suggests [`onto`](onto-workflow.md).

### do

Each unchecked task goes through the [task loop](engine-rules.md#the-task-loop):
`to-implementer` edits and runs `Verify:`, the coordinator checks the result,
and `to-reviewer` reviews it. The coordinator then commits the code together
with the ticked box, so you resume at the first unchecked box.

### done

1. The coordinator runs `Final Verify:` on the finished change.
2. `to-skeptic` tries to refute the result. The default is one pass;
   [change it with `final_skeptic`](configuration.md#workflow-records--workflow).
3. A defect becomes a new task and the work returns to `do`. After the repair,
   verification and the skeptic pass run again.
4. The coordinator records the results in `plan.md` and archives the change:

```console
$ to done tune-cache --verified --evidence "go test ./... && go vet ./... ok; to-skeptic: no blocking findings"
change "tune-cache" done, archived at docs/tasks/archive/2026-10-27-tune-cache
delivery unknown; check the requested endpoint (to status --delivery)
```

5. It completes the merge or PR you authorized.

Archived doesn't mean merged. If the session ends between steps 4 and 5, the
next `/to` detects the unfinished delivery and picks it up.

`--verified` records the coordinator's claim. The binary
[checks that the record is complete](to-reference.md#to-done) but doesn't run
your tests.

## Several repositories

```console
$ to new release-2 --repo api --repo web --dir /work/control
```

There is still one plan; its tasks name the repository they change. Every
selected repository must be clean before `to done`. In a config without
`schema_version = 2` and without `--repo`, `to done` records the current commit
if there is one and skips that check.

[Workspaces](workspaces.md) covers base branches and worktrees.

## Recovering

To continue a change, type `/to` in a new session. To look at it yourself:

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

`to handoff` prints the start of the plan, each unchecked task, `Final Verify:`
and excerpts of the notes and verification.

### If `to done` or delivery was interrupted

Look for the task among active and archived changes. Run both commands from
the directory containing `homonto.toml`:

```sh
to status --delivery --json
homonto workflow handoff --workflow to --change tune-cache --identity "$ID" --json
```

Set `ID` to the `identity` of the original task, because a name can be
reused. Read the plan at `workflowRoot` + `change.path` to confirm the source,
commit and destination. Use `completionHeads` only as a cross-check.

| Observation | Next step |
|---|---|
| All tasks checked, phase `do` | Check `Final Verify:` and complete the configured review. |
| `recoveryAction: complete-archive` | Recover pending managed history first, inspect `to doctor`, then run `to done tune-cache --verified` to finish the interrupted move. |
| `recoveryAction: reconcile-delivery` | Check the archive commit, receiving tree and requested destination. Resume only the first missing authorized step. |

How to read the output:

- `completed` means archived. `verifyResult: asserted` means the caller claimed
  that verification passed.
- `delivery: unknown` is normal. Local records can't tell whether a PR merged.
- Before creating a PR again, search open, closed and merged PRs for the same
  repository, branches and commit. The first attempt may have succeeded.
- `--delivery` leaves out abandoned and bypassed changes. Find those with
  `homonto workflow snapshot --json`.

## Move a change to `onto`

If a change turns out to need a formal record, convert it:

```console
$ to promote tune-cache --yes
```

A new `onto` change opens with a proposal to fill in. The original `to` folder
is kept under its `.workflow/snapshots/`. This works for active changes without
registered worktrees. `onto demote` goes the other way.
[Try it in the tutorial](compare-engines.md#3-move-the-task-to-onto)

## The agents

| Agent | Job | How many at once |
|---|---|---|
| `to-explorer` | Answers questions about the code, with citations | One per question |
| `to-implementer` | Makes one change in one repository | One per checkout |
| `to-reviewer` | Reviews one finished task | One per task by default |
| `to-skeptic` | Tries to refute the finished change | Set by `final_skeptic` |

The coordinator alone edits `plan.md` and commits.

## Emergency bypass

`/to-bypass` skips the checks. Agents use it only when you ask:

```sh
to bypass tune-cache --to done --reason "released manually during outage"
```

`done` and `archive` then record `verified: false`, and `to` logs each use in
`.to/bypass.json`.

## See also

[`to` command reference](to-reference.md) ·
[Why `to` works this way](../to-framework-design.md)
