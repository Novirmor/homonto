# homonto documentation

homonto sets up AI coding agents in OpenCode, Claude Code and Antigravity.
[Generic presets](generic.md) install resources for Kilo, Crush, Pi and
custom hosts. List what you want in `homonto.toml`, and `homonto apply` installs it. It also
ships the agents and commands themselves: engines that change code, commands
for tickets and pull requests, and domain experts.

## Start here

1. [Install the CLI](installation.md#just-homonto).
2. [Install your first command](getting-started.md). It takes a terminal and a
   test repository, no model account.
3. Read [how homonto fits together](concepts.md) to learn the terms.
4. [Choose an engine](workflows.md) and try it on a real change.

Did a teammate already commit a `homonto.toml`?
[Join the existing project](installation.md#join-an-existing-project).

## Set up your assistant

| Assistant | Setup | If it doesn't load |
|---|---|---|
| OpenCode 2 | [Configure `to` and its models](examples.md#solo-developer-on-to) | [Version and background service](opencode.md#opencode-version) |
| Claude Code | [Turn it on](claude-code.md#turn-it-on) | [Trust the project](claude-code.md#trust-the-config-root) |
| Antigravity (experimental) | [Quick start](antigravity.md#quick-start) | [Plugin files and hooks](antigravity.md#what-gets-projected) |
| Kilo, Crush, Pi and custom hosts | [Generic presets](generic.md#quick-start) | [Check the installation](generic.md#check-the-installation) |

## Change code with an engine

| I want to… | Engine |
|---|---|
| Make a small change and have it reviewed | [`no`](no-workflow.md) |
| Keep a plan and resume later | [`to`](to-workflow.md) |
| Leave a record others can audit | [`onto`](onto-workflow.md) |

[Compare them](workflows.md), [try `to` and `onto` in a terminal](compare-engines.md),
or read [how engines run a task](engine-rules.md).

## Plan, investigate and review

| I want to… | Guide |
|---|---|
| Discuss a design, write a spec, create tickets | [Planning with `h`](h-workflow.md#planning) |
| Find out why something failed | [Root cause analysis](h-workflow.md#root-cause-analysis) |
| Implement a ticket or review a GitHub PR | [Tickets and PRs](h-workflow.md#ticket-and-pr-commands) |
| Get architecture, UI, database or security advice | [Domain experts](experts.md) |
| Teach agents our terms and ticket conventions | [Project context](project-context.md) |

## Configure and maintain

- [Example configurations](examples.md), from one command to several repositories
- [Models and permissions](subagents.md) · [Secrets](secrets.md) · [Remote sources](remote-sources.md)
- [Work across repositories](workspaces.md) · [Clean up finished changes](workflow-cleanup.md)
- [Pin versions for a team](examples.md#pin-versions-with-mise) · [Check a fresh clone in CI](examples.md#check-a-fresh-clone-in-ci)
- [Upgrade](installation.md#upgrade) · [Undo an apply](projection-and-state.md#snapshots-undoable-applies) · [Troubleshooting](troubleshooting.md)

## Look something up

| Reference | Contents |
|---|---|
| [`homonto.toml`](configuration.md) | Tables, fields and defaults |
| [`homonto`](cli-reference.md), [`to`](to-reference.md) and [`onto`](onto-reference.md) | Terminal commands and exit codes |
| [Catalog](catalog.md) | Built-in packages, skills, slash commands and agents |
| [Glossary](glossary.md) | Terms, with examples |

## Contribute to homonto

[Developer instructions](../../AGENTS.md) · [Development guides](../agents/) ·
[Architecture decisions](../adr/) · [Release checklist](../release-checklist.md) ·
[Changelog](../../CHANGELOG.md)
