# homonto documentation

## Start here

| What do you want to do? | Start with |
|---|---|
| Explore a design without changing code | [Install `h` and try `/h-grill`](h-workflow.md#install) |
| Turn a spec into tickets | [From a decision to a reviewed change](h-workflow.md#from-a-decision-to-a-reviewed-change) |
| Implement an existing ticket | [`/h-resolve-ticket`](h-workflow.md#ticket-and-pr-commands) |
| Ask for a second opinion | [Consult a domain expert](experts.md) |
| Upgrade from v0.38.x | [Update binaries and workspaces](installation.md#upgrading-to-v0390) · [Rename shortcuts](h-workflow.md#upgrading-from-v038x) |

For a first installation, follow these guides in order:

1. [Installation](installation.md) — mise (recommended), the installer,
   release archives, or Go.
2. [Getting started](getting-started.md) — install `onto` and `to` on
   OpenCode 2, [start with Claude Code](claude-code.md#turn-it-on), or
   [try experimental Antigravity](antigravity.md#quick-start).
3. [Concepts](concepts.md) — the mental model and a glossary.
4. [Examples](examples.md) — configs and command sessions.

## Configure

| Guide | Covers |
|---|---|
| [Configuration](configuration.md) | Every `homonto.toml` table and field |
| [Catalog](catalog.md) | Every package, skill, command, agent, and plugin — and what it's for |
| [Project context](project-context.md) | Optional user-owned domain, issue-tracker, and triage context for portable skills |
| [Domain experts](experts.md) | Standalone advice, domain review, managed packages and native agent references |
| [Subagents and permissions](subagents.md) | Agent files, model blocks, permission rendering, what shipped agents may do |
| [Secrets](secrets.md) | `${pass:…}` and `${ENV}` references |
| [Projection and state](projection-and-state.md) | How apply writes, drift vs. pending, adoption, pruning, snapshots |
| [Remote sources](remote-sources.md) | Pinned, verified `remote:` installs |
| [OpenCode 2](opencode.md) | Workflow plugin, background service, status panel, GitHub drafts and terminal settings |
| [Claude Code](claude-code.md) | Project trust, hooks, MCP server, status line and permissions |
| [Antigravity (experimental)](antigravity.md) | Set up `agy`, choose worker models and effort, check the plugin and hooks |

## Work

| Guide | Covers |
|---|---|
| [Workflows](workflows.md) | Choosing onto / to / no / h, routing, and the behavior they share |
| [onto workflow](onto-workflow.md) | The evidence-gated lifecycle, phase by phase |
| [to workflow](to-workflow.md) | The minimal plan → do → done loop |
| [no engine](no-workflow.md) | Implement and review without records |
| [h workflow](h-workflow.md) | Project tickets, local delivery and GitHub PRs |
| [Workspaces](workspaces.md) | Several repositories, worktrees, managed records, workspace tasks |
| [Cleaning up terminal workflows](workflow-cleanup.md) | Archive abandoned records and remove finished worktrees safely |
| [Principles](principles.md) | YAGNI and KISS as the skills apply them |

## Look up

| Reference | Covers |
|---|---|
| [homonto CLI](cli-reference.md) | Every `homonto` command and flag |
| [onto CLI](onto-reference.md) | Every `onto` command and gate |
| [to CLI](to-reference.md) | Every `to` command |
| [Troubleshooting](troubleshooting.md) | Symptoms and fixes |

## Beyond the guides

- [`../adr/`](../adr/) — architecture decision records: why things are the
  way they are.
- [`../to-framework-design.md`](../to-framework-design.md) — the design
  interview behind `to`.
- [`../release-checklist.md`](../release-checklist.md) — how releases are
  cut.
- [`../../CHANGELOG.md`](../../CHANGELOG.md) — release history.
- [`../../AGENTS.md`](../../AGENTS.md) and [`../agents/`](../agents/) —
  developing homonto itself.
