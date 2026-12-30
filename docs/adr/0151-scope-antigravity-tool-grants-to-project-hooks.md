# Scope Antigravity tool grants to project hooks

- **Status:** Accepted
- **Date:** 2026-12-30

## Context

Antigravity's `PreToolUse` decision `allow` still runs the default permission
check. Adding a global `mcp(homonto_homonto/*)` rule would also grant tools
in unrelated projects and include publication.

## Decision

Use `auto_approve` in the project hook for known non-publishing MCP calls
after the runtime binds them to the coordinator. Use it for direct Homonto
CLI commands only when the agent's shell policy allows them. Keep `force_ask`
for publication and require the separate native draft approval.

Merge explicit CLI permission lists by value as in ADR 0102. Retire the old
settings state without deleting files: ownership in `.gemini/config/config.json`
cannot establish ownership in `.gemini/antigravity-cli/settings.json`.

## Consequences

Explicit user rules still apply. New MCP tools need a deliberate grant.
Compound shell commands and sandbox elevation may still prompt. Users must
remove obsolete entries in the old file themselves.
