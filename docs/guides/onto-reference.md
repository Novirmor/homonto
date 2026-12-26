# `onto` command reference

Commands, flags and checks of the `onto` binary. To learn how to work with it,
see [the `onto` engine](onto-workflow.md).

## Conventions

- `--dir <config-root>` (default `.`) selects the directory containing
  `homonto.toml`. Pass the config root even when your shell is in a source
  worktree.
- `<workflow-root>` is `[workflow] root` (default `docs`). Changes live in
  `<workflow-root>/changes/<name>/`, archives in `changes/archive/`.
- Change names are kebab-case; path traversal is rejected; `archive` is
  reserved. Active names are unique across onto and to.
- **Install gate.** `init`, `new`, `set`, `migrate-light` (unless `--dry-run`), `advance`, `bypass`, `close`,
  `abandon`, `merge-deltas`, and `complete-integration` refuse unless `homonto.toml` declares `[engines.onto]` and
  `homonto apply` has materialized `.homonto/catalog/skills/onto`. `demote`
  also accepts an applied `[engines.to]`.
- Read-only commands need no install but still read `homonto.toml` for the
  records root and source scope.
- `next --json`, `gate --json` and `state --json` write their results to stdout. Exit `0`
  means the query succeeded. `advance` exits non-zero on a refused transition.
- Managed records (`workflow.git = "managed"`): each mutation checkpoints its
  own record changes. If a checkpoint fails after the state write, the command
  exits non-zero; run `homonto workspace recover`, then inspect state before
  retrying.

## Command summary

| Command | Writes | Purpose |
|---|---|---|
| `onto init` | yes | Create `changes/`, `specs/`, `adr/`, `guides/` (never overwrites). |
| `onto new <c>` | yes | Create a change at phase `open`. |
| `onto migrate-light <c>` or `onto migrate-light --all` | unless `--dry-run` | Upgrade retired light work to full onto. |
| `onto set <field> <c> …` | yes | Record a decision or evidence token. |
| `onto advance <c>` | yes | Move one phase forward if every gate passes. |
| `onto merge-deltas <c>` | yes | Merge delta specs into living specs. |
| `onto close <c>` | yes | Archive a change in phase `close`. |
| `onto complete-integration <c>` | yes | Record a merge, PR, or no-op receipt. |
| `onto abandon <c>` | yes | Unsuccessful terminal state. |
| `onto bypass <c>` | yes | User-requested emergency skip, audited. |
| `onto demote <c>` | yes | Convert into a `to` change. |
| `onto evidence record <c>` | yes | Append a structured verification claim. |
| `onto evidence pack <c>` | no | Print a pending Markdown draft for independent review. |
| `onto evidence preflight <c>` | no | Locate a shared pending draft and print bounded read ranges. |
| `onto status` | no | Derived phase of each active change. |
| `onto state <c>` | no | Full state. |
| `onto next <c>` | no | Suggested skill and step for active work, with the first blocking gate. |
| `onto gate <c>` | no | Blockers, decisions and warnings for the recorded phase. |
| `onto scale <c>` | `--set` only | Measure the committed diff for verification. |
| `onto dirt [c]` | no | Classify uncommitted paths. |
| `onto graph` | no | Dependency graph. |
| `onto trace [c]` | no | Requirements → scenarios → tasks → evidence. |
| `onto handoff <c>` | `--write` only | Recovery pack. |
| `onto doctor` | no | Workspace health. |
| `onto cleanup list\|preview\|apply` | `apply` only | Archive abandoned records and remove clean worktrees (branches kept) and scratch of terminal changes. |
| `onto version` | no | Release version. |

## `onto init`

```console
$ onto init
created docs/changes
created docs/specs
created docs/adr
created docs/guides
```

Idempotent: existing paths are reported as skipped.

## `onto new <change>`

```text
onto new <change> [--workflow full] [--repo <alias>]... [--base <alias>=<branch>]...
```

Creates `<workflow-root>/changes/<change>/` with `onto-state.yaml` (phase
`open`) and an empty `proposal.md`. Refuses an
existing name.

