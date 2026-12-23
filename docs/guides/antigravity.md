# Antigravity (experimental)

Use Google Antigravity CLI 1.5.22 or later for `rootConversationId` and
`PostToolUse.result`. You can target `antigravity` alongside `opencode` and
`claude`. The plugin and runtime have offline compatibility tests. There is
also a [live dispatch probe](../agents/testing.md#antigravity-dispatch-lab)
for read-only workers. Approval dialogs still need manual verification.

## Quick start

```toml
harnesses = ["antigravity"]

[engines.to]
source = "builtin:to"
scope  = "project"

[subagents.engine.implementer.antigravity]
model = "Gemini Neon"
effort = "high"

[subagents.engine.reviewer.antigravity]
model = "Gemini Carbon"
effort = "medium"

[subagents.engine.explorer.antigravity]
model = "Gemini Hydrogen"
effort = "low"

[experts.database]
source = "builtin:database"
scope  = "project"
```

Run `homonto plan` and `homonto apply`. From the project root, check
`agy plugin validate .agents/plugins/homonto --json`. The CLI infers command
skill names from their directories and may warn about missing `name` fields.
Use `/hooks` in the session to check that the hooks loaded.
For consultation alone, omit the engine and role blocks. The coordinator, expert inventory
and policy hook work without the workflow server.

## What gets projected

- **Skills**: `.agents/skills/<name>` (`scope = "project"`) or `~/.gemini/config/skills/<name>` (`scope = "user"`).
- **User settings**: `[settings.antigravity]` into `~/.gemini/config/config.json`.
- **Runtime plugin** (`.agents/plugins/homonto/`):
  - `plugin.json`: declares the `homonto` plugin.
  - `hooks.json`: wires `SessionStart`, `PreInvocation`, `PreToolUse`, `PostToolUse`, and `Stop` to `homonto runtime hook --harness antigravity`.
  - `mcp_config.json`: starts `homonto runtime mcp --harness antigravity` (multi-session MCP server).
  - `rules/AGENTS.md`: coordinator instructions without touching your root `AGENTS.md`.
  - `skills/<command>/SKILL.md` and `agents/`: command skills and static agent definitions.

The adapter refuses to overwrite a conflicting file or prune a locally edited
one. Move the file aside, review the plan, and reapply. `homonto doctor` checks
the MCP command and arguments against the selected config.

## Runtime limits

- One MCP process owns the config socket. Multiple conversations can use it.
  A second process for the same config must wait until the first exits.
- `PreToolUse` supplies a single-use argument via `overwrite`. Without it,
  MCP calls fail. Do not enter a token manually.
- Use an installed `TypeName` with `invoke_subagent`. The CLI may send a
  single target or a `Subagents` batch. Mixing both forms or including an
  unlisted worker blocks the call. Dynamic definitions are disabled.
  When a child supplies no role, it can read project files and send
  messages only. This can block implementation; report the block to the
  coordinator rather than bypassing the worker policy.
- Approval requires an exact `ask_question` call and a structured response
  (`answers` keyed by question text). Unrecognized results cannot approve a
  publication. Never substitute a chat or shell confirmation.

## Models

Use the model's display name and a separate `effort` (`low`, `medium`, `high`
or `xhigh`) as in the quick start. Role defaults apply across `no`, `to`
and `onto`. An explorer without a model inherits the implementer's route;
a skeptic inherits the reviewer's. Override just one field for one engine:

```toml
[subagents.engine.to.implementer.antigravity]
effort = "medium"
```

The dispatch hook sends `Model = "Gemini Neon (Medium)"` to
`invoke_subagent`. You can also give the complete display name without
`effort`. Do not use a provider prefix, `#variant`, or `variant`.

`agy models` lists session models. The available worker models may be a
subset: `agy` 1.6.3 listed `Claude Sonnet 5.5 (Medium)` for the session
but rejected it for a worker in our Gemini session. Check the choices in
the tool error. Homonto does not substitute a different model.

For native automatic routing, set `model` to `inherit`, `flash_lite`,
`flash` or `pro` without `effort`. These are the only model tiers supported
in [static agent frontmatter](https://antigravity.google/docs/build-plugins).
Use `agy --model` for the coordinator.
