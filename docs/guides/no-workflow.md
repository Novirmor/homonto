# The `no` engine: implement and review in one session

Use `no` when you want a change implemented and independently reviewed, and
the commit is the only record you need. It has no saved phases or task folder.
The optional `no` binary routes the session loop. To resume work in a later
session, use [`to`](to-workflow.md) instead. [Compare the engines](workflows.md)

## Install

If the project has no `homonto.toml`, run `homonto init` to create it and
the Git ignore rules. Add this to `homonto.toml`:

```toml
[engines.no]
source = "builtin:no"
scope  = "project"

[subagents.no-implementer.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.no-reviewer.opencode]
model = "anthropic/claude-opus-5-5"
```

For OpenCode, use model IDs your provider offers. For Claude Code alone,
put `harnesses = ["claude"]` **before the first table** and omit the
`[subagents.*.opencode]` blocks to inherit the session model.
Then run `homonto plan` and `homonto apply`.

This installs the `/no` command and four agents. `no-explorer` inherits the
implementer's model and `no-skeptic` inherits the reviewer's unless you set
them. `no` doesn't install the `homonto` coordinator; `/no` runs in the agent
you're using, called the *parent* below.

Install the [`no` binary](installation.md#choose-what-to-install) on PATH
to have the parent use `no next` for the shared stages.

## Your first request

Say what should change and where to stop:

```text
/no Fix the crash on an empty search. An empty query should show all visible notes in their original order. Add a regression test. Use this checkout and stop at a local commit.
```

This request already settles the checkout and the endpoint, so in a clean
checkout the parent can start without asking you anything. Expect a short
report at the end: what changed, which checks and reviews ran, any gaps, and
the commit.

## What happens

1. **Scope.** The parent reads the request and checks the affected
   repositories. If you have uncommitted work, it
   [asks what to do with it](engine-rules.md#your-uncommitted-work).
2. **Checkout.** You choose between the existing checkout and a new worktree,
   unless your request already says.
3. **Implement.** `no-implementer` edits one repository and runs the checks.
   The parent commits. Separate repositories can proceed in parallel.
4. **Review.** `no-reviewer` checks the diff, the code that uses it and the
   evidence. The implementer repairs defects and the reviewer checks again.
5. **Integration checks.** If you configured
   [`[integration.*]` checks](configuration.md#integration-checks--integrationname)
   for these repositories, they must pass. No ad-hoc check can replace one
   that fails.
6. **Deliver.** The parent stops at your endpoint: a commit, a pushed branch
   or a PR. It publishes only if you authorized that.

[How engines run a task](engine-rules.md) covers the rules shared with `to`
and `onto`.

### Session loop

`no next` takes the parent's report and returns a next step. It does not run
tests, judge a review, or save state. For example:

```sh
no next --json
# {"stage":"plan"}
no next --json --stage implement --substage review --result repair
# {"stage":"implement","substage":"change"}
no next --json --stage verify --result pass
# {"stage":"finish"}
```

An accepted review uses `--result pass`; add `--more-tasks` when another
implementation outcome remains. Use `--result blocked` to report a blocker
at the current step. Only a passing `finish` report returns `{"outcome":"done"}`.

### Review the whole change

The reviewer looks at one task at a time, and final skeptic passes are off by
default. For a change with several tasks, nobody reviews the combined result
unless you ask for it. To add a final pass:

```toml
[workflow.final_skeptic_by_engine]
no = "one"
```

A shared [`final_skeptic`](configuration.md#workflow-records--workflow)
setting applies to `no` too. Run `homonto final-skeptic no` to see the
setting in effect.

## Work on a ticket

Run `/h-resolve-ticket acme/cli#88` and choose `no`. The parent takes its
goals from the ticket, and [`h`](h-workflow.md#delivery) determines where the
result goes.

## Resume a task

`no` keeps its evidence in the session. In a new session, the parent works
from what it can find:

| Where the work stopped | What happens next |
|---|---|
| Edits exist, no review | Match the diff to the request, verify it and review it. |
| An integration check failed | Read the saved result, fix the cause and rerun the affected checks. |
| The commit is verified and reviewed | Confirm the endpoint or continue delivery. |
| Publishing was interrupted | Check the remote branch and existing PRs before retrying. |

If the test evidence is gone, the checks run again.

### Remember checkouts across sessions

With [`schema_version = 2`](workspaces.md) and declared `[repos]`, the parent
also records which checkouts a task uses:

```sh
homonto workspace task create rename-flag --engine no --repo cli --repo docs --isolation worktree
homonto workspace task inspect rename-flag          # when resuming
homonto workspace task check rename-flag --writers-paused
homonto workspace task cleanup rename-flag --yes     # after integration
```

The data lives in `.homonto/workspace-tasks/rename-flag/`. It identifies the
checkouts and stores integration check results. It isn't a plan.
[Workspace tasks](workspaces.md#workspace-tasks)

## The agents

| Agent | Can | Cannot |
|---|---|---|
| `no-explorer` | Read files and the web | Edit, run shell commands, delegate, ask you |
| `no-implementer` | Edit files and run builds, tests and scripts in its repository | Push, publish, run `onto`, `to` or `homonto`, delegate, ask you |
| `no-reviewer` | Read files and the web | Edit, run shell commands, delegate, ask you |
| `no-skeptic` | Read files and the web to challenge the final result | Edit, run shell commands, delegate, ask you |
