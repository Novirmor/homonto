# Declare homonto's runtime and HUD as plugins on every harness

- **Status:** Accepted
- **Date:** 2026-12-12
- **Amends:** [0095](0095-support-claude-code-as-an-experimental-harness.md)
  (`[plugins.claude]`, `[integrations.claude]`)

## Context

ADR 0095 rejected `[plugins.claude]` and configured Claude Code's runtime
under `[integrations.claude]`, while OpenCode's runtime sat under
`[integrations.opencode]` and its plugins under `[plugins.opencode]`. The same
add-on had two names and two config shapes. Claude Code's own plugin system
needs a marketplace and a separate `claude plugin install` step: settings
alone register nothing (checked against Claude Code 2.1.345), and every plugin
component is prefixed with the plugin's name (`/homonto:onto`).

## Decision

homonto ships two plugins of its own, under the same names on every harness,
declared as `[plugins.<harness>.homonto]` and `[plugins.<harness>.hud]`:

- **`homonto`** is the workflow runtime: OpenCode's `homonto-workflow`
  plugin, Claude Code's hooks, MCP server and coordinator session. It is on
  by default whenever `onto`, `to` or `h` targets the harness; declaring it
  with `enabled = false` turns it off. On Claude Code its `config` takes
  `status_line` and `permission_suggestions`.
- **`hud`** is the heads-up display, projected only when declared. It is a
  placeholder: OpenCode gets a panel and Claude Code a status line row, both
  showing `homonto hud (preview)`.

homonto projects both itself, in the config root's project files: links in
`.opencode/plugins/`, keys in `.claude/settings.json` and `.mcp.json`. They are
not Claude Code plugin packages and need no marketplace, so command names keep
no prefix and agents stay rendered per project. The declaration name is the
plugin, so `source` may be omitted.

`[plugins.claude]` accepts nothing else and `[marketplaces.claude]` stays
rejected: other Claude Code plugins are installed with Claude Code's own
tools, and homonto never touches `enabledPlugins`. `[integrations.claude]` is
removed before release. `[integrations.opencode] workflow_context` keeps
working on OpenCode; declaring it and `[plugins.opencode.homonto]` with
different values fails at load.

## Consequences

One name per add-on across harnesses, and the HUD has a place to grow on both
before its design exists. homonto still does not manage third-party Claude
Code plugins; that would need marketplace handling and an install step this
decision avoids. OpenCode keeps accepting npm plugins and
`permission-observer` in `[plugins.opencode]`.
