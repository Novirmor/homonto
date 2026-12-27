# Generic harness: Kilo, Crush, Pi and custom hosts

Use `generic` for best-effort installation of skills, commands, agent
definitions and runtime configuration. Choose **one preset per config**.
You can use it alongside OpenCode, Claude Code or Antigravity. Changing
the preset moves managed resources on the next `apply`.

## Quick start

```toml
harnesses = ["generic"]

[settings.generic]
preset = "pi"

[engines.to]
source = "builtin:to"
scope = "project"
```

Replace `pi` with `kilo` or `crush` as needed. Keep `generic` as the target.
Run `homonto plan`, `homonto apply` and `homonto doctor` in the project root.
The host CLI need not be installed to generate files.

## Preset paths

| Preset | Project root for resources | User root for resources | Command folder | Project MCP file | Server key |
|---|---|---|---|---|---|
| `kilo` | `.kilo/` | `~/.config/kilo/` | `commands/` | `.kilo/mcp.json` | `mcpServers.homonto` |
| `crush` | `.crush/` | `~/.config/crush/` | `commands/` | `crush.json` | `mcp.homonto` |
| `pi` | `.pi/` | `~/.pi/agent/` | `prompts/` | `.pi/mcp.json` | `mcpServers.homonto` |
| omitted | `.agents/` | `~/.config/homonto/generic/` | `commands/` | `.agents/mcp.json` | `mcpServers.homonto` |

`scope` selects the project or user root for `skills/<name>/`, command
Markdown and `agents/<name>.md`. When needed, `hooks.json` and `AGENTS.md`
go under the project resource root even for a user-scoped package. Older
Pi installs used the generic user root. Review the moves in `plan` before
applying. Set `user_*_dir` explicitly to keep your old paths.

Homonto merges only the server key shown above. Other servers and settings
survive updates, moves, removal and undo. A conflicting `homonto` entry
or an ambiguous duplicate key stops the plan. Hooks and rules are
whole files: choose dedicated paths if you already have your own.

## Check the installation

`doctor` checks the CLI on `PATH`, links, agent copies and the expected MCP,
hook and rules files. A best-effort warning means host loading and policy
enforcement are unverified. An MCP server can start successfully but still
refuse calls until the hook supplies the per-call binding.

- **Kilo:** inspect `kilo debug config` and `kilo debug skill`. A plugin
  must forward tool events and identify the acting agent.
- **Crush:** check the command palette for `project:` commands. Project
  `crushrc` can override `crush.json`. If you already use `.crush.json`,
  set `mcp_file = ".crush.json"` to merge into it. Crush 1.2.1 sends tool events for
  subagents without their role or ID. Do not register these events as if
  every caller were the coordinator.
- **Pi:** check `/skill:to`, `/to` and `/mcp` in a trusted project.
  An extension must load the agent definitions and relay hook events.

The three presets supply a hook manifest for your integration. They do
not install plugins, change trust settings or enable a full workflow.
Your integration must also load the coordinator rules if the host does
not read nested `AGENTS.md` files.

## Sharing presets

`preset = "pi"` is shorthand for `source = "builtin:pi"`. Choose one
selector. To share a host layout across projects, save the layout fields
as a flat TOML file, for example `presets/team.toml`:

```toml
cli = "team"
skills_dir = ".team/skills"
commands_dir = ".team/prompts"
agents_dir = ".team/agents"
mcp_file = ".team/mcp.json"
```

In the project's `homonto.toml`:

```toml
harnesses = ["generic"]

[settings.generic]
source = "local:presets/team.toml"
user_skills_dir = ".config/team/skills"
```

| Source | Reads |
|---|---|
| `builtin:kilo`, `builtin:crush`, `builtin:pi` | A TOML preset embedded in the binary |
| `local:presets/team.toml` or `local:presets/team` | A file or a directory containing `preset.toml`, inside the config root |
| `remote:https://example.org/team.tgz` | `preset.toml` at the verified archive root; also set `digest` as described in [remote sources](remote-sources.md) |

Omitted fields use the generic defaults. Inline settings in `homonto.toml`
override the preset. All paths refer to the consuming project or home,
never to the preset's directory. Presets accept only layout fields; keep
`source`, `digest`, `preset` and the `[settings.generic]` header out of the
preset file. A missing or invalid preset stops the plan.

