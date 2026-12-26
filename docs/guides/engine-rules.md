# How engines run a task

`no`, `to` and `onto` share the rules on this page. Read it to learn what to
expect after you type `/to` or `/onto`, or to find out why an agent stopped.
To pick an engine, see [choose an engine](workflows.md).

The agents follow most of these rules because their instructions say so. The
`to` and `onto` binaries enforce only the
[phase checks for their own records](#what-the-binaries-enforce).

## Who does what

```text
              ┌────────────────────────────┐
  you ───────▶│ coordinator (homonto)      │  asks you, records progress,
              │                            │  commits, integrates, publishes
              └─────┬────────────────┬─────┘
                    │                │
         ┌──────────▼─────┐   ┌──────▼─────────────────────────┐
         │ implementer    │   │ explorer · reviewer · skeptic  │
         │ edits code,    │   │ read only                      │
         │ runs checks    │   │                                │
         └────────────────┘   └────────────────────────────────┘
```

| Role | Job |
|---|---|
| **Coordinator** | Splits the work, checks each result against your request, and commits. Only the coordinator asks you questions. |
| **Explorer** | Answers a question about the code, with citations |
| **Implementer** | Makes one assigned change in one repository and runs its checks |
| **Reviewer** | Checks one finished task: the diff, the code that uses it, and the test |
| **Skeptic** | Tries to break the finished change |

With `/no`, the agent you're already using takes the coordinator's place.

Read-only specialists run in parallel. Each checkout gets one
implementer, so two of them can't edit the same files. For exact permissions, see
[agents and permissions](subagents.md#what-the-shipped-agents-may-do).

## The task loop

The coordinator splits the work into tasks, each with an outcome you can
observe. A bug fix and
its regression test make one task. For each task:

1. The implementer makes the change and runs the check.
2. The coordinator compares the diff and the results with your request.
3. The reviewer looks for defects while nobody is editing.
4. If the reviewer finds one, the implementer repairs it, the check runs
   again, and the reviewer looks at the repair.

Dependent work starts only after that. `to` ticks the task off in `plan.md`
and `onto` in `tasks.md`; `no` keeps the result in the session.
([ADR 0112](../adr/0112-review-each-task-outcome.md))

After the last task, the coordinator verifies the whole change and
runs the [final skeptic passes](configuration.md#workflow-records--workflow)
you configured.

If a reviewer is unavailable, the coordinator checks the work itself and records
the gap. If you asked for an independent review, the task stays
incomplete until it gets one.

### After a review finding

The coordinator gives each finding an outcome: repair it, gather more
evidence, dismiss it with a reason, or ask you. It repairs in-scope defects
without asking. It asks you before a repair that would widen the change, and
it writes optional improvements down as follow-up notes.

Results belong to the commit the agents checked, called the *candidate*.
If a repair changes the code, the coordinator verifies again and repeats the
required skeptic passes on the new commit.

`Status: complete` in a review means the reviewer finished looking. The review
can still contain a blocking defect.

## When the coordinator stops

After one command the coordinator implements, reviews, repairs, archives and
delivers the change. It keeps going after a green test or a finished phase, and
returns to you when:

- the work is finished;
- it reaches an endpoint you named, such as "plan only" or "stop before the PR";
- you need to decide something about intent, scope or permission;
- something blocks it that it can't resolve. It then reports the evidence and
  the next action.

It settles reversible technical choices itself, based on the code.

### If a command is denied

When a specialist's command is denied, or you reject its prompt, the
specialist stops and returns the exact command and the reason for it. The
coordinator decides whether the step is needed, runs it if already authorized,
and otherwise asks you once. You can allow it, supply the output yourself,
continue without it or change the scope. A command you rejected never runs
again without your answer.
([ADR 0077](../adr/0077-hand-worker-permission-blocks-to-the-coordinator.md))

## Your uncommitted work

Before writing, the coordinator lists uncommitted files and asks you to choose:

| Choice | Effect |
|---|---|
| **Preserve** | Leave the edits in place and work around them. Steps that need a clean tree still need one. |
| **Isolate** | Work in a separate worktree. Your checkout stays as it is. |
| **Clean up** | Perform one action you name, on paths you name |

Agents don't stash, reset, delete or commit your edits on their own, and they
don't copy `.env` files or secrets to a worktree.

## Publishing

- An engine delivers to the endpoint you ask for: a commit, a merge or a PR.
- `/h-resolve-ticket` and `/h-address-feedback` push only after verification.
- The coordinator posts review comments and research briefs after you approve
  the exact text. [All publication rules for `h`](h-workflow.md#publication-rules)
- A **review-ready PR** is open, isn't a draft, passes the required checks on
  its latest commit, and has no confirmed blocking findings.

## If the session ends

`to` and `onto` keep their progress on disk. Start a new session and type
`/to` or `/onto`; the coordinator finds the active change and continues from
the first unchecked task. To inspect it yourself:

```sh
to handoff add-search       # or: onto handoff add-search
```

`no` has no record to read. See
[how to resume a `no` task](no-workflow.md#resume-a-task).

## After the change closes

Closing a `to` or `onto` change also authorizes its cleanup. The coordinator
removes the change's worktrees and scratch folder and keeps the branches. If a
safety check fails, it reports the blocker and leaves the files alone.
[Clean up finished changes](workflow-cleanup.md)

## What the binaries enforce

The `to` and `onto` binaries record phases and refuse a transition when a
required file or decision is missing. They don't judge quality or run your
tests. Commands that change records also refuse to run until you've declared
the engine in `homonto.toml` and applied it.

You can run the binaries without an agent, for example in scripts:

```sh
to status --all                  # to and onto changes together
onto gate add-search             # what blocks the next phase
onto doctor --quiet; echo $?     # exit status only
homonto workflow snapshot --json # both engines, machine-readable
```

References: [`to`](to-reference.md) · [`onto`](onto-reference.md) ·
[`homonto`](cli-reference.md)
