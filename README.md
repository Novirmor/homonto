# homonto

**Agent workflows for OpenCode 2, Claude Code, and experimental Antigravity, installed from one config.**

Build a project end to end with `to`, keeping a resumable plan and verification
results for each change. Choose `onto` for formal evidence gates, `no` for
implementation and review without lifecycle records, or `h` for
[project tickets and GitHub PRs](docs/guides/h-workflow.md).

```text
/onto search crashes on an empty query
/to add a --json flag to the list command
/h-resolve-ticket acme/notes#142
```

Describe workflows, skills, commands, agents, plugins and settings in
`homonto.toml`. `homonto plan` shows what will change in each harness.
`homonto apply` asks for confirmation, installs what you declared and
removes entries you stopped managing. Keep your own skills and MCP servers
in the harness's native files.

```console
$ homonto plan
opencode:
  + setting.model = "anthropic/claude-opus-5-5"
  + skill.handoff = …/.opencode/skills/handoff -> ../../.homonto/catalog/skills/handoff
$ homonto apply
Apply these changes? [y/N] y
Applied.
```

## Why

**The workflows**

- **Driven to the endpoint.** A checked-off task list or a passing test is a
  checkpoint, not completion. The coordinator continues through review,
  repair, re-verification, and integration in one invocation.
- **State the agent can't fake.** The `onto` and `to` binaries own workflow
  state; `onto` refuses a transition that lacks its evidence.
- **Separation of duties.** Implementers edit; explorers, reviewers, and
  skeptics are read-only and try to prove the result wrong. Only the
  coordinator commits, publishes, or asks you anything.
- **Choose the record you need.** `to` keeps a plan and results, `no` keeps
  session evidence. `onto` records design and scenario evidence.

**The foundation**

- **Plan, then apply.** Every change is a reviewable diff (`+` `~` `-`)
  before anything is written. Writes are atomic.
- **Managed settings.** `homonto status` reports edits made outside homonto.
  Use `homonto apply --snapshot` when you want an undo point.
- **Secrets stay out.** `${pass:…}` and `${ENV}` references resolve only at
  apply time; state keeps a hash, never a value.
- **Pinned remote content.** `remote:` sources need a sha256 digest and are
  verified before anything is written.

## Install

