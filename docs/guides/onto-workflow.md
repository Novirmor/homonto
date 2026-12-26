# The `onto` engine: a change others can audit

Use `onto` when someone who wasn't there must be able to see what was
proposed, why, how it was tested and how it was merged. A change moves through
five phases, and the `onto` binary refuses to advance until the required
documents and decisions exist. For everyday work, [`to`](to-workflow.md) keeps
a lighter record. [Compare the engines](workflows.md)

`onto` has two parts:

| | Does | Doesn't |
|---|---|---|
| **Agents** | Ask, design, write code, review and verify | Edit the state file by hand |
| **`onto` binary** | Tracks the phase, checks that records exist, merges specs, archives | Judge quality or run your tests |

The binary catches forgotten steps. Whether the evidence is *true* is up to
the reviewers and skeptics, and to you.

## Install

Install the [`homonto` and `onto` binaries](installation.md#choose-what-to-install)
from the same release. If the project has no `homonto.toml`, run `homonto init`
to create it and keep `.homonto/` out of Git. Add this to `homonto.toml`:

```toml
[engines.onto]
source = "builtin:onto"
scope  = "project"

[subagents.homonto.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.onto-explorer.opencode]
model = "anthropic/claude-haiku-5-5"
[subagents.onto-implementer.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.onto-reviewer.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.onto-skeptic.opencode]
model = "anthropic/claude-opus-5-5"
```

For OpenCode, use model IDs your provider offers. For Claude Code alone,
put `harnesses = ["claude"]` **before the first table** and omit the
`[subagents.*.opencode]` blocks to inherit the session model.

```sh
homonto plan
homonto apply
onto init        # creates docs/{changes,specs,adr,guides}
```

## Your first request

Type this in your assistant, not in the terminal:

```text
/onto Add a command that searches notes by text
```

The coordinator runs the phases in order and writes the documents. It asks you
when a decision is yours. To stop earlier, name the endpoint: "stop after the
design", for example.

## The flow

```text
open ────▶ design ────▶ build ────▶ verify ────▶ close ────▶ archived ────▶ done
why        how          code        prove it     merge       integration    receipt
                                                 the specs   pending        recorded
```

| Phase | What you get | Required before moving on |
|---|---|---|
| open | `proposal.md` | A recorded proposal review |
| design | `design.md`, `tasks.md`, spec changes | A chosen approach, an isolation choice, finished dependencies |
| build | `plan.md` and the code | Every box in `tasks.md` ticked |
| verify | `verification.md` | One passing `Result:` line, `verify-result pass`, a clean source tree |
| close | Merged specs, numbered ADRs, updated guides | A checked close plan, then a receipt for the merge or PR |

Requirements add up: leaving verify still needs the proposal, design, tasks
and plan. At any point, `onto gate <change>` lists what blocks the next phase.
`onto` marks advisory items as non-blocking.

To end a change without finishing it, run `onto abandon <change>`.

## Phase by phase

This example follows `add-search` in a Go project. The coordinator runs these
commands for you. To follow along by hand, commit the setup first and start
on `main` with a clean checkout.

### open: what and why

The coordinator clarifies the request, checks whether it should be split into
several changes, and creates the workspace:

```console
$ onto new add-search
created change "add-search" at …/docs/changes/add-search
$ onto set base-ref add-search "$(git rev-parse HEAD)"
$ onto set base-branch add-search main
```

The base commit is what later measurements compare against. The base branch is
where the change will land. With
[`schema_version = 2`](workspaces.md#start-a-change-across-repositories),
`onto new` records both.

It writes `proposal.md`:

```markdown
# Proposal: add search

## Why
Users cannot find notes once they have more than a screenful.

## Scope
Add a `notes search <query>` command that lists notes containing the query.

## Out of scope
Ranking, fuzzy matching, an index.
```

It then checks the proposal against your request and the code, and records that
review. Without the record, the binary stays in `open`:

```console
$ onto set proposal-approved add-search "proposal matches the request; scope excludes ranking"
$ onto advance add-search
add-search: open → design
```

### design: how it will work

Nobody writes implementation code yet. The coordinator studies the codebase,
compares two or three approaches, picks one and writes the following.

**`design.md`** describes the approach and the rejected alternatives:

```markdown
# Design: add search

Status: Confirmed

## Approach
Linear scan over loaded notes with `strings.Contains`.

## Alternatives
- Inverted index — rejected: <1k notes, adds persistence.
```

**Delta specs** say how the change alters the project's requirements. There is
one file per capability, `specs/<capability>.md`. Each requirement has a
SHALL or MUST line and testable scenarios with stable IDs:

```markdown
# Delta Spec: search (add-search)

## ADDED Requirements

### Requirement: Search notes by substring

Requirement-ID: REQ-add-search-1

The CLI SHALL list notes whose body contains the query.

#### Scenario: match found

Scenario-ID: SC-add-search-match

- **GIVEN** a note containing "milk"
- **WHEN** the user runs `notes search milk`
- **THEN** that note is listed
```

Sections are `ADDED`, `MODIFIED`, `REMOVED`, and `RENAMED Requirements`.

**ADR drafts** record decisions worth keeping. They have no number yet and say
`Status: Proposed`.

**`tasks.md`** is the checklist. Each task has a plan ID and a trace ID:

```markdown
- [ ] 1.1 Add search function with unit test [trace #1]
- [ ] 1.2 Wire `notes search` subcommand [trace #2]
```

Then the coordinator records the approach and the isolation choice:

```console
$ onto set approach-confirmed add-search "linear scan chosen over index: <1k notes"
$ onto set isolation add-search branch          # or: worktree
$ git switch -c onto/add-search
$ onto advance add-search
add-search: design → build
```

### build: one task, one commit

`plan.md` gives each task its detail under a matching heading:

```markdown
## Task 1.1 — Add search function with unit test
- Files: `search.go`, `search_test.go`
- Do: `search(notes, q)` returns notes containing q
- Verify: `go test ./...` — ok
```

Each task goes through the [task loop](engine-rules.md#the-task-loop):
implement, check, review, repair. The coordinator ticks the box **in the
same commit** as the code, so you resume at the first unchecked box.

- Newly discovered work goes into `tasks.md` and `plan.md` before anyone codes
  it.
- A failing check gets a root cause, not repeated retries.
- Work happens on the branch or worktree chosen in the design phase.
- `onto set build-mode <change> direct|subagent` records who edits: the
  coordinator or an implementer. Both get the same review.

The binary refuses to leave the phase with open tasks:

```console
$ onto advance add-search
error: onto advance: cannot leave build: tasks.md has unchecked items
```

Once both tasks are checked off and committed, advance to verification:

```console
$ onto advance add-search
add-search: build → verify
```

### verify: try to prove it wrong

1. **Measure the change.** `onto scale` reports how large the committed diff
   is. Security-sensitive code (secrets, downloads, deletion, permissions) gets
   a close look at any size.

   ```console
   $ onto scale add-search
   add-search: 2 non-test file(s), 37 changed line(s) (10 in tests) → verify-scale full
   ```

2. **Check each scenario** with fresh command output. If the spec promises
   something for all inputs, test one near a likely limit. A counterexample
   inside the promised range fails verification, even when the test suite
   passes.
3. **Run the regression suite.** Capture its output outside the checkout.
   Committing a new `test.out` after recording a pass would invalidate it.

   ```sh
   test_output=$(mktemp)
   go test ./... >"$test_output" 2>&1
   test_exit=$?
   cat "$test_output"
   ```

   If `test_exit` is nonzero, fix the failure and rerun the checks before
   recording a pass. Keep this shell open for the evidence step below.

4. **Send in the skeptics.** There are
   [two by default](configuration.md#workflow-records--workflow), working
   independently. One tries to refute the evidence for each scenario
   (*conformance*); the other attacks what the scenarios miss (*robustness*).
   They can't run commands, so they ask the coordinator for the checks they
   need. [`onto evidence pack`](onto-reference.md#onto-evidence-pack-change)
   prepares the shared draft they work from, and `onto evidence preflight`
   checks it.
5. **Handle each finding:** repair it as a new task back in build, gather more
   evidence, or dismiss it with a reason.
6. **Write `verification.md`** with exactly one `Result:` line:

```markdown
# Verification: add-search

Result: pass

## SC-add-search-match
`go test ./...` → exit 0, `ok example.com/notes 0.004s`

## Skeptics
- conformance: no findings
- robustness: empty query lists every note — accepted, documented
```

7. **Record the evidence and the result.** The binary stores hashes and never
   runs the command:

```console
$ onto evidence record add-search --task 1 --scenario SC-add-search-match \
    --exec go --cmd-hash "$(printf 'go test ./...' | sha256sum | cut -d' ' -f1)" \
    --exit "$test_exit" --output "$test_output"
recorded SC-add-search-match <- task 1, go, exit 0, commit 10346c35645a
$ rm "$test_output"
$ onto set verify-result add-search pass
$ git add docs/changes/add-search && git commit -m "verify add-search"
$ onto advance add-search
add-search: verify → close
```

Commit first: `onto` enters close only from a clean source tree.

After three failed rounds, `onto doctor` reports that the change needs a
person's decision.

### close: merge the specs, archive, integrate

`onto gate` shows the decisions that remain:

```console
$ onto gate add-search
[Guides] How is the guides obligation resolved?
    updated — The affected guides were written/updated
    waived:<reason> — Waived with a recorded reason
  → onto set guides add-search <value>
[Integration] How should the branch be integrated at close?
  * merge — Merge the branch into its base branch
    pr — Open a pull request and leave the branch for review
  → onto set integration add-search <value>
[Close plan] Has the close plan been validated against the verified workspace? merge-deltas and close refuse without this.
  → onto set close-confirmed add-search "<evidence>"
[Specs merged] Have the change's spec deltas been merged into the living specs?
  → onto merge-deltas add-search
```

Record them, merge the spec changes and archive:

```console
$ onto set guides add-search updated
$ onto set integration add-search merge
$ onto set close-confirmed add-search "deltas lint clean; ADR 0007 numbered; merge into main"
$ onto merge-deltas add-search
  merged search → docs/specs/search.md
add-search: 1 delta spec(s) merged; marked close.merged
$ git add -A && git commit -m "close add-search"
$ onto close add-search
add-search: archived to docs/changes/archive/2026-10-27-add-search; integration pending
$ git add -A && git commit -m "archive add-search"
```

During close, ADR drafts are also numbered and moved to `docs/adr/`. Once the
change is archived, integrate the branch and record the receipt:

```console
$ git switch main && git merge --no-ff onto/add-search
$ onto complete-integration add-search --receipt merge:$(git rev-parse HEAD)
add-search: integration complete for repository config (merge:b7e101e…)
$ git add -A && git commit -m "record add-search integration"
```

| Receipt | Proves |
|---|---|
| `merge:<sha>` | A two-parent merge that contains the verified commit |
| `pr:<url>` | A PR was opened. The binary takes your word for it. |
| `unchanged:<sha>` | There was nothing to integrate |

The change is `done` once every repository has a receipt.

## Resume a change

Type `/onto` in a new session and the coordinator picks up the active change.
To look at it yourself:

| Question | Answer |
|---|---|
| Which phase is it in? | `onto state <c> --json`. `derived_phase` comes from the files, and `phase_mismatch` flags a stale record. |
| What's next? | `onto next <c>`: the suggested step and the first blocker |
| Where did I stop? | `onto handoff <c>`: phase, open decisions and excerpts |
| What's blocking? | `onto gate <c>` |
| Was it decided or assumed? | evidence tokens and `notes.md` |
| Did it pass? | `verification.md`, `onto trace <c>`, `.onto/evidence.json` |
| Is the workspace healthy? | `onto doctor` |

`onto handoff <c> --write` persists a metadata-only pack under
`.onto/handoff/` (no prose, so pasted secrets can't leak into it).

## Recorded decisions

`onto set` stores each decision:

| Decision | Command | Meaning |
|---|---|---|
| `proposal-approved` | `onto set proposal-approved <c> "<basis>"` | The proposal was reviewed against the request. |
| `approach-confirmed` | `onto set approach-confirmed <c> "<basis>"` | An approach was chosen and why. |
| `isolation` | `onto set isolation <c> branch\|worktree` | How build work is isolated. |
| `verify-result` | `onto set verify-result <c> pass\|fail` | Overall verification outcome; `pass` captures source HEADs. |
| `guides` | `onto set guides <c> updated\|waived:<reason>` | User docs kept current. |
| `integration` | `onto set integration <c> merge\|pr` | How the branch lands. |
| `close-confirmed` | `onto set close-confirmed <c> "<basis>"` | The close plan was validated. |

The records are committed, so `git log` on the change folder shows who
recorded each decision and when.

## Changes without delta specs

A documentation-only change, for example, has no requirements to alter. Declare
each scenario once, on its own line, in `tasks.md` or `verification.md`:

```markdown
Scenario-ID: SC-fix-empty-query
```

## Uncommitted files

`onto dirt <change>` classifies every uncommitted path:

```console
$ onto dirt add-search
?? docs/changes/add-search/design.md (own)
?? docs/changes/add-search/tasks.md (own)
 M docs/changes/other-change/proposal.md (change)
 M src/cache.go (source)
3 uncommitted path(s), 2 blocking close
```

| Class | What | Blocks this change's close |
|---|---|---|
| `own` | this change's records | yes, until you commit them |
| `change` | another change's records or the archive | no |
| `source` | any other path in the selected checkout | yes, until resolved |

Another change's records don't block yours, so you can keep two changes open at
once. For source files the coordinator works out whose edits they are, and
asks you if it can't tell.

## Dependencies between changes

```console
$ onto set deps add-search --dep storage-v2
$ onto graph
$ onto graph --check     # non-zero on a cycle
```

Build entry requires dependencies complete and no cycle; close requires every
dependency integrated. `supersedes` and `deviates-from` record other
relationships, shown in `onto graph`.

## Several repositories

`onto new add-search --repo api --repo web` selects source repositories. With
schema 2, each selected repository gets frozen base and target anchors,
optional registered worktrees, and its own integration receipt. See
[workspaces](workspaces.md).

## The agents

| Agent | Used in | How many at once |
|---|---|---|
| `onto-explorer` | open, design, triage | one per independent question |
| `onto-implementer` | build, repairs | one per checkout; parallel across repositories or worktrees |
| `onto-reviewer` | build, including the last task | one per task by default |
| `onto-skeptic` | verify | configurable; two by default |

## Emergency bypass

`/onto-bypass` skips the checks. Agents use it only when you ask:

```sh
onto bypass add-search --to close --reason "hotfix shipped manually; record catch-up"
```

It skips transition, evidence, dependency, merge, and worktree checks, and
appends an audit record to `.onto/bypass.json`. `--to archive` archives
without merging specs or ADRs; it is not a successful close.

## Upgrade an old "light" change

Earlier releases had a shorter `light` variant of `onto`. If `onto next <change>`
reports `workflow-upgrade`, the change still carries its settings. To upgrade one change:

```console
$ onto migrate-light fix-empty-query
$ onto next fix-empty-query
```

`onto set workflow fix-empty-query full` performs the same upgrade. To preview
and then upgrade all active changes in the workspace:

```console
$ onto migrate-light --all --dry-run
$ onto migrate-light --all
```

The migration keeps existing artifacts, source work and repository bindings.
A `light` change returns to design. Review the proposal, write the design and
plan, and verify again. A `full` change that only used the light verification
scale keeps its design and build but needs fresh verification and close
decisions. If it was at close, it returns to verify.

Completed archives and abandoned changes stay intact. If an old close was
interrupted after moving the directory, `onto close` reports the paths to
restore before upgrading. Never overwrite another change.

For all commands and checks, see the [`onto` reference](onto-reference.md).
