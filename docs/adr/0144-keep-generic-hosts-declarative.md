# Keep generic hosts declarative

- **Status:** Accepted
- **Date:** 2026-12-27

## Context

Kilo and Pi discover `mcpServers` in project files. Crush reads `mcp` in
the same file as other settings. A path-only preset (ADR 0143) cannot cover
both layouts, and replacing that file would discard user configuration.
None of these hosts loads the complete generic hook protocol unaided.

## Decision

Keep dedicated adapters for OpenCode, Claude Code and Antigravity. Other
hosts share one `generic` target and state partition. One profile per config
selects project and user paths, CLI name and reusable JSON formats. Users
can express a profile in TOML without shipping another adapter. Builtin,
local and remote presets use the same flat schema. Resolve remote presets
alongside packages through the pinned cache (ADR 0013) before planning.
Only the consuming config can select a source or override its fields;
presets cannot import other presets.

Project all requested resources even when the host is absent. Stop planning
on ownership conflicts. Track just the `homonto` server in shared MCP files,
including during snapshot recovery. Generate a dedicated hook manifest;
use direct event registration only for consumers that already implement
the protocol and identify workers. Report file readiness separately from
workflow enforcement.

## Consequences

Changing presets moves the installation. Teams cannot target two generic
profiles at once. The CLI can check files offline, but loading agents,
mapping tool events and honoring hook decisions still depend on the host
or a user-supplied extension. A discovery test does not certify a workflow.