## Custom hosts

Override any preset key or omit `preset` and describe a host directly.
Project paths are relative to the project. `user_*` paths are relative to
your home directory, without `~/`. Keep destinations within each scope
distinct and non-nested. `cli` is an executable name for `doctor` to
locate, not a command to run.

If only catalog content changes (for example, an agent's model), the
projection plan can be empty. `apply --snapshot` refuses a catalog-only
refresh because it cannot undo it. Use `homonto apply` for that refresh.

```toml
[settings.generic]
cli = "example"
skills_dir = ".example/skills"
commands_dir = ".example/prompts"
agents_dir = ".example/agents"
user_skills_dir = ".config/example/skills"
user_commands_dir = ".config/example/prompts"
user_agents_dir = ".config/example/agents"
mcp_file = ".example/mcp.json"
mcp_format = "mcpServers"
hooks_file = ".example/hooks.json"
hooks_format = "grouped"
rules_file = ".example/AGENTS.md"
```

`mcp_format` accepts `mcpServers` (command and args) or `mcp` (also sets
`type = "stdio"`). `hooks_format = "grouped"` keeps the `homonto-policy`
and `homonto-runtime` groups. For a compatible host that reads a dedicated
event registry automatically, set `hooks_file` to that registry and use
`hooks_format = "events"`. Each event maps directly to a list of command
handlers. Only use this when the consumer implements the protocol below,
including worker identity and argument replacement. Otherwise connect
the grouped manifest through an extension.

## Runtime and safety enforcement

When a runtime-enabled package (`onto`, `to`, or `h`) targets `generic`:

- `homonto runtime mcp --harness generic --config <path>` serves `homonto_status`,
  `homonto_handoff`, and (with `h`) GitHub draft tools over stdio.
- `homonto runtime hook --harness generic --config <path>` enforces each
  agent's `homonto_policy` on `PreToolUse` (read-only edit blocks, bash rules,
  directory scope, spawn allowlist, and coordinator-only `homonto_*` tools) and
  injects workflow context on `SessionStart` and `PreInvocation`.

### What the harness must send and honor

The hook reads one JSON object on stdin, in snake_case or camelCase:
`hook_event_name` (or `event`), `session_id`, `tool_name`, `tool_use_id`,
`tool_input`, `cwd`, and for subagents `agent_type` and `agent_id`. Use a stable
session ID and a unique tool use ID per call. Send the same IDs on `PreToolUse`
and `PostToolUse` (or `PostToolUseFailure`). Include the result in
`tool_response` on success. Its reply may contain:

- `decision`: `allow`, `ask`, or `deny`, with a `reason`. No output means allow.
- `overwrite`: arguments to merge into the tool call. `homonto_*` tools need
  this; without it the MCP server refuses the call.
- `systemMessage`: context to add to the session.

For publication approvals, report the question tool as `question`,
`ask_question` or `AskUserQuestion`. Pass the draft's `questions` unchanged
and return `{"answers":{"<exact question>":"<selected option>"}}` in
`tool_response`. Send `SessionEnd` when the session closes.

Checks fail closed for workers:

- An agent without a `homonto_policy` in the installed agents directory is denied
  every tool. This includes your own agents.
- A call with `agent_id` but no `agent_type` gets read-only access to the project.
- A worker may use only tools homonto recognizes. Other MCP tools are denied.

A call with neither field counts as the main session and is not limited by an
agent policy, so the harness must label its subagents.

## Task scope and dispatch

When the runtime serves the GitHub workflow it also exposes `homonto_scope`
to the coordinator. The coordinator declares entry, engine delegation, return
and completion. A new runtime starts idle. The runtime rejects workflow draft
calls outside workflow scope. Shared status and handoff reads remain available.
This routing signal does not authenticate a user or grant publication approval.

To enforce the same rule for workers, forward `PreToolUse` for every dispatch,
including batches, before starting children. Honor a denial and preserve the
session ID across calls. OpenCode uses its tool hook; Claude Code and
Antigravity relay pre-tool events. A host without a running relay, including a
disabled plugin, can only rely on instructions and static worker permissions
for this distinction. Projection alone cannot verify live enforcement.