| Flag | Notes |
|---|---|
| `--workflow` | `full` (default and only value). |
| `--repo` | Repeatable `[repos]` alias. Schema 2: required, and the list is the complete source set. Schema 0/1: optional extra siblings beside the implicit config repository. |
| `--base` | Schema 2 only, repeatable, once per selected alias: integrate into this existing **local** branch, anchored at its current tip. Default: each source's current branch and HEAD. The dirty checkout is not switched. |

```console
$ onto new add-search --repo api --repo web --base api=main --base web=develop --dir /work/control
```

Anchors are frozen at creation; later worktree creation must match them.

## `onto migrate-light <change>` or `onto migrate-light --all`

Use `--dry-run` with either form to list affected changes and their target
phases without writing. `--all` scans the configured changes directory in name
order, excluding `archive/`. It skips terminal records and changes already
using full verification. The command checks the selection before saving any
state. If a record is malformed, fix it or select one valid change by name.
Writes are atomic per change. After an interrupted run, repeat the command.

Only `onto-state.yaml` (schema 3) is rewritten. `workflow: light` returns to
design and requires a fresh proposal review. A full workflow with
`verify.scale: light` keeps its design and build. Both reset verification
and close evidence. Run `onto next <change>` to resume.

## `onto advance <change>`

Attempts one transition and writes nothing unless every check passes, in
this order:

1. Install gate, valid name.
2. State loads; change not abandoned.
3. The current phase has a next phase.
4. **Required artifacts** (cumulative):

   | Leaving | full |
   |---|---|
   | open | `proposal.md` |
   | design | + `design.md`, `tasks.md` |
   | build | + `plan.md` |
   | verify | + `verification.md` |

5. **Leaving build:** no `- [ ]` left in `tasks.md`.
6. **Evidence tokens:**
   - leaving open: `proposal_approved` non-empty;
   - entering build: `isolation` set; `approach_confirmed` non-empty;
     every dependency complete; no dependency cycle;
   - leaving verify: `verify.result == pass`, exactly one canonical passing
     `Result:` line in `verification.md`, and no stale recorded verification heads.
