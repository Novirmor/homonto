# Claude Code (experimental)

homonto can project the same packages onto Claude Code as onto OpenCode, in
Claude Code's own formats ([ADR 0095](../adr/0095-support-claude-code-as-an-experimental-harness.md)).
Support is **experimental**: configuration, projected files and runtime
behavior may change in any release, and `plan`, `status` and `doctor` say so.
OpenCode remains the supported harness. Verified against Claude Code 2.1.

## Turn it on

```toml
harnesses = ["opencode", "claude"]   # or ["claude"] alone

[engines.to]
source = "builtin:to"
scope = "project"

[subagents.to-reviewer.claude]
model = "opus"                       # optional: alias or model id
```

`harnesses` fills every declaration that has no `targets` of its own. Without
it, nothing changes: declarations go to OpenCode alone. A declaration can
still name its own `targets = ["claude"]`.

A Claude Code agent without a `[subagents.<name>.claude]` model inherits the
session's model. The block takes a `model` (an alias such as `sonnet`, `opus`,
`haiku` or `inherit`, or a model id such as `claude-sonnet-5-5`), `steps`
(rendered as `maxTurns`) and `bash_allow_add`; `variant` and `effort` are
OpenCode-only and rejected.

## What apply writes

| Where | What |
|---|---|
| `.claude/skills/`, `.claude/commands/`, `.claude/agents/` (or `~/.claude/…` for `scope = "user"`) | Links to the materialized catalog; agents rendered for Claude Code |
| `~/.claude/settings.json` | Your `[settings.claude]` keys |
| `.claude/settings.json` in the config root | homonto's hooks, the coordinator's runtime-tool permissions, `enabledMcpjsonServers` and `agent` (the session runs as the `homonto` coordinator) |
| `.mcp.json` in the config root | The `homonto` server (`homonto runtime mcp`) |

homonto owns those project-settings keys and overwrites them visibly in plan.
Put your own project rules in `.claude/settings.local.json` or your user
settings; Claude Code merges them. In `.mcp.json` homonto owns only
`mcpServers.homonto`; your own servers are never read, rewritten or removed.

The runtime and hooks are installed when `onto`, `to` or `h` targets Claude
Code. The `no` engine gets only the policy hook that enforces its agents'
shell rules. `homonto` must be on `PATH` for Claude Code to start them;
`homonto doctor` checks both the server entry and `PATH`.

Claude Code plugins and marketplaces are bring-your-own:
`[plugins.claude]` and `[marketplaces.claude]` are rejected.

## Trust the config root

Claude Code loads a project's hooks and starts its `.mcp.json` servers only in
a folder you trust. Start `claude` in the config root once and accept the
trust prompt; until then `claude mcp list` shows the `homonto` server as
pending approval. homonto never trusts a folder for you.

## How guarantees are kept

- **Agent limits.** Rendered agent frontmatter carries `model`,
  `disallowedTools` (read-only agents lose edit tools; agents without shell,
  network, dialogs or workers lose those tools; every agent but the
  coordinator loses homonto's runtime tools) and `maxTurns`.
- **Shell rules, spawn lists, record edit denies.** These ride in each agent's
  `homonto_policy` value. homonto's `PreToolUse` hook evaluates them for the
  running agent with the same last-match-wins rules OpenCode applies.
- **Coordinator-only tools.** `mcp__homonto__*` tools are denied to every
  worker and to a session running as another agent.
- **Context.** At startup, resume, `/clear` and after compaction the hook
  injects a short map from the doctrine's OpenCode tool names to Claude
  Code's, the continuation policy and the workflow snapshot. Mid-session,
  `homonto_status` reads the snapshot.
- **Publication.** `homonto_github_draft` returns `AskUserQuestion`
  arguments. Only the coordinator's own call with exactly those arguments,
  answered by you, approves an item; a pre-answered question is denied.
  Publication also asks through Claude Code's permission prompt.
- **Worker permission blocks.** A worker's prompt whose tool never ran
  before the worker stopped is handed back to the coordinator as refused.

## Known gaps

- A `claude` session not started in the config root carries no homonto
  policy or runtime.
- Writer agents may read workflow records; reads outside the project follow
  Claude Code's own permission rules rather than per-agent directory grants.
- A draft holds at most four items (one question each). `claude -p` has no
  `AskUserQuestion`, so a decision there is reported pending.
- There is no status panel, and context refreshes only at the events above.
- Every tool call the hook matches runs one short `homonto` process.
