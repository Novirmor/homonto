# Support Claude Code as an experimental harness

- **Status:** Accepted
- **Date:** 2026-12-11
- **Amended by:** [0096](0096-declare-homontos-runtime-and-hud-as-plugins.md)
  (the runtime and HUD are `[plugins.claude.homonto]` and `[plugins.claude.hud]`);
  [0097](0097-run-opencodes-workflow-plugin-on-the-go-runtime.md) (OpenCode
  runs on the same Go runtime, so Claude Code is no longer experimental);
  [0101](0101-merge-homontos-claude-code-project-settings-with-yours.md)
  (homonto's permissions and hooks merge with yours in `.claude/settings.json`)
- **Design:** [`docs/harness-architecture.md`](../harness-architecture.md)

## Context

ADR 0082 plans a second harness. A complete Claude Code integration was
built on the `next` line (projection, a Go runtime served over MCP, hooks),
but `next` also carries other experiments and an older source layout. `main`
is the product line, so the integration is ported onto main's layout
(ADR 0093) on its own. It needs real use before homonto promises it.

## Decision

Claude Code ships as an **experimental** harness: its configuration, projected
files and runtime may change in any release, and plan, status and doctor say
so.

- **Enabling.** A top-level `harnesses` list fills every omitted `targets`;
  absent means OpenCode alone, so existing configs are unchanged.
  `[settings.claude]` goes to `~/.claude/settings.json`;
  `[subagents.<name>.claude]` takes a Claude Code model and an `effort`
  (Claude Code's counterpart of a variant, which is rejected). An agent
  without a model inherits the session's model, so Claude Code agents need no
  model routing.
- **Projection.** `internal/integrations/claude` links skills, commands and
  agents into `.claude/` (or `~/.claude/`). It renders each agent's `homonto:`
  intent as `disallowedTools`, `maxTurns` and a `homonto_policy` value holding
  the shell rules, record edit denies and spawn list. The config root's
  `.claude/settings.json` holds homonto's hooks, the coordinator's runtime-tool
  permissions and `agent: homonto`. `.mcp.json` holds only the `homonto`
  server; users keep their own settings in `settings.local.json`.
- **Runtime in the binary.** `homonto runtime mcp` serves the workflow tools,
  worker handback, context rendering and the GitHub draft lifecycle.
  Approval is the coordinator's own `AskUserQuestion` call, correlated by
  `tool_use_id`. `homonto runtime hook` enforces the coordinator-only tools
  and the running agent's policy, injects context at session start and
  compaction, and relays events over a private per-session Unix socket.
- **Doctrine names both harnesses.** Skills, commands and agents name each
  tool for both harnesses ("the native question tool (OpenCode's `question`,
  Claude Code's `AskUserQuestion`)"), because workers never see injected
  session context. A catalog test fails when a file names one harness's tool
  without the other's. The session-start context still opens with a short
  name map for the coordinator.
- **OpenCode unchanged.** The OpenCode TypeScript plugin keeps its own
  implementation of the same contracts. A parity test pins the continuation
  policy and context text to the plugin byte for byte; the publication
  lifecycle carries main's v0.37.3 fixes.

## Consequences

Two implementations of the workflow runtime now exist. That departs from
ADR 0082's single runtime core and stays acceptable only while Claude Code is
experimental. Before it leaves that status, OpenCode moves onto the Go core.
The capability declarations and tiers ADR 0082 describes are also not built
yet; the experimental label stands in for a tier.

Feature parity with OpenCode is the target. Each OpenCode behavior maps to
the closest Claude Code mechanism: per-request context becomes a per-prompt
refresh when it changed; idle toasts become a `systemMessage` on `Stop`;
ten-item drafts become `AskUserQuestion` batches of four, each correlated
with its own call; per-agent directory rules come from one shared scope
computation and are enforced by the hook; the permission observer and the
status panel become opt-in options of the `homonto` plugin (ADR 0096). The status line
runs the user's own `~/.claude` status line first and adds homonto's row, but
the project setting still takes the status line over, so it is never on by
default.

What remains different follows from Claude Code, within the honest-agent
model (ADR 0021):

- Shell rules are evaluated on the raw command, as OpenCode does.
- A worker's permission answer is not reported, so a prompt whose tool never
  ran before the worker stopped is handed back as refused.
- `claude -p` cannot ask, so publication there stays pending.
- Context accumulates in the conversation instead of being rebuilt per
  request; the status line is one row, not a panel.

Each tool call runs one short `homonto` process for the policy hook. Claude
Code starts project MCP servers and hooks only in a trusted folder, so the
user trusts the config root once.
