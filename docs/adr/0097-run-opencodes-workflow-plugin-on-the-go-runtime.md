# Run OpenCode's workflow plugin on the Go runtime

- **Status:** Accepted
- **Date:** 2026-12-12
- **Amends:** [0095](0095-support-claude-code-as-an-experimental-harness.md)
  (two runtime implementations, the experimental label)

## Context

ADR 0095 shipped Claude Code with its own Go runtime (`internal/hostruntime`)
while OpenCode's `homonto-workflow` plugin kept a TypeScript implementation of
the same contracts: the GitHub draft lifecycle and its approval correlation,
the context text and continuation policy, worker permission handback and the
idle notifications. A parity test pinned only the context text. Every fix had
to be made twice, and ADR 0095 made a single implementation the condition for
Claude Code to leave its experimental status.

Claude Code has no in-process plugin runtime: tools come only from MCP servers
and events only from hook processes, so its side cannot change shape.
OpenCode's plugin is the only thing that sees OpenCode's session, permission
and question events, and it draws the panel.

## Decision

OpenCode's plugin becomes a relay to the same Go core Claude Code uses.

- **One runtime process per plugin instance.** The plugin starts
  `homonto runtime opencode --config <bound config>` once and talks to it in
  JSON-RPC over stdin and stdout, in both directions. The process holds the
  draft state, handback and notification history for every session of that
  OpenCode instance; each request names its session. A process that exits is
  started again on the next request, and its drafts are gone with it.
- **The core decides; the plugin observes and asks.** The core runs the
  workflow and host commands, validates every contract, renders context and
  panel text, correlates question events with drafts and turns snapshots into
  notifications. The plugin forwards OpenCode's events and tool calls, and the
  core asks the plugin back for each OpenCode permission and reports progress
  stages through it.
- **OpenCode's checks stay in the plugin.** The binding check, the session's
  project and workspace scope, the coordinator-only rule, the live tool
  context and OpenCode's permission service need OpenCode's own API and run
  before a request reaches the core.
- **Question dialects.** A draft's approval question has an OpenCode shape
  (one `question` call for up to ten items, or its form variant) and a Claude
  Code shape (`AskUserQuestion` batches of four). The core keeps one lifecycle
  and renders and correlates either dialect.
- **Not MCP on OpenCode.** OpenCode starts one MCP server process for all its
  sessions and its tool calls carry no session to the server, while drafts and
  approvals are per session. The relay carries the session with every call.

With one implementation, Claude Code is no longer experimental: plan, status
and doctor stop warning, and the guides drop the label.

## Consequences

The workflow runtime exists once, in Go, and both harnesses exercise it. The
TypeScript files that duplicated it (`github.ts`, `continuation.ts`,
`snapshot.ts`, `runner.ts`) and the Go-to-TypeScript parity test are gone;
their contract tests now run against the Go core. OpenCode's workflow plugin
needs the `homonto` binary on `PATH`, as it already did for snapshots.
Restarting the runtime process loses in-memory drafts, which then read as
unknown, the same as reloading the plugin did before.
