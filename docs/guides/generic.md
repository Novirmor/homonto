# Generic harness — `generic` (including `pi`)

The `generic` harness projects portable Markdown/YAML skills, commands/prompts,
subagents, `mcp.json`, `hooks.json`, and `AGENTS.md` into configurable project
directories. The `pi` preset selects paths only. To run a workflow, your host
or an extension must load the projected agents, start the MCP server and
implement the hook contract below. `homonto apply` does not install a Pi
extension. A successful projection alone does not enforce agent policies.

## Quick start (`pi` preset)

```toml
harnesses = ["generic"]

[settings.generic]
preset = "pi"

[engines.to]
source = "builtin:to"
scope = "project"
```

Run `homonto plan` and `homonto apply` in the project root. With `preset = "pi"`,
homonto projects:

- Skills: `.pi/skills/<name>/`
- Commands/prompts: `.pi/prompts/<name>.md`
- Agents: `.pi/agents/<name>.md` (with `homonto_policy` in YAML frontmatter)
- MCP config: `.pi/mcp.json` (`homonto runtime mcp --harness generic`)
- Hooks config: `.pi/hooks.json` (`homonto runtime hook --harness generic`)
- Coordinator rules: `.pi/AGENTS.md`

With `scope = "user"`, skills, commands and agents go under
`~/.config/homonto/generic/{skills,commands,agents}` instead. MCP, hooks and
coordinator rules stay in the project.

## Default layout & custom paths

Without `preset`, `generic` projects under `.agents/` (`.agents/skills`,
`.agents/commands`, `.agents/agents`, `.agents/mcp.json`, `.agents/hooks.json`,
`.agents/AGENTS.md`). Any key can be overridden individually with a relative
path inside the project root. Keep the six paths distinct and non-nested.
Homonto owns the entire generated MCP, hooks and rules files. Use dedicated
paths if your host already has its own files. Changing the layout relocates
managed files on the next apply; resolve local edits before moving them.

If only catalog content changes (for example, an agent's model), the
projection plan can be empty. `apply --snapshot` refuses a catalog-only
refresh because it cannot undo it. Use `homonto apply` for that refresh.

```toml
[settings.generic]
skills_dir = ".pi/skills"
commands_dir = ".pi/prompts"
agents_dir = ".pi/agents"
mcp_file = ".pi/mcp.json"
hooks_file = ".pi/hooks.json"
rules_file = ".pi/AGENTS.md"
```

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
