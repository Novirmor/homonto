# The no engine

`no` is the smallest engine: an implementer, reviewer, optional skeptic and a
coordination contract. No binary, no phases, no lifecycle records. The model
chooses how to break down and verify the work.

Use it when you want an implement-and-review loop without a task directory
under `docs/`. Choose `to` for a plan you can resume from disk, or `onto`
when you need formal verification records. See [workflows](workflows.md).

## Install

```toml
[engines.no]
source = "builtin:no"
scope  = "project"

[subagents.no-implementer.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.no-reviewer.opencode]
model = "anthropic/claude-opus-5-5"
```

This installs the `no` and shared `homonto` skills, the `/no` command, and four agents.
Without separate role models, `no-explorer` inherits the implementer's model
and variant, and `no-skeptic` inherits the reviewer's. It does
**not** install the `homonto` coordinator; `/no` runs in your current agent.
Install `onto`, `to`, or `h` alongside to get the coordinator as well.

By default, `no-implementer` implements and `no-reviewer` reviews one task at
a time: its diff, immediate consumers and evidence. Final skeptic passes are
off unless configured or explicitly required, and with them off nothing reviews
the integrated change. For a change with several tasks, ask for an independent
review or set `final_skeptic = "auto"`. A shared
`[workflow].final_skeptic` still applies. To enable one pass specifically
for `no`, add:

```toml
[workflow.final_skeptic_by_engine]
no = "one"
```

Check the effective setting with `homonto final-skeptic no`.

## Use

Give `/no` the behavior you want and where to stop. For example:

```text
/no Fix the crash on an empty search. An empty query should show all visible notes in their original order. Add a regression test. Use this checkout and stop at a local commit.
```

Here the checkout and delivery choices are already clear. The regression
test should check visibility and ordering as well as the absence of a crash.
With a clean checkout the parent can go straight to `no-implementer`, check
the result, and dispatch `no-reviewer`. No plan or approval step is needed.
The parent can reuse the implementer's test result if the candidate, inputs
and coverage still match. If review leads to a fix, it rechecks the affected
behavior and repeats required final reviews on the corrected candidate.

Expect a short report: what changed, which checks and reviews ran, any gaps,
and the commit reached. If a check fails, the parent continues the repair or
explains the blocker. A local commit is the endpoint here; no push is needed.

For a ticket, use `/h-resolve-ticket acme/cli#88` and choose `no`. The parent
uses the ticket brief and acceptance criteria directly. The [h workflow](h-workflow.md)
determines the delivery target. If a session ends after the commit but before
a requested PR, the parent checks what reached the remote before retrying.

## The flow

```text
 request ─▶ inspect checkouts & dirty work ─▶ (ask once: existing checkout or worktree?)
         ─▶ implementer (one per repository) ─▶ parent reviews evidence, commits
         ─▶ no-reviewer on each repository's candidate ─▶ combined review / integration checks
         ─▶ final skeptics if required ─▶ deliver to the requested endpoint
```

1. **Scope.** The parent reads the request, the declared roots, and every
   affected checkout. Dirty paths are shown; you choose preserve, isolate, or a
   specific cleanup once.
2. **Isolation.** For a new task, you choose once between working in the
   existing checkouts and creating worktrees (per-repository exceptions
   allowed). A choice in the request or resumed task already answers this.
3. **Implement.** `no-implementer` gets one writable repository, its absolute
   checkout, the base, the task, and the verification to run. It returns edits
   and evidence; the parent commits. Independent repositories run in
   parallel; one writer per checkout.
4. **Review.** `no-reviewer` reviews each repository's candidate (no writers
   active there), then the parent reviews cross-repository interfaces.
5. **Integration checks.** Configured `[integration.*]` checks run when their
   repositories changed; a configured failure can't be replaced by an ad-hoc
   check.
6. **Skeptic review.** Apply the [final skeptic policy](configuration.md#workflow-records--workflow)
   and record the outcome in session evidence and handoff. `off` skips only
   `no-skeptic`, not verification or `no-reviewer`.
7. **Deliver.** Stop at your endpoint: a commit, a pushed branch, a PR
   (publication needs the caller's authority, e.g. `h-resolve-ticket`).

## Shared task bookkeeping (schema 2)

With `schema_version = 2` and declared `[repos]`, the parent records the task
even for a single repository. This preserves checkout identities across restarts:

```sh
homonto workspace task create rename-flag --engine no --repo cli --repo docs --isolation worktree
homonto workspace task inspect rename-flag          # when resuming
homonto workspace task check rename-flag --writers-paused
homonto workspace task cleanup rename-flag --yes     # after integration
```

Data lives under `.homonto/workspace-tasks/rename-flag/`. See
[workspaces](workspaces.md#workspace-tasks).

Without schema 2 and declared repositories, the parent uses only the session
and handoff. In either case, missing verification evidence requires a fresh
check. A checkout record alone cannot prove that tests passed.

## Resume at the missing step

| Where the session stopped | What happens next |
|---|---|
| Edits exist but review is missing | Match the diff to the assignment, verify it and request review. |
| One integration check failed | Inspect `pending_checks` and `results`, fix the cause and rerun affected checks. |
| Local commit is verified and reviewed | Confirm the requested local endpoint or continue authorized delivery. |
| PR publication was interrupted | Check the remote ref and matching PRs before retrying. |

For `h` tickets, the same review and checks carry into delivery if the candidate,
inputs and coverage still match. If integration changes the tree, reverify it
and repeat required reviews.

## What no never does

- invoke `onto` or `to`, or create their records;
- stash, reset, or commit your work as setup;
- continue past a configured check failure;
- publish without the caller's authority.

## The agents

| Agent | Can | Cannot |
|---|---|---|
| `no-implementer` | Edit files, run trusted shell (builds, tests, scripts) in its assigned repository | Push, `gh` publishing, run `onto`/`to`/`homonto`, delegate, ask you |
| `no-reviewer` | Read files and the web | Edit, run shell, delegate, ask you |
| `no-skeptic` | Challenge final claims and evidence | Edit, run shell, delegate, ask you |
