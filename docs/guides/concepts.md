# Concepts

Why does a new clone need `homonto apply` when the repository already
contains the commands? The config describes what belongs in the project.
Git can store links to those commands, but each checkout has its own local
catalog and installation history.

[Sources](#sources) · [Scope](#scope) · [Packages](#packages-workflows-engines-and-experts) ·
[Coordinator and specialists](#the-coordinator-and-its-specialists) · [Glossary](#glossary)

## One config, projected

```text
homonto.toml ──plan──▶ diff ──apply──▶ harness files
     ▲                                     │
     └────────── status / doctor ◀─────────┘
```

You describe the desired state of your AI tooling in **`homonto.toml`**:
workflow packages, builtin skills and slash commands, agents, plugins, and
settings. homonto **projects** that description into the tool's own files.
MCP servers and skills you write yourself are bring-your-own: they live in
the harness's own files. On Claude Code, homonto adds its own MCP server
alongside yours.

- **`plan`** computes the diff and prints it. It writes nothing and resolves
  no secrets.
- **`apply`** shows the same diff, asks `[y/N]`, resolves secrets, and writes.
- **`status`** compares disk against the last apply (drift) and the config
  against the last apply (pending).
- **`doctor`** checks the environment: secret backends, tool directories,
  links, declared repositories, tooling providers.

[OpenCode 2](opencode.md) is the default. Set `harnesses` above the first
TOML table to choose [Claude Code](claude-code.md) or
[Antigravity](antigravity.md) instead, or to target several assistants.
For example, `harnesses = ["opencode", "claude"]` installs the same
declarations in two different file formats.

## Managed, not owned

homonto writes **only the keys it manages** and leaves the rest of a file
alone. Your hand-written settings in `opencode.jsonc` survive every apply.
State in `.homonto/state.json` remembers what homonto wrote, so:

- removing a resource from the config **prunes** exactly what homonto wrote;
- a hand-made resource that exactly matches a declaration is **adopted** into
  state silently;
- a managed value changed outside homonto is reported as **drift** and reset
  on the next apply.

OpenCode commands and skills link to their source directory. Other resources
can be copies or generated files. For the paths and ownership rules, see
[projection and state](projection-and-state.md#what-lands-where).

## Sources

Every skill, command, agent, and package names where its content comes from:

| Source | Meaning |
|---|---|
| `builtin:<name>` | Shipped inside the binary (the *catalog*), materialized to `.homonto/catalog/`. |
| `local:<name>` | Your agent under `homonto/` or a package path relative to `homonto.toml`. |
| `remote:<url>` | A fetched archive pinned by `digest = "sha256:…"`, verified before use. |
| `external:<agent-id>` | An expert reference to a native agent you already manage. No files are installed for that agent. |

## Scope

`scope = "project"` installs in the repository. `scope = "user"` affects
other projects you open with that assistant. Skills, commands and packages
require an explicit scope. Agents default to `project`.

| Assistant | Project files | User files |
|---|---|---|
| OpenCode | `.opencode/` | `~/.config/opencode/` |
| Claude Code | `.claude/` | `~/.claude/` |
| Antigravity | `.agents/` | `~/.gemini/config/skills/` for user skills |

Some integrations also write files outside those directories. For example,
Claude Code reads its project MCP server entry from `.mcp.json`.

## The catalog

The catalog is the set of `builtin:` content compiled into the binary:
packages, skills, slash commands, agents, and plugins. It is versioned with
the binary. After upgrading the binary, `homonto update` re-materializes it.
The [catalog guide](catalog.md) describes every item.

## Packages: workflows, engines and experts

A **package** bundles skills, commands, agents, and plugins that only make
sense together. Declaring one installs all of it. Packages come in three roles:

| Role | Table | Builtin | What it provides |
|---|---|---|---|
| **Engine** | `[engines.<name>]` | `onto`, `to`, `no` | A work model for implementing changes. `onto` and `to` also have a binary that owns lifecycle state. |
| **Workflow** | `[workflows.<name>]` | `h` | User-facing coordination that uses engines, e.g. GitHub issue and PR work. |
| **Expert** | `[experts.<name>]` | `architecture`, `ui-ux`, `database`, `security` | A domain skill, analyst and reviewer for [advice and review](experts.md). |

Engines can coexist. Each **implementation task** uses one engine and keeps it on
resume. `h` needs no engine to research issues or review PRs; resolving an
issue needs one installed.

## Component ownership

homonto separates projection machinery from development methodology and harness
adapters ([ADR 0093](../adr/0093-separate-core-projection-from-development-engines.md)):

- **Core (`Projector`)** resolves packages, plans and applies managed files,
  and owns shared coordination and workspace contracts.
- **Engines** (`onto`, `to`, `no`) own development methods, their skills, and
  their specialist workers.
- **Workflows** (`h`) coordinate project tickets and GitHub PRs.
- **Integrations** translate packages into native files, diagnostics and
  runtime plugins for OpenCode 2, Claude Code and Antigravity.
- **Independent skills** (`grilling`, `handoff`) install without an engine or
  workflow and can read optional user-owned [project context](project-context.md)
  instead of a built-in tracker integration
  ([ADR 0094](../adr/0094-read-project-context-instead-of-owning-tracker-providers.md)).
- **Domain experts** apply a skill to
  [project facts and evidence](project-context.md#project-context-skill-or-expert).
  They advise or review. They do not choose an engine, define phases, or
  replace required checks ([ADR 0106](../adr/0106-keep-domain-experts-advisory.md)).

## The coordinator and its specialists

The `onto`, `to`, `h` and expert packages all install the same primary agent,
**`homonto`** — the coordinator. Every `/onto*`, `/to*`, and `/h-*` slash
command runs in it. The coordinator:

- chooses the engine with you (once, for new work), then follows that engine's
  dispatcher skill;
- owns every workflow state change, commit, integration, and publication;
- delegates bounded work to **specialists** and checks what they return.

Specialists come in two kinds:

| Kind | Agents | Permissions | Concurrency |
|---|---|---|---|
| Read-only | explorers, reviewers, skeptics, managed experts, `h-analyst`, `h-review` | no edits, no shell | many in parallel |
| Writers | `onto-implementer`, `to-implementer`, `no-implementer` | edits + trusted shell; no push/publish/workflow commands | one per checkout; parallel across repositories |

Subagents never ask you questions. They return `Questions:` or
`Evidence requests:` to the coordinator, which investigates or asks you once.

## Lifecycle state belongs to binaries

`onto` and `to` keep each change's phase in a state file (`onto-state.yaml`,
`to-state.yaml`) that only the binary writes. The binary also refuses
transitions whose requirements are missing. Skills carry the *process*; the
binary carries the *state and gates*. No agent hand-edits state.

The **install gate**: mutating `onto`/`to` commands refuse to run until
`homonto.toml` declares the matching `[engines.*]` table and `homonto apply`
has materialized it.

## Workflow root and records

`[workflow] root` (default `docs`) is where lifecycle records live:

```text
docs/
├── changes/           onto: active changes and archive/
├── specs/             onto: living capability specs
├── adr/               onto: accepted decisions
├── guides/            onto: user guides a change must keep current
└── tasks/             to: active changes and archive/
```

`no` writes no lifecycle records.

## Schema 1 vs schema 2 workspaces

A plain config (no `schema_version`, or `1`) treats the config's own Git
checkout as the source repository; `[repos]` adds siblings. With
`schema_version = 2`, every source repository is declared in `[repos]`, the
config directory need not be Git, records can live in their own repository,
and changes can run in registered worktrees. See [workspaces](workspaces.md).

## Tooling providers

The workflows can use a token-saving shell proxy (`rtk`) and a
code-intelligence index (`graphify`, `okf`). Declare them in `[tooling]`;
homonto renders instructions that name only what you declared. It never
installs or runs them.

## Glossary

| Term | Meaning |
|---|---|
| Adapter | The code that reads and writes one assistant's native config. |
| Adoption | Recording a hand-made, exactly matching resource into state without writing. |
| Archive | Where a finished change's records move: `changes/archive/` or `tasks/archive/`. |
| Candidate | The exact commit that was verified and will be delivered. |
| Cleanup | `onto cleanup` / `to cleanup`: run at close; archives abandoned records and removes clean worktrees and scratch of terminal changes, keeping branches. |
| Config root | The directory containing `homonto.toml`. |
| Coordinator | The `homonto` primary agent. |
| Delta spec | onto's per-change spec edit, merged into `specs/` at close. |
| Dispatcher | The `onto` or `to` skill that discovers state and routes to a phase skill. |
| Drift | A managed value changed on disk outside homonto. |
| Engine | A package providing a work model: `onto`, `to`, `no`. |
| Evidence token | An `onto set …` record the binary requires before a transition. |
| Generation | One lifetime of a change name, with its own `identity`. A name reused after archive or cleanup starts a new generation. |
| Harness | The coding assistant that loads a project's files: OpenCode, Claude Code or Antigravity. |
| Pending | Config edits not yet applied. |
| Project context | Optional user-owned Markdown docs (`domain.md`, `issue-tracker.md`, `triage-labels.md`) referenced from `AGENTS.md` for portable skills. |
| Projection | The files, links and settings homonto creates from declarations in `homonto.toml`. |
| Projector | The core component that loads `homonto.toml`, computes diffs, and applies managed links and settings. |
| Receipt | onto's record of how an archived change was integrated (`merge:`, `pr:`, `unchanged:`). |
| Skeptic | A read-only agent prompted to refute a verification claim. |
| Workflow (package) | A user-facing package such as `h`. |
| Workflow root | `[workflow] root`, the records directory. |
