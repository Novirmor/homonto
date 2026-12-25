# Compare `to` and `onto` in a terminal

Start a search feature as a `to` task. Then move it to `onto` when the
requirements change. You'll find your original plan and see which decision
blocks the next phase. Use a disposable repository for this exercise.

You need Git and [all three binaries from the same release](installation.md#homonto-onto-and-to-together).
Run the commands in a terminal. You don't need a running coding assistant.

## 1. Set up both engines

```sh
mkdir homonto-engines
cd homonto-engines
git init
homonto init
```

Add this to the end of `homonto.toml`. The two engines share the coordinator
and [model settings for each role](configuration.md#engine-role-defaults).
The CLI can plan and install these example IDs offline. Before using the
agents in OpenCode, substitute models your provider offers.

```toml
[engines.to]
source = "builtin:to"
scope = "project"

[engines.onto]
source = "builtin:onto"
scope = "project"

[subagents.homonto.opencode]
model = "anthropic/claude-opus-5-5"

[subagents.engine.explorer.opencode]
model = "anthropic/claude-haiku-5-5"
[subagents.engine.implementer.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.engine.reviewer.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.engine.skeptic.opencode]
model = "anthropic/claude-opus-5-5"
```

Preview the changes:

```sh
homonto plan
```

Look for `command.to`, `command.onto` and `subagent.homonto`. If a model
is missing, [check the block named in the error](troubleshooting.md#loading-the-config).
Install the files:

```sh
homonto apply
```

Type `y` when prompted. Keep the terminal in `homonto-engines`.

## 2. Open a task with `to`

Imagine a notes app that needs a title search. The change should match
titles without regard to case and leave the order of the notes alone.

```sh
to init
to new add-search
to status
```

Find `add-search` in the `plan` phase. Open
`docs/tasks/add-search/plan.md`. This is where you'd record the goal,
the boundary and the test for each task. For example, searching for
`tax` should find `Tax receipts` without reordering the list.

## 3. Move the task to `onto`

Now imagine the search will become part of a public API. The team needs
a reviewed proposal and a record of how you verified each scenario.
You can't open a second active change with the same name. Instead,
promote the existing task. `--yes` confirms the move.

```sh
onto init
to promote add-search --yes
onto status
onto gate add-search
```

Look under `docs/changes/add-search/`. You'll find the original `plan.md`
inside `.workflow/snapshots/` and a new `proposal.md` at the change root.
The change starts in `open`, and `onto gate` asks
whether you've reviewed the proposal against the request. You may also
see a non-blocking notice about uncommitted files in the demo.

Try to advance before recording that review:

```sh
onto advance add-search
```

**Expect this command to fail.** Look for `cannot leave open: proposal
review not recorded`. Run `onto status` again. `add-search` is still in
`open`. In a real project, review the proposal and record the evidence
before you proceed.

## 4. Choose how to continue

| If you need… | Follow this worked example |
|---|---|
| A plan you can resume, with checks recorded at completion | [Write the `to` plan and complete a task](to-workflow.md#the-plan-contract) |
| A proposal, design review, scenario evidence and a record of integration | [Take an `onto` change through its phases](onto-workflow.md#phase-by-phase) |
| An implementation and review in one session, without a task directory | [Run `/no`](no-workflow.md#install) |

You can delete `homonto-engines` when you're done. In a real repository,
start one workflow for the change. Use `/to` or `/onto` inside your
assistant and [let the coordinator handle the CLI steps](workflows.md#who-does-what).
