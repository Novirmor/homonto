# Antigravity

homonto supports Google Antigravity (`agy`) natively via `harnesses = ["antigravity"]` (or alongside `"opencode"` and `"claude"`).

## Quick start

```toml
harnesses = ["antigravity"]

[engines.to]
source = "builtin:to"
scope  = "project"
```

Run `homonto plan` and `homonto apply`.

## What gets projected

- **Skills**: `.agents/skills/<name>` (`scope = "project"`) or `~/.gemini/config/skills/<name>` (`scope = "user"`).
- **User settings**: `[settings.antigravity]` into `~/.gemini/config/config.json`.
- **Runtime plugin** (`.agents/plugins/homonto/`):
  - `plugin.json`: declares the `homonto` plugin.
  - `hooks.json`: wires `SessionStart`, `PreInvocation`, `PreToolUse`, `PostToolUse`, and `Stop` to `homonto runtime hook --harness antigravity`.
  - `mcp_config.json`: starts `homonto runtime mcp --harness antigravity` (multi-session MCP server).
  - `rules/AGENTS.md`: coordinator instructions without touching your root `AGENTS.md`.
  - `commands/` and `agents/`: rendered workflow commands and agent policy definitions.

## Models

`[subagents.<name>.antigravity]` accepts `model` (`inherit`, `flash_lite`, `flash`, `pro`). `variant` and `effort` are rejected.
