# homonto documentation

Use `homonto.toml` to choose commands, skills and workflows for a project.
Run `homonto plan` to preview changes and `homonto apply` to install them.
In these guides, **harness** means the coding assistant that loads those files.

**New here?** [Install the CLI](installation.md#just-homonto), then
[add your first command](getting-started.md). If a teammate already
committed `homonto.toml`, [start from their checkout](installation.md#join-an-existing-project).
For unfamiliar terms, open the [glossary](glossary.md).

## Learn by doing

| Tutorial | What you'll see | What you need |
|---|---|---|
| [Install and remove `/handoff`](getting-started.md) | How a TOML entry becomes a command and how to undo it | Git, `homonto` |
| [Move a task from `to` to `onto`](compare-engines.md) | Where your plan goes and why a missing review blocks progress | Git, `homonto`, `to`, `onto` |

Both use disposable repositories. You can finish them in a terminal
without sending a request to a model.

## Set up your assistant

| I use… | Start here | Check the integration |
|---|---|---|
| OpenCode 2 | [Configure `to` and its models](examples.md#5-solo-developer-on-to) | [Version and background service](opencode.md#opencode-version) |
| Claude Code | [Enable Claude Code](claude-code.md#turn-it-on) | [Trust the project and load hooks](claude-code.md#trust-the-config-root) |
| Antigravity (experimental) | [Start with the session model](antigravity.md#quick-start) | [Plugin files and hooks](antigravity.md#what-gets-projected) |

For guided setup on Linux and macOS, use the [interactive installer](installation.md#interactive-installer).
For Windows, see [PowerShell installation](installation.md#windows-powershell).

## Get work done

| I want to… | Follow this guide |
|---|---|
| Decide how much of a record to keep | [Compare workflows on the same project](workflows.md#which-path-fits-this-change) |
| Make a small edit and review it in one session | [Use `/no`](no-workflow.md) |
| Keep a plan and resume later | [Use `/to`](to-workflow.md) |
| Review a design and verify each scenario | [Use `/onto`](onto-workflow.md) |
| Explore a design, write a spec and split it into tickets | [Plan with `h`](h-workflow.md#planning) |
| Diagnose a failure before changing code | [Investigate with `/h-rca`](h-workflow.md#root-cause-analysis) |
| Implement a ticket or review a GitHub PR | [Ticket and PR commands](h-workflow.md#ticket-and-pr-commands) |
| Ask for architecture, UI, database or security advice | [Consult a domain expert](experts.md#install-and-use) |
| Teach agents project terminology and ticket conventions | [Add project context](project-context.md) |
| Work across repositories | [Choose a workspace layout](workspaces.md#choose-a-layout) |
| Archive abandoned work or remove finished worktrees | [Clean up workflow records](workflow-cleanup.md) |

## Maintain a project

- [Choose models and permissions](subagents.md) · [Share model settings between engines](configuration.md#engine-role-defaults)
- [Reference secrets](secrets.md) · [Pin a remote source](remote-sources.md)
- [Pin binaries for a team](examples.md#19-pinning-tools-with-mise-in-the-project) · [Check a fresh clone in CI](examples.md#20-ci-drift-check)
- [Upgrade the CLI and installed content](installation.md#upgrade) · [Migrate from v0.38.x](installation.md#upgrading-to-v0390)
- [Undo an apply](projection-and-state.md#snapshots-undoable-applies) · [Diagnose a problem](troubleshooting.md)

## Look up a command or setting

| Reference | Use it to find… |
|---|---|
| [homonto CLI](cli-reference.md) | Config, installation, snapshots and workspace commands |
| [to CLI](to-reference.md) | Task state, verification and promotion |
| [onto CLI](onto-reference.md) | Phase gates, evidence and integration |
| [Configuration](configuration.md) | `homonto.toml` tables, fields and defaults |
| [Catalog](catalog.md) | Built-in skills, commands, agents and plugins |
| [Glossary](glossary.md) | Definitions, examples and the differences between similar terms |
| [Examples](examples.md) | Complete configurations and command sessions by task |

## Understand how it works

- [Concepts](concepts.md): packages, scope, sources and ownership.
- [Projection and state](projection-and-state.md): which files change, what Git tracks and how homonto detects drift.
- [Workflow roles](workflows.md#who-does-what): what the coordinator, implementers and reviewers can do.
- [Design principles](principles.md) and [the design of `to`](../to-framework-design.md).

## Contribute to homonto

[Developer instructions](../../AGENTS.md) · [Development guides](../agents/) ·
[Architecture decisions](../adr/) · [Release checklist](../release-checklist.md) ·
[Changelog](../../CHANGELOG.md)
