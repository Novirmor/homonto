# How homonto fits together

homonto does two separate jobs:

1. **It installs things.** You list commands, skills and agents in
   `homonto.toml`. `homonto apply` writes them into the files your coding
   assistant reads.
2. **It ships things worth installing.** The binary carries a catalog of
   ready-made packages: engines that change code, commands for tickets and
   pull requests, and domain experts.

You can use the first without the second.

## The pieces

| Piece | What it is | Examples |
|---|---|---|
| **Assistant** (or *harness*) | The program that runs your agents | OpenCode, Claude Code, Antigravity |
| **`homonto.toml`** | The list of what to install, for which assistants | `[engines.to]`, `[commands.handoff]` |
| **Engine** | A method for changing code | `no`, `to`, `onto` |
| **`h`** | Commands for planning, tickets and GitHub pull requests | `/h-spec`, `/h-review-pr` |
| **Expert** | Domain advice and review | `architecture`, `database` |
| **Coordinator** | The agent you talk to. It hands work to specialists. | `homonto` |

An engine changes code. `h` deals with the work around the code. An expert
gives an opinion. You can install any combination.

## Engines, `h` and experts

homonto calls each of these a **package**: a set of skills, commands and
agents that belong together. Declaring one table installs the whole set.

| Package kind | Table | Built in | What you get |
|---|---|---|---|
| Engine | `[engines.<name>]` | `no`, `to`, `onto` | Plan, implement, review and verify a change |
| Workflow | `[workflows.<name>]` | `h` | Design discussions, specs, tickets, root cause analysis, PR review |
| Expert | `[experts.<name>]` | `architecture`, `ui-ux`, `database`, `security` | An analyst and a reviewer for one domain |

These guides say **engine** for `no`, `to` and `onto`, and **`h`** for the
one built-in workflow package. In the config, the similar-looking
`[workflow]` table (singular) sets where engines store their records.

The three kinds meet in one place. `/h-resolve-ticket` implements a ticket,
so it needs an engine to do the coding:

```text
/h-resolve-ticket APP-123
   │
   ├─ h        reads the ticket, researches it, delivers the result
   ├─ engine   plans, implements, reviews and verifies the change
   └─ expert   advises, if you installed one and the task calls for it
```

Every other `h` command works without an engine, and every engine works
without `h`. [Choose an engine](workflows.md) ·
[Use the `h` commands](h-workflow.md) · [Consult an expert](experts.md)

## The coordinator and the specialists

Installing `to`, `onto`, `h` or an expert also installs one agent named
`homonto`, the **coordinator**. The `/to`, `/onto` and `/h-*` commands run in
it. The coordinator talks to you, records progress, commits and publishes. It
gives bounded assignments to specialists and checks what they return:

| Specialists | Edit files? | How many at once |
|---|---|---|
| Implementers | Yes | One per checkout |
| Explorers, reviewers, skeptics, analysts | No | As many as the work needs |

`/no` is the exception: it runs in whichever agent you're using.
For the full rules, see [how engines run a task](engine-rules.md).

## From `homonto.toml` to your assistant

```text
homonto.toml ──plan──▶ differences ──apply──▶ assistant files
```

| Command | What it does |
|---|---|
| `homonto plan` | Shows what would change. Writes nothing. |
| `homonto apply` | Shows the same differences, asks, then writes. |
| `homonto status` | Reports edits made outside homonto and config you haven't applied. |
| `homonto doctor` | Checks the environment, links and tools. |

homonto manages only the settings and files it wrote. Your own settings in
`opencode.jsonc` survive each apply, and removing a declaration removes only
what homonto installed for it. Your own MCP servers, skills and commands
[stay in the assistant's files](configuration.md#bring-your-own-mcp-servers-skills-and-commands).

You share `homonto.toml` through Git, but each clone keeps its own catalog
and apply history in `.homonto/`. That is why a fresh clone needs
`homonto apply` once. See [projection and state](projection-and-state.md) for
paths, drift and undo.

## Sources

Each declaration names where its content comes from:

| Source | Meaning |
|---|---|
| `builtin:<name>` | The [catalog](catalog.md) inside the binary. After upgrading the binary, run `homonto update`. |
| `local:<name>` | Your own agent under `homonto/`, or a package path relative to `homonto.toml` |
| `remote:<url>` | A downloaded archive [pinned by digest](remote-sources.md) |
| `external:<agent-id>` | An agent you already manage, registered as an expert. homonto installs nothing. |

## Scope

`scope = "project"` installs into the repository. `scope = "user"` installs
for all projects you open with that assistant. Skills, commands and packages
must state a scope; agents default to `project`.

| Assistant | Project files | User files |
|---|---|---|
| OpenCode | `.opencode/` | `~/.config/opencode/` |
| Claude Code | `.claude/` | `~/.claude/` |
| Antigravity | `.agents/` | `~/.gemini/config/skills/` for user skills |

Some integrations write elsewhere too. Claude Code, for example, reads its
project MCP server from `.mcp.json`.

OpenCode 2 is the default target. Set
[`harnesses`](configuration.md#general-rules) at the top of `homonto.toml` to
choose others:

```toml
harnesses = ["opencode", "claude"]
```

## Records and state

`to` and `onto` each come with a binary of the same name. The binary tracks
which phase a change is in and refuses to skip a required step. Agents never
edit that state by hand. The optional `no` binary routes session steps without
recording workflow state. `h` and the experts need no separate binary.

Both engines store their records in the repository, under `docs/` unless you
change [`[workflow] root`](configuration.md#workflow-records--workflow):

```text
docs/
├── tasks/      to:   one folder per change, plus archive/
├── changes/    onto: one folder per change, plus archive/
├── specs/      onto: current specifications
├── adr/        onto: accepted decisions
└── guides/     onto: user guides that a change must keep current
```

To coordinate several repositories or keep records in their own repository,
see [workspaces](workspaces.md).
