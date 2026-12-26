# Glossary

These are the terms you'll see in `homonto.toml`, CLI output and agent
instructions. Select a group or search for the word in your error message.

[A–D](#a-d) · [E–H](#e-h) · [I–P](#i-p) · [Q–S](#q-s) · [T–Z](#t-z)

## A-D

### Adapter

The part of homonto that reads and writes one [harness](#harness)'s native
files. The same `to` declaration produces different files in OpenCode and
Claude Code. See [where files go](projection-and-state.md#what-lands-where).

### Adoption

When a file or setting already matches your declaration, `homonto apply`
can record it as managed without rewriting it. If you later remove the
declaration, homonto may [prune](#pruning) that resource.

### Agent

A role with instructions, a model and permissions. For example, an
implementer edits code and a reviewer reads the diff. A **subagent** is
an agent another agent calls for a specific task.
[Configure agent models](subagents.md#models).

### Archive

The directory where finished records go. With the default [workflow root](#workflow-root),
look in `docs/tasks/archive/` for `to` or `docs/changes/archive/` for `onto`.
An archived change can still have integration pending.

### Candidate

The exact commit under review. If you repair the code after verification,
the new commit becomes the candidate and needs fresh evidence.

### Catalog

The packages, skills, commands, agents and plugins inside the `homonto`
binary. For example, `source = "builtin:handoff"` selects an item from the
[catalog](catalog.md). Run `homonto update` after upgrading the binary.

### Cleanup

An explicit operation for archiving abandoned records or removing eligible
worktrees. Run `homonto workflow cleanup list` to inspect candidates.
[Cleanup guide](workflow-cleanup.md).

### CLI

Command-line interface. Run `homonto` to manage the installation, `to` for
resumable tasks and `onto` for changes with evidence gates. For example,
`homonto version` tells you which CLI release your terminal found.

### Command

A shortcut you type in your assistant, such as `/to`. A CLI command such
as `to status` goes in the terminal instead. See the [command catalog](catalog.md#commands).

### Config root

The directory containing `homonto.toml`. Relative paths in that file start
here. For `/work/app/homonto.toml`, `../api` means `/work/api` regardless
of where you run the CLI. Compare [workflow root](#workflow-root).

### Coordinator

The primary `homonto` agent. It decides which specialist to call, records
progress and asks you for decisions. Standalone `/no` runs in your
current agent. See [who does what](engine-rules.md#who-does-what).

### Delta spec

An `onto` document that describes how one change adds, modifies or removes
requirements. At close, `onto merge-deltas` folds those edits into the
project's specifications.

### Dispatcher

The `to` or `onto` skill that reads the current state and routes a request
to the right phase. Resuming a change runs the dispatcher again.

### Drift

A managed value on disk differs from what homonto last applied. For
example, you edited an installed setting by hand. `homonto status
--exit-code` reports drift with exit `3`. Compare [pending](#pending).

## E-H

### Engine

A method for changing code: `no` for a reviewed edit, `to` for a resumable
plan or `onto` for a record others can audit. [`h`](#h) isn't an engine, but
`/h-resolve-ticket` uses one to implement a ticket.
[Compare the engines](workflows.md).

### Evidence token

A recorded fact that a [gate](#gate) checks. For example, `onto` looks for
a proposal review before it allows a change to leave `open`. The record
should say what the reviewer checked.

### Expert

A specialist package for analysis or review in a domain such as databases.
An expert can advise you without creating a task.
[Consult an expert](experts.md#install-and-use).

### Gate

A condition that must hold before a change can advance. Run
`onto gate add-search` to see the requirements for `add-search`.
An advisory notice alone doesn't block progress.

### Generation

One lifetime of a change name. If you reuse `add-search` after archiving
the original task, its new `identity` distinguishes the two records.

### h

The [planning, ticket and PR commands](h-workflow.md). They all start
with `/h-`. Try `/h-grill` to discuss an idea or `/h-review-pr` to review
a pull request. Only ticket implementation needs an engine.

### Harness

The coding assistant that loads your configuration: [OpenCode](opencode.md),
[Claude Code](claude-code.md) or [Antigravity](antigravity.md).
`harnesses = ["claude"]` targets Claude Code instead of the default OpenCode.

### homonto

The project name, the CLI that manages `homonto.toml` and the name of the
[coordinator](#coordinator) agent. `homonto plan` in your terminal previews
configuration changes. It doesn't ask an agent to plan an implementation.

## I-P

### Integration

In configuration, an integration connects homonto to an assistant.
In an `onto` delivery record, integration means bringing verified work
into the destination repository. A [receipt](#receipt) records the result.

### MCP

Model Context Protocol. It lets an assistant call tools exposed by a
server. For example, Claude Code can start homonto's own server via
`.mcp.json`. Configure your own servers in the assistant's native files.

### no

The [engine for a reviewed edit](no-workflow.md) without a task directory.
Type `/no` followed by the request in your assistant. There is no `no`
binary to install.

### onto

The [engine for a formal change record](onto-workflow.md) and its companion
CLI. Start with `/onto` in the assistant. Run `onto status` in the terminal
to see which phase the change has reached.

### Package

A group of related skills, commands and agents. Declaring
`[engines.to]` with `source = "builtin:to"` selects a package. See
[package kinds](concepts.md#engines-h-and-experts).

### Pending

A change still needs an apply. For example, you added a command to
`homonto.toml` but haven't installed it. `homonto plan --exit-code` returns
`2` when work is pending. Compare [drift](#drift).

### Project context

Your project's own terminology, issue tracker and triage conventions.
Point agents to those documents from `AGENTS.md` so they can interpret
local ticket references. [Project context guide](project-context.md).

### Projection

The files, links and settings that homonto creates from your declarations.
For example, the OpenCode projection of `/handoff` includes a link at
`.opencode/command/handoff.md`. The **projector** computes the differences
and applies them through each [adapter](#adapter).

### Pruning

Removing a managed resource after you delete its declaration. Look for
`-` in the plan. A `>` means homonto will stop managing it but leave it
on disk. [How pruning works](projection-and-state.md#pruning).

## Q-S

### RCA

Root cause analysis. Use [`/h-rca`](h-workflow.md#root-cause-analysis) to
compare a failing case with a working one and test competing explanations.
The agents report their findings in the conversation without editing files.

### Receipt

The record of how an archived `onto` change reached its destination.
For example, `merge:` identifies a merge commit. See
[integration and close](onto-workflow.md#phase-by-phase).

### Scope

Who gets an installed resource. `scope = "project"` makes it available
in the repository. `scope = "user"` can affect other projects.
[Scope by assistant](concepts.md#scope).

### Skeptic

A read-only agent that tries to disprove a verification claim. Run
`homonto final-skeptic to` to see the policy for `to`.
[Final review settings](configuration.md#workflow-records--workflow).

### Skill

Reusable instructions an agent follows to do a task. A skill can work
without a slash command. See the [skill catalog](catalog.md#skills).

### Snapshot

For `homonto apply --snapshot`, an undo record for changes to managed
resources. For `to promote`, a preserved copy of the previous task.
[Undo an apply](projection-and-state.md#snapshots-undoable-applies) or
[inspect a promoted task](compare-engines.md#3-move-the-task-to-onto).

### State

`homonto` stores the last apply in `.homonto/state.json`. The engine
binaries keep task progress separately in `to-state.yaml` or
`onto-state.yaml`. Use `homonto status` for the installation and
`to status` or `onto status` for the work.

## T-Z

### to

The [engine for resumable work](to-workflow.md) and its companion CLI.
Start with `/to` in the assistant. `to status` shows active tasks, and
each task has a `plan.md` with decisions and checks.

### TOML

The configuration format used by `homonto.toml`. A bracketed heading like
`[engines.to]` starts a table. Place top-level keys such as `harnesses`
before the first table. [Configuration reference](configuration.md).

### Workflow

The word appears in three places in homonto:

- **`[workflows.h]`** declares the workflow package [`h`](#h). It's the only
  one built in. `no`, `to` and `onto` are [engines](#engine), so they go under
  `[engines.<name>]`.
- **`[workflow]`**, singular, configures the engines' [records](#workflow-root)
  and final reviews.
- **`homonto workflow`** and `--workflow onto|to` read or clean up engine
  records. Here "workflow" means the engine.

### Workflow root

The directory for engine records, set by `[workflow] root`. It defaults to `docs` under the
[config root](#config-root). For `/work/app/homonto.toml`, the default
`to` task directory is `/work/app/docs/tasks/`.

### Workspace

The config, source repositories, records and optional worktrees coordinated
by one `homonto.toml`. [Choose a layout](workspaces.md#choose-a-layout).

### Worktree

A separate checkout of a Git repository. It lets an implementer isolate
one change while keeping the main checkout available.
[Registered worktrees](workspaces.md#registered-worktrees).
