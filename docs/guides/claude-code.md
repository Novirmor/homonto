# Claude Code

Run homonto's engines, `h` commands and experts in Claude Code.
This guide covers Claude Code 2.1.

## Turn it on

Install [homonto and to](installation.md#homonto-and-to). In a new Git
project, run `homonto init` and put this in `homonto.toml`:

```toml
harnesses = ["claude"]

[engines.to]
source = "builtin:to"
scope = "project"
```

From the directory containing `homonto.toml`, run:

```sh
homonto plan
homonto apply
homonto status
```

Confirm the apply. Expect `No drift.` and a command at
`.claude/commands/to.md`. Start `claude` in the project and
[trust the config root](#trust-the-config-root) to load the hooks and
the homonto MCP server. If the tools don't appear, see
[Claude Code troubleshooting](troubleshooting.md#claude-code).

### Choose models

The example above lets workers inherit your session model. To choose a
different model for review, add this block and run `homonto apply` again:

```toml
[subagents.to-reviewer.claude]
model = "opus"
```

A Claude Code agent without a `[subagents.<name>.claude]` model inherits the
session's model. The block takes a `model` (an alias such as `sonnet`, `opus`,
`haiku` or `inherit`, or a model id such as `claude-sonnet-5-5`), an `effort`
(`low`, `medium`, `high`, `xhigh` or `max`; Claude Code's counterpart of
OpenCode's `variant`, which is rejected here), `steps` (rendered as
`maxTurns`) and `bash_allow_add`. As on OpenCode, `no-skeptic` without its
own model inherits `no-reviewer`'s model and effort.

### Use Claude Code and OpenCode together

Put both at the top of a config that already declares the
[OpenCode agent models](configuration.md#agent-models--subagentsnameopencode):

```toml
harnesses = ["opencode", "claude"]
```

`harnesses` applies to each declaration without its own `targets`. If you omit
it, declarations go to OpenCode alone. To install one item only on Claude Code,
set `targets = ["claude"]` on it.

Both assistants get the same skills, commands and agents. On Claude Code the
session itself runs as the coordinator when `to`, `onto`, `h` or an expert is
installed.

## What apply writes

Claude Code and OpenCode use the [same runtime](../adr/0097-run-opencodes-workflow-plugin-on-the-go-runtime.md).
The [Claude Code integration](../adr/0095-support-claude-code-as-an-experimental-harness.md)
uses Claude's native configuration files:

| Where | What |
|---|---|
| `.claude/skills/`, `.claude/commands/`, `.claude/agents/` (or `~/.claude/…` for `scope = "user"`) | Links to the materialized catalog; agents rendered for Claude Code |
| `~/.claude/settings.json` | Your `[settings.claude]` keys |
| `.claude/settings.json` in the config root | homonto's hooks, the coordinator's runtime-tool permissions, `enabledMcpjsonServers`, `agent` (the session runs as the `homonto` coordinator) and, with `status_line` or `hud`, `statusLine` |
| `.mcp.json` in the config root | The `homonto` server (`homonto runtime mcp`) |

Your own permissions and hooks in `.claude/settings.json` stay: homonto adds
its entries after yours and, when it removes them, takes out only its own
([ADR 0102](../adr/0102-track-claude-project-settings-by-value.md)).
This includes your own rules about homonto's tools. If your project already
sets a different `agent` or `statusLine`, resolve that conflict before
applying, or disable the corresponding plugin or status line. Pre-existing
matching entries stay in place on removal. In `.mcp.json` homonto owns only `mcpServers.homonto`; your own
servers are never read, rewritten or removed.

The runtime and hooks are installed when `onto`, `to` or `h` targets Claude
Code. The `no` engine gets only the policy hook that enforces its agents'
shell rules and directory scope. `homonto` must be on `PATH` for Claude Code to start them;
`homonto doctor` checks both the server entry and `PATH`.

`[plugins.claude]` takes only homonto's own two plugins, below. Install
other Claude Code plugins with `claude plugin install`; homonto never reads or
changes your `enabledPlugins`. `[marketplaces.claude]` is rejected: homonto's
plugins need no marketplace.

## homonto's plugins

The same two plugins as on OpenCode
([ADR 0096](../adr/0096-declare-homontos-runtime-and-hud-as-plugins.md)),
projected into the config root's `.claude/settings.json` and `.mcp.json`:

```toml
[plugins.claude.homonto]   # the homonto runtime; on by default with onto, to or h
enabled = true             # false keeps only the policy hook
config = { status_line = false, permission_suggestions = false }

[plugins.claude.hud]       # the heads-up display: a placeholder for now
```

- `homonto` is the runtime described below: hooks, the `homonto` MCP server
  and the coordinator session. It needs `onto`, `to` or `h` targeting Claude
  Code; `plan` warns when it is declared without one.
- `status_line` adds a row to the status line: the active changes
  with their phase and task counts, and the health findings.
- `permission_suggestions` matches OpenCode's permission-observer: after you
  approve the same exact shell command twice for one agent, never refusing
  it, homonto shows a reviewed `bash_allow_add` snippet for that agent's
  `[subagents.<name>.claude]` block. Nothing is written.
- `hud` adds the row `homonto hud (preview)` to the status line, with or
  without an engine or `h`.

With `status_line` or `hud`, homonto projects `homonto runtime statusline`.
It first runs the status line from your own `~/.claude/settings.json` (a HUD
such as claude-hud) with the same input and prints its rows, then adds
homonto's. Both are opt-in because the project setting takes the status line
over.

## Trust the config root

Claude Code loads a project's hooks and starts its `.mcp.json` servers only in
a folder you trust. Start `claude` in the config root once and accept the
trust prompt; until then `claude mcp list` shows the `homonto` server as
pending approval. homonto never trusts a folder for you.

## How guarantees are kept

- **Agent limits.** Rendered agent frontmatter carries `model`,
  `disallowedTools` (read-only agents lose edit tools; agents without shell
  lose `Bash` and `Monitor`; agents without network, dialogs or workers lose
  those tools; every agent but the coordinator loses homonto's runtime tools)
  and `maxTurns`.
- **Shell rules, spawn lists, directory scope.** These ride in each agent's
  `homonto_policy` value. homonto's `PreToolUse` hook evaluates them for the
  running agent with the same rules OpenCode renders: last-match-wins shell
  rules (for `Bash` and `Monitor` commands; a WebSocket `Monitor` runs none
  and is left to Claude Code), and, outside the project, only the declared
  repositories and worktrees, installed skills and engine records (never
  records for writers). Writers may not edit records inside the project
  either. An agent with a spawn list may also dispatch Claude Code's built-in
  `web-fetch` agent unless its network access is denied; a `web-fetch.md`
  agent of your own in the project or user agents directory removes that
  exception.
- **Temporary files.** Use the workspace [`[tmp]` directory](configuration.md#scratch-directory--tmp)
  for files that Claude Code's `Read`, `Write`, `Edit`, `Glob`, or `Grep` will
  use. Claude Code's own session scratchpad may be outside the allowed roots.
  When homonto refuses an out-of-scope file call from the coordinator, the
  denial points to the workspace scratch directory if it is in scope. Declare
  `[tmp]` and run `homonto apply` to create it; a bare `[tmp]` uses `.tmp`.
- **Coordinator-only tools.** `mcp__homonto__*` tools are denied to every
  worker and to a session running as another agent. When Claude Code omits
  `agent_type` on the main thread, the hook uses the configured coordinator's
  shell and directory rules. A worker never inherits them by omission.
- **Questions.** The coordinator uses `AskUserQuestion` for every required
  answer, including clarifications and yes/no choices. A dismissed dialog
  leaves the decision pending. Tool permission cannot approve a draft.
- **Context.** At startup, resume, `/clear` and after compaction the hook
  injects a short map from OpenCode's tool names to Claude Code's, the
  continuation policy, a snapshot of active changes and the session's
  GitHub draft state. Each prompt re-injects them when they changed since,
  as OpenCode refreshes them on every request.
- **Notifications.** When a turn ends, the hook shows the same
  notifications OpenCode shows on idle: a change whose status, phase, tasks
  or health moved, a change that disappeared, new health findings.
- **Publication.** Drafts hold up to ten items, as on OpenCode.
  `homonto_github_draft` returns `questionBatches`: `AskUserQuestion`
  arguments of at most four questions each. Only the coordinator's own call
  with exactly one batch's arguments, answered by you, approves that batch's
  items; a pre-answered question is denied. Publication also asks through
  Claude Code's permission prompt.
- **Worker permission blocks.** A worker's prompt whose tool never ran
  before the worker stopped is handed back to the coordinator as refused.

## Remaining differences

These follow from Claude Code itself:

- Claude Code reports a worker's permission prompt but not your answer, so a
  prompt whose tool never ran before the worker stopped is handed back as
  refused. OpenCode reports the answer.
- `claude -p` has no `AskUserQuestion`, so a decision there is reported
  pending.
- Context is added to the conversation when it changes instead of being
  rebuilt for every request, and the status line replaces OpenCode's
  scrollable panel; `homonto_status` reads the full snapshot.
- A session runs homonto's policy only when started in the config root,
  as OpenCode loads its project plugin only there.
- Every file, shell and dispatch call runs one short `homonto` process for
  the policy hook.