For guided setup on Linux or macOS, run the
[interactive installer](docs/guides/installation.md#interactive-installer)
in your project. For the quick start below, select `to` for both the binary
and engine, skip `/no` and `h`, then choose your harness.

For manual setup with [mise](https://mise.jdx.dev/) (2026.10.19 or newer),
install just `homonto` for `no` or standalone `h`:

```sh
mise use -g 'github:Novirmor/homonto[matching=homonto_]@latest'
homonto version
```

All three binaries — add to `mise.toml` (project) or `~/.config/mise/config.toml`:

```toml
[tool_alias]
homonto = "github:Novirmor/homonto"
onto    = "github:Novirmor/homonto"
to      = "github:Novirmor/homonto"

[tools]
homonto = { version = "latest", matching_regex = "^homonto_" }
onto    = { version = "latest", matching_regex = "^onto_" }
to      = { version = "latest", matching_regex = "^to_" }
```

```sh
mise install
```

Other ways — Windows ZIPs, Linux and macOS archives, `go install`:
[installation guide](docs/guides/installation.md).

## Quick start

Want to explore an idea before writing code? [Try a planning conversation](docs/guides/h-workflow.md#install)
with just `homonto` and your harness. Already using `h`? Check the
[four renamed commands](docs/guides/h-workflow.md#upgrading-from-v038x).

This example needs `homonto` and `to` on `PATH`. If the installer already
configured `to`, review `homonto.toml` and skip to `homonto plan`.
Otherwise, in a Git repository:

```sh
homonto init           # homonto.toml, .gitignore, .env.example — nothing else
```

For **OpenCode 2**, put this in `homonto.toml` and choose model IDs your
provider offers:

```toml
[engines.to]                       # the minimal workflow engine
source = "builtin:to"
scope  = "project"

# OpenCode agents need explicit models.
[subagents.homonto.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.to-explorer.opencode]
model = "anthropic/claude-haiku-5-5"
[subagents.to-implementer.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.to-reviewer.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.to-skeptic.opencode]
model = "anthropic/claude-opus-5-5"
```

For **Claude Code** alone, the agents can inherit your session model:

```toml
harnesses = ["claude"]

[engines.to]
source = "builtin:to"
scope = "project"
```

For both, add `harnesses = ["opencode", "claude"]` **above the first
table** in the OpenCode example. Then run:

```sh
homonto plan           # dry run: the diff, no writes, no secrets resolved
homonto apply          # confirm, then write
homonto status         # later: drift or pending edits?
```

Open the repository in [OpenCode 2](docs/guides/opencode.md#opencode-version)
or [Claude Code](docs/guides/claude-code.md#trust-the-config-root) and try:

```text
/to add a --json flag to the list command
```

Walkthrough with real output: [getting started](docs/guides/getting-started.md).
Using `agy`? Start with the [Antigravity quick start](docs/guides/antigravity.md#quick-start)
or [choose a model for each worker](docs/guides/antigravity.md#models).
See [examples](docs/guides/examples.md) for more configurations.

## What's inside

Three binaries from one release:

| Binary | Role |
|---|---|
| `homonto` | Installs the config, runs the shared workflow runtime and manages workspaces and worktrees. |
| `onto` | Owns onto change state and refuses transitions that lack their evidence. |
| `to` | Bookkeeper for to changes: phase, archive, status, handoff. |

Four packages in the bundled catalog:

| Package | Declare | What you get |
|---|---|---|
| **onto** | `[engines.onto]` | `open → design → build → verify → close`. Proposals, designs, delta specs, task plans, verification evidence, configurable skeptic review, receipt-bound integration. For work someone else must pick up or audit. |
| **to** | `[engines.to]` | `plan → do → done` with one `plan.md`. Real verification and a skeptic pass, recorded as a self-asserted claim. For fast focused work. |
| **no** | `[engines.no]` | An explorer, implementer, reviewer and optional skeptic. No companion binary or records. |
| **h** | `[workflows.h]` | [Plan](docs/guides/h-workflow.md#planning) with `/h-grill`, `/h-wayfinder`, `/h-spec`, `/h-tickets`. Research or deliver with `/h-spike-ticket`, `/h-resolve-ticket`. Review and update PRs with `/h-review-pr`, `/h-address-feedback`, `/h-resolve-conflicts`, `/h-review-batch`, `/h-address-feedback-batch`. |

Add [domain experts](docs/guides/experts.md) for architecture, UI/UX, database
or security work. Use `/expert` for a standalone consultation or bring the
findings into an implementation task. You can also install `/handoff` and `/grill` independently. See the
[catalog](docs/guides/catalog.md) for all skills, commands and agents.

### Architecture

- **Core** resolves packages, plans and applies managed resources, and owns
  shared coordination and workspace contracts.
- **Engines** (`onto`, `to`, `no`) own development methods and their general
  skills and workers. Only `onto` and `to` need companion executables.
- **Workflows** own concrete processes; `h` reads [local or hosted tickets](docs/guides/project-context.md#ticket-intake-and-delivery-for-h) and handles GitHub PRs.
- **Integrations** connect the same Go runtime to OpenCode 2 through a
  project plugin and to Claude Code through hooks and an MCP server.
- **Independent skills** (`grilling`, `handoff`, `/grill`, `/handoff`) can be
  installed alone and optionally read user-owned
  [project context](docs/guides/project-context.md).
- **Domain experts** provide specialist analysis and review.
  [Experts do not define the flow of work](docs/adr/0106-keep-domain-experts-advisory.md).

### How the workflows run

```text
you ─▶ homonto (coordinator) ─┬─▶ implementers         edit + test, one per checkout
                              └─▶ explorers, reviewers, read-only, many in parallel
                                  skeptics, h workers
```

One coordinator agent asks you once which workflow fits new work, then drives
it to the endpoint — implementation, review, verification, archive,
integration, and authorized publication — and only stops for a decision that
is yours, an endpoint you named, or a real blocker. It owns every state
change, commit, and publication; specialists never ask you questions.
Details: [workflows](docs/guides/workflows.md).

## Commands

| Command | Does |
|---|---|
| `homonto init [dir]` | Scaffold a config. |
| `homonto plan` | Show the diff. `--exit-code` for CI. |
| `homonto apply` | Write it. `--snapshot` makes it undoable. |
| `homonto status` | Drift vs. pending. |
| `homonto doctor` | Environment and link health. |
| `homonto explain [kind] [name]` | Why a resource exists and where it came from. |
| `homonto update` | Bring installed catalog content to this binary's version. |
| `homonto workspace …`, `homonto worktree …` | Multi-repository records, worktrees, tasks. |

Full references: [homonto](docs/guides/cli-reference.md) ·
[onto](docs/guides/onto-reference.md) · [to](docs/guides/to-reference.md).

## Documentation

| | |
|---|---|
| [Installation](docs/guides/installation.md) | mise, installer, archives, Go |
| [Getting started](docs/guides/getting-started.md) | First config to first change |
| [Concepts](docs/guides/concepts.md) | Mental model and glossary |
| [Examples](docs/guides/examples.md) | Configs and sessions |
| [OpenCode 2](docs/guides/opencode.md) | Workflow plugin, background service and terminal settings |
| [Claude Code](docs/guides/claude-code.md) | Hooks, project trust, MCP server and status line |
| [Antigravity (experimental)](docs/guides/antigravity.md) | Worker models and effort, project plugin, hooks and MCP server |
| [Configuration](docs/guides/configuration.md) | Every field |
| [Catalog](docs/guides/catalog.md) | Every skill, command, and agent |
| [Workflows](docs/guides/workflows.md) | onto, to, no, h — choosing and behavior |
| [Planning and tickets](docs/guides/h-workflow.md) | From a design question to verified delivery or PR feedback |
| [Domain experts](docs/guides/experts.md) | Ask for architecture, UI/UX, database or security advice |
| [Workspaces](docs/guides/workspaces.md) | Several repositories and worktrees |
| [Troubleshooting](docs/guides/troubleshooting.md) | Symptoms and fixes |

Everything else: [docs index](docs/guides/README.md).

## Scope and limits

- OpenCode 2 is the default. Its runtime tools need the
  [background service](docs/guides/opencode.md#opencode-version).
- Claude Code needs [project trust](docs/guides/claude-code.md#trust-the-config-root)
  to load hooks and start the project MCP server.
- Applies that rewrite `opencode.jsonc` drop its comments.
- Workflow permissions trust the workspace; they are not a sandbox.
- CLI output goes to stderr.

## Contributing

The code and its tests define behavior; durable rationale is in
[`docs/adr/`](docs/adr/). Start with [`AGENTS.md`](AGENTS.md), run `task` for
the developer tasks, and `task check` before pushing. This repository is
developed directly on branches — it does not use its own workflows on itself
([ADR 0023](docs/adr/0023-develop-directly-without-comet.md)); onto and to are
verified by their conformance and end-to-end test suites. Releases follow
[`docs/release-checklist.md`](docs/release-checklist.md); history is in
[`CHANGELOG.md`](CHANGELOG.md).

## Acknowledgments

Thank you to [Matt Pocock](https://github.com/mattpocock) for sharing
[his skills](https://github.com/mattpocock/skills). His approach to asking
design questions and turning decisions into tickets inspired the
[`h` planning workflow](docs/guides/h-workflow.md#planning). The standalone
`grilling` and `handoff` skills are adapted from his MIT-licensed work.

## License

[MIT](LICENSE)