7. **Entering close:** the selected source checkouts are clean and readable
   (see [cleanliness](#source-cleanliness)). Other transitions only warn
   about dirt.

```console
$ onto advance add-search
error: onto advance: cannot leave open: proposal review not recorded (review the proposal, then run `onto set proposal-approved add-search "<evidence>"`)
$ onto advance fix-crash
error: onto advance: cannot enter build: missing isolation (set branch or worktree)
```

A full change upgraded from an older onto that lacks a now-required review
token refuses its next advance until that review is recorded.

## `onto set <field> <change> [value]`

| Field | Values | Gate / meaning |
|---|---|---|
| `proposal-approved <c> "<evidence>"` | text | Leave open. |
| `approach-confirmed <c> "<evidence>"` | text | Enter build. |
| `isolation <c> <v>` | `branch`, `worktree` | Enter build. |
| `build-mode <c> <v>` | `direct`, `subagent` | Who edits during build. |
| `tdd-mode <c> <v>` | `tdd`, `direct` | Whether build writes the failing test first. |
| `build-pause <c> <v>` | `plan-ready`, `clear` | Record an explicitly requested pause after planning. |
| `verify-result <c> <v>` | `pending`, `pass`, `fail` | Leave verify, close. `pass` captures selected source HEADs; `fail` increments the round counter. |
| `verify-scale <c> <v>` | `full` | Verification level. |
| `guides <c> <v>` | `pending`, `updated`, `waived:<reason>` | Close. |
| `integration <c> <v>` | `merge`, `pr` | Close. |
| `close-confirmed <c> "<evidence>"` | text | `merge-deltas` and close (all workflows). |
| `close-merged <c>` | — | Compatibility alias that delegates to `merge-deltas`. |
| `base-ref <c> <ref> [--repo a]` | commit | Diff anchor for `scale`. Schema 2: validates the frozen per-repo anchor; can't rebase it. |
| `base-branch <c> <branch> [--repo a]` | branch | Integration target. Schema 2: validates the frozen target. |
| `deps <c> --dep <name>…` | change names | Must be complete before build/close. |
| `supersedes <c> --change <name>…` | change names | Shown in `onto graph`. |
| `deviates-from <c> --from <name>…` | names | Shown in `onto graph`. |
| `directive <c> "<text>"` | text | A verbatim pre-authorization from you. |
| `workflow <c> full` | `full` | Same upgrade as `onto migrate-light <c>`. |

## `onto merge-deltas <change>`

Merges `changes/<c>/specs/*.md` into `<workflow-root>/specs/` in a fixed
order (RENAMED → MODIFIED → REMOVED → ADDED), after linting. Transactional:
nothing is written unless every delta merges cleanly. Writes a receipt
(`.onto/merge-receipt.json`) with the delta manifest and living-spec pre/post
images so an interrupted merge resumes, and a changed delta or unexpected
spec fails closed. Refuses until `close-confirmed` is recorded.

The binary refuses a delta with any other section heading, an empty section,
an unpaired RENAMED `FROM:`/`TO:`, or a MODIFIED/REMOVED/RENAMED name that is
not in the living spec exactly, and a merge that would leak a delta heading or
duplicate a requirement name. Headings inside fenced code blocks are body
text. The onto-close lint checklist adds the content rules the binary does not
check: each ADDED/MODIFIED requirement's first normative line contains SHALL
or MUST, and each has ≥1 scenario with WHEN and THEN bullets.

## `onto close <change>`

Archives a change in phase `close`. Checks, in order:

1. Install gate, name, state.
2. Phase is `close`.
3. Every cumulative artifact exists.
4. Close evidence: `verify.result == pass` with one passing `Result:` line;
   `guides` `updated` or `waived:…`; `integration` set; valid base and
   target anchors; `close_confirmed`; `close.merged == true`.
5. The verified source is intact and the merge receipt matches.
6. Every dependency's integration is complete.
7. Any pending integration record from an interrupted attempt is valid.
8. Clean, determinable source scope.
9. No clobber: same-day name reuse gets a numeric suffix.

On success it writes `.onto/integration.json` (one pending entry per source
repository), marks the change archived, and moves it to
`changes/archive/<YYYY-MM-DD>-<c>/`. Rerunning after an interruption repairs
the newest archive.

Close refuses if commits after the recorded verification change source.
Every intervening commit is inspected, not only the net diff; in a combined
records/source checkout, record-only commits (`changes`, `specs`, `adr`,
`guides`) are allowed. Re-verify, or reopen for a real fix.

## `onto complete-integration <change>`

```text
onto complete-integration <change> --receipt <receipt> [--repo <alias>] [--head <sha>]
```

| Receipt | Proves |
|---|---|
| `merge:<sha>` | A real two-parent merge reachable from the recorded base branch, whose first parent descends from the captured base and whose second parent is the verified candidate (or a records-only descendant in a combined checkout). Squash, rebase, and fast-forward merges don't qualify. |
| `unchanged:<sha>` | A proven no-op: the receiving commit descends from the base and is on the target branch, and the source was already contained (or tree-identical) at capture. |
| `pr:<https-url>` | An opened PR. Explicit sources also need `--head <40/64-hex sha>` from the publication tool, checked locally against the candidate. Not verified with the host. |
| `squash-pr:<github-pr-url>` | A merged GitHub.com PR for an explicit source in PR mode, verified using `gh` against the source origin, recorded branch and candidate, and a locally available single-parent merge commit on the receiving branch. Its tree must exactly equal the PR head tree. |

`--repo` is required when several explicit sources are selected (one is
inferred; legacy defaults to the config repository). Repeating the same
receipt is idempotent; replacing it is refused. The change derives `done`
when every repository is complete.

For squash recovery, fetch the merge commit and update the local receiving
branch first. `gh` must be authenticated for the repository. The recorded
receipt includes the merge commit ID; `--head` is not used for this route.

```console
$ onto complete-integration add-search --receipt merge:$(git rev-parse HEAD)
add-search: integration complete for repository config (merge:b7e101e…)
$ onto complete-integration add-search --repo api --receipt pr:https://github.com/acme/api/pull/42 --head 3f2a…
$ onto complete-integration add-search --repo api --receipt squash-pr:https://github.com/acme/api/pull/42
```

## `onto abandon <change>`

Marks the change abandoned, the unsuccessful terminal state. The record stays
in `changes/<change>/` and keeps reserving the name until
[`onto cleanup`](#onto-cleanup) archives it:

```console
$ onto abandon spike-x
spike-x: abandoned (was at phase open)
$ onto new spike-x
error: onto new: change "spike-x" already exists at …/docs/changes/spike-x; resume it, or inspect terminal cleanup with `onto cleanup preview spike-x --dir "…"`
```

After cleanup, the name is free again. An abandoned archive never blocks a new
change of the same name; an archive whose integration is incomplete still does.

## `onto bypass <change> --to <phase|archive> --reason "<reason>"`

User-requested only (the `/onto-bypass` command). Target is `open`, `design`,
`build`, `verify`, `close`, or `archive`. Skips transition, evidence,
dependency, merge, and worktree checks; still requires the install gate, a
valid name and state, and filesystem safety. Appends
`.onto/bypass.json` with timestamp, command, source, target, reason, and
skipped checks. `archive` moves the workspace without merging deltas or ADRs.

## `onto demote <change> [--as <name>] --yes`

Converts an active onto change into a `to` change. The whole workspace is
preserved under `.workflow/snapshots/` of the new change.

- From open/design: the to change starts at `plan`.
- From build/verify: continues at `do` only if every dotted task has a
  matching `## Task N.M` contract with concrete `Owner:`, `Repo:`, absolute
  `Cwd:`, `Files:`, `Do:`, and `Verify:` fields (`Do:` becomes `Change:`;
  `Final Verify:` is carried or taken from the last task). Otherwise restarts
  at `plan` with a stub and no invented detail.
- `DEFERRED TO CLOSE:` tasks transfer unchecked.
- Closed, abandoned, or archived changes are refused, as are changes with
  registered worktree bindings.
- `to promote` back without edits restores the original byte-for-byte.
- Crash recovery is receipt-verified; tampered staging is refused.

## `onto evidence pack <change>`

```text
onto evidence pack <change> [--dir <config-root>] [--diff] [--checks]
```

During verify or close, print a `Result: pending` draft to stdout. The index
lists scenario IDs and declaration locations, then the absolute Cwd, frozen
base and current commit of each selected source. Section headings give the
line ranges for bounded reads. Registered worktrees take precedence. Dirty
source files, missing bases and duplicate scenario IDs block generation.

`--diff` includes committed Git patches with the same workflow exclusions as
`onto scale`. Supply binary contents separately when needed. `--checks` reads
one UTF-8 JSON array from stdin. For example, a test runner can emit:

```json
[{"head":"aabbccddaabbccddaabbccddaabbccddaabbccdd","command":"go test ./search","exit":0,"output":"ok search\n","scenarios":["SC-search"]}]
```

Use the full commit actually tested and the literal command, integer exit and
complete output, including an empty string for silent commands. For multiple
sources include the `repo` alias on every check. Each check runs at that
source root. `scenarios` and `probe` (literal script body) are optional.
The JSON input and each patch are limited to 1 MiB apiece. Literal lines
have a `    |` prefix to isolate them from report markers.

The command checks the supplied commit against HEAD. It cannot authenticate
the supplied results. It never runs tests, writes a report or creates receipts.
Review stdout in fresh scratch before sharing, add scope and analysis, and
finalize the verdict before `onto evidence record`. Do not redirect over an
existing report: the shell would truncate it even if preparation failed.

## `onto evidence preflight <change>`

```text
onto evidence preflight <change> [--dir <config-root>]
```

Before dispatching skeptics, put reviewed, shareable evidence in the active
change's `verification.md`. Keep a single `Result: pending` line. The command
reads that regular file during verify or close and prints its absolute path,
SHA-256 and 1-based inclusive line ranges of at most 8 KiB each. An oversized
line must be split into readable sections. Use the same ranges for every lens.

The check uses the workflow records root, including when it is separate from
the source. It neither grants access nor tests assistant permissions. Confirm
that each worker consumed the evidence. If the records cannot be shared,
supply the permitted evidence inline. Preserve any finalized report.

## `onto evidence record <change>`

```text
onto evidence record <change> --task N --scenario <Scenario-ID> --exec <name>
    --cmd-hash <sha256> --exit <n> [--repo <alias>] [--output <file>] [--artifact <file>]
```

Appends one claim to `.onto/evidence.json`: the command is named and hashed,
the output file hashed and never stored, and the claim is anchored to the
checkout's current commit. **onto never runs the command**; run it yourself
(so your permission rules apply), finalize `verification.md`, then record.

- `--task` is the numeric trace ID from `[trace #N]`.
- `--scenario` must be declared exactly once: in a delta spec, or (when the
  change has no delta files) on its own line in `tasks.md` or
  `verification.md`. Unknown or duplicate IDs are rejected.
- `--artifact` defaults to `verification.md`, whose hash makes a claim stale
  if the report later changes.
- The last claim per (repo, task, scenario) supersedes earlier ones; history
  is kept.

```console
$ onto evidence record add-search --task 1 --scenario SC-add-search-match --exec go \
    --cmd-hash "$(printf 'go test ./...' | sha256sum | cut -d' ' -f1)" --exit 0 --output test.out
recorded SC-add-search-match <- task 1, go, exit 0, commit 10346c35645a
```

## Inspection commands

### `onto status`

```console
$ onto status
add-search: open — skeleton ok
fix-crash: build — skeleton ok
```

Archived changes with pending integration show as
`add-search: close (archived; integration pending)`.

### `onto state <change> [--json]`

The full state. JSON includes `derived_phase` (computed from files) and
`phase_mismatch` when the recorded phase disagrees.

### `onto next <change> [--json]`

Start here when returning to an active change. `phase` is the recorded phase;
`derived_phase` reflects the files. `skill` and `step` identify where to work.
The optional `blocker` and `blocker_detail` describe the first blocking entry
from `gate` for the **recorded** phase. Advisory choices are omitted.

```sh
onto next add-search --json | jq '{phase, derived_phase, skill, step, action, blocker}'
```

| `action` | What to do |
|---|---|
| `upgrade` | Run `onto set workflow <change> full` to resume a retired workflow. |
| `repair` | Resume at the earlier step and preserve the recorded phase. For example, a stale verification at `close` needs verification again. |
| `resolve` | Address the first blocking gate. Use `gate` for the full list and available setters. |
| `review-exit` | Review the current phase's exit checklist before advancing. Prepared files alone do not authorize a transition. |
| `review-close` | Review close and delivery prerequisites. Only `close` performs the full archive preflight. |

`next` checks local records. The coordinator still checks contract contents,
scope and risk. Use `handoff` for excerpts and the workflow snapshot for archives.

### `onto gate <change> [--json]`

For an active change, `gate` checks the same recorded phase as one hop of
`advance`. Inspect `blocking`, not the number of entries. For example:

```sh
onto gate add-search --json | jq '.[]? | select(.blocking)'
```

| `kind` | Meaning |
|---|---|
| `blocker` | Work is missing or invalid. Fix the artifact, checklist, dependency or checkout; there is no setter. |
| `decision` | A recording command is available. `build-mode` and `tdd-mode` guide execution but do not prevent leaving build. |
| `warning` | Informational. Uncommitted paths warn before entering close becomes the next step; at verify, blocking dirt prevents that transition. |

`state --json` exposes the same entries under `pending_gates`. Recovery JSON
keeps only blocking entries; when the first one has no setter, `nextArgv`
points to read-only state inspection. `advance` checks again under lock.
The install check still applies to mutations. At the final `close` phase,
`gate` reports missing artifacts, decisions and receipt problems; only
`onto close` performs the full archive and integration preflight.

Example with two unanswered design decisions:

```console
$ onto gate add-search
[Approach] Has the design approach been selected and its basis recorded?
  → onto set approach-confirmed add-search "<evidence>"
[Isolation] How should this change be isolated for build?
  * branch — A branch off the base ref
    worktree — A separate git worktree (parallel work / dirty tree)
  → onto set isolation add-search <value>
```

### `onto scale <change> [--json] [--set]`

```console
$ onto scale fix-empty-query
fix-empty-query: 1 non-test file(s), 11 changed line(s) (8 in tests) → verify-scale full
$ onto scale fix-empty-query --json
{"files":1,"lines":11,"test_lines":8,"level":"full","recorded":false}
```

Measures the committed diff since `base-ref` (schema 2: sum across the
selected checkouts against their frozen bases). `files` excludes recognized
tests. `lines` includes additions and deletions, including `test_lines`.
Workflow bookkeeping is excluded. `--set` records the workflow's level.

### `onto dirt [change] [--json]`

```console
$ onto dirt fix-crash
?? docs/changes/fix-crash/notes.md (own)
?? docs/changes/other-change/proposal.md (change)
 M main.go (source)
3 uncommitted path(s), 2 blocking close
```

Without a change, reports config-checkout dirt.

### `onto graph [--json] [--check]`

The dependency graph as `{nodes, edges, cycles}`. `--check` exits non-zero
on a cycle.

### `onto trace [change] [--json]`

The typed graph of changes, capabilities, requirements, scenarios, tasks,
commits, and evidence, with `superseded-by` edges between attempts.

### `onto handoff <change> [--json] [--write]`

Identity, claimed and derived phase, dependencies, repositories, commits,
pending gates as argv, artifact digests and excerpts, and a safe next
command. `--write` persists a metadata-only pack (no prose) under
`.onto/handoff/`.

### `onto doctor [--quiet]`

Workspace health; non-zero on any finding: missing layout, malformed state,
phase/artifact mismatch, unresolved dependencies, archived-but-active
changes, `tasks.md`/`plan.md` drift, malformed archives, ≥3 failed verify
rounds while still failing, stale or unknown evidence, duplicate scenario IDs
(with paths and lines), and version skew between `onto` and the homonto that
installed the skills (fix with `homonto update`). `--quiet` prints nothing
and reports only by exit status.

## `onto cleanup`

```text
onto cleanup list    [--json] [--dir <root>]
onto cleanup preview <change> [--identity <id>] [--json] [--dir <root>]
onto cleanup apply   <change> --identity <id> --yes [--json] [--dir <root>]
```

Cleans up after a change that is over: archived with every integration
receipt, or abandoned. It archives an abandoned record still in `changes/` and
removes registered worktrees that are clean and integrated. It keeps branches
and never edits archives. It doesn't need `[engines.onto]` to be installed.
`list` and `preview` write nothing. `apply` needs the exact `--identity` from
`list` or `preview`, and `--yes` confirms without bypassing any check:

```console
$ onto cleanup preview spike-x
onto/spike-x	cleanup-pending	identity=13a7e345	changes/spike-x
  archive: changes/archive/2026-10-27-spike-x
  apply: onto cleanup apply spike-x --identity 13a7e345 --yes
$ onto cleanup apply spike-x --identity 13a7e345 --yes
onto/spike-x	cleanup-complete	identity=13a7e345	changes/archive/2026-10-27-spike-x
```

Statuses, blockers, receipts, and retrying:
[cleaning up finished changes](workflow-cleanup.md).

## Source cleanliness

Entering close and closing audit the change's **recorded** source scope:

- Schema 2: only the selected aliases, using each registered execution
  worktree when present.
- Schema 0/1: the config repository plus selected siblings.

In a checkout that holds both records and source, paths are classified `own`
(blocks), `change` (doesn't), or `source` (blocks). A separate source
checkout has no records carve-out. Missing aliases, invalid bindings, or
unreadable Git state block rather than pass.

## Task and trace IDs

```markdown
- [ ] 1.1 Implement parser [trace #1]          ← tasks.md
## Task 1.1 — Implement parser                  ← plan.md
```

The dotted ID binds `tasks.md` to `plan.md` (doctor checks the match). The
`[trace #N]` ID binds evidence and trace output. Legacy `- [ ] #1 …` lines
still work; `fixes #1` in prose doesn't create a trace task.

## State file

`onto-state.yaml` (schema 3) is written only by the binary:

```yaml
schema_version: 3
change: add-search
id: 7984967a
workflow: full
phase: open
created: "2026-10-27"
```

Sidecars live in the change's `.onto/` directory: `evidence.json`,
`merge-receipt.json`, `integration.json`, `bypass.json`, `handoff/`.
