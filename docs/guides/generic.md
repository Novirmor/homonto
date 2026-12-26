# Generic harness — `generic` (including `pi`)

The `generic` harness projects portable Markdown/YAML skills, commands/prompts,
subagents, `mcp.json`, `hooks.json`, and `AGENTS.md` into configurable project
directories. Use it to run homonto workflows on coding assistants without a
built-in harness adapter, such as `pi`.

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

## Default layout & custom paths

Without `preset`, `generic` projects under `.agents/` (`.agents/skills`,
`.agents/commands`, `.agents/agents`, `.agents/mcp.json`, `.agents/hooks.json`,
`.agents/AGENTS.md`). Any key can be overridden individually with a relative
path inside the project root:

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
