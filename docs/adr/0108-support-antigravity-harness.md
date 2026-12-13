# Support Antigravity as a native harness

- **Status:** Accepted
- **Date:** 2026-12-13
- **Design:** [`docs/harness-architecture.md`](../harness-architecture.md)

## Context

ADR 0082 planned Antigravity (`agy`) as a harness candidate, initially assumed to start at the projection tier. Antigravity's customization system supports project-scoped plugins (`.agents/plugins/<name>/` with `plugin.json`, `mcp_config.json`, `hooks.json`, and `rules/AGENTS.md`), skills (`.agents/skills/`), lifecycle hooks (`SessionStart`, `PreInvocation`, `PreToolUse`, `PostToolUse`, `Stop`), `ask_question`, and dynamic subagents (`define_subagent` / `invoke_subagent`).

## Decision

Antigravity ships as an experimental harness (`harnesses = ["antigravity"]`) running on the shared Go workflow runtime (`internal/hostruntime`):

- **Project plugin projection.** `internal/integrations/antigravity` projects skills into `.agents/skills/` (or `~/.gemini/config/skills/`), user settings into `~/.gemini/config/config.json`, and the runtime bundle into `.agents/plugins/homonto/` (`plugin.json`, `hooks.json`, `mcp_config.json`, `rules/AGENTS.md`, `commands/`, `agents/`). Because Antigravity discovers `.agents/plugins/` automatically without a marketplace and only loads project MCP servers from plugins, this avoids modifying user-owned `AGENTS.md` or `~/.gemini/config/mcp_config.json`.
- **Multi-session MCP runtime.** `homonto runtime mcp --harness antigravity` runs in multi-session mode (`MultiSession: true`) listening on a config-scoped Unix socket (`ConfigSocketPath`) and routing `conversationId` from `PreToolUse` and lifecycle hooks, following OpenCode's single-server multi-session pattern (ADR 0097).
- **Question dialect and transcript correlation.** `DialectAntigravity` formats draft approvals for `ask_question`. Because Antigravity's `PostToolUse` hook does not receive tool output on stdin, `homonto runtime hook --harness antigravity` extracts the user's answer for `toolCall.id` from `transcriptPath`, failing closed (`declined`) if missing or unreadable.
- **Worker limits in two layers.** Rendered agent definitions carry `enable_write_tools`, `enable_mcp_tools` (`false` for all workers), and `enable_subagent_tools`, paired with `PreToolUse` policy enforcement (`AntigravityPolicy`).
- **Strict protojson hooks.** `homonto runtime hook --harness antigravity` speaks Antigravity's camelCase protojson contract and debounces `PreInvocation` context injection to `invocationNum == 0` on digest changes.

## Consequences

OpenCode 2, Claude Code, and Antigravity all run on the single Go workflow runtime (`internal/hostruntime`). Antigravity's `PreToolUse` workspace hooks fail open on malformed output or crash, so worker MCP isolation relies on `enable_mcp_tools: false` at `define_subagent` time as well as the hook check. Live end-to-end `compat` execution requires the `agy` binary on `PATH`.
