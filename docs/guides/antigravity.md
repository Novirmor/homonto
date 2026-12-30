# Antigravity (experimental)

Use `agy` with the project plugin to run homonto's engines, `h` commands and experts. Start with
[`to` and the session model](#quick-start), [pick a model for each role](#models),
or [share role defaults across two engines](examples.md#two-engines-on-antigravity).

Install [homonto and the binary for your engine](installation.md) and Google
Antigravity CLI 1.5.22 or later. Named worker models (below) were verified on
`agy` 1.6.3 and depend on how that version dispatches; use it or later for
them. You can include `antigravity` alongside `opencode` and `claude` in
`harnesses`.

## Quick start

Install [homonto and to](installation.md#homonto-and-to). In a new Git
repository, run `homonto init` and put this in `homonto.toml` to use
the session model:

```toml
harnesses = ["antigravity"]

[engines.to]
source = "builtin:to"
scope  = "project"
```

From the repository root:

```sh
homonto plan
homonto apply
homonto status
agy plugin validate .agents/plugins/homonto --json
```

Confirm the apply. Expect `No drift.` and a plugin at
`.agents/plugins/homonto/`. Check the validator output for errors or
[warnings about skill names](troubleshooting.md#antigravity).

Start `agy` in the project. In the session, use `/hooks` to check that
homonto's hooks loaded. For a first read-only task, try:

```text
Ask to-explorer to read README.md and summarize the setup steps. Do not edit files.
```

## Models

Replace the minimal `homonto.toml` with this one to give the implementer
more reasoning effort than the explorer and add a database expert:

```toml
harnesses = ["antigravity"]

[engines.to]
source = "builtin:to"
scope  = "project"

[subagents.engine.implementer.antigravity]
model  = "Gemini Neon"
effort = "high"

[subagents.engine.reviewer.antigravity]
model  = "Gemini Carbon"
effort = "medium"

[subagents.engine.explorer.antigravity]
model  = "Gemini Hydrogen"
effort = "low"

[experts.database]
source = "builtin:database"
scope  = "project"
```

Run `homonto plan` and `homonto apply` after editing the config. Here's
what each `to` worker requests in this example:

| Worker | Model at dispatch | Source |
|---|---|---|
| `to-explorer` | `Gemini Hydrogen (Low)` | `engine.explorer` |
| `to-implementer` | `Gemini Neon (High)` | `engine.implementer` |
| `to-reviewer` | `Gemini Carbon (Medium)` | `engine.reviewer` |
| `to-skeptic` | `Gemini Carbon (Medium)` | Inherits from the reviewer |

Use a display name in `model` and a separate `effort` (`low`, `medium`,
`high` or `xhigh`). If you omit the explorer block, the explorer inherits
the implementer's model and effort. The skeptic follows the reviewer
unless you choose a different model. These defaults cover `no`, `to` and
`onto`. Choose the coordinator's session model with `agy --model`.

### Override one role

For a second opinion on `to` changes, append this block to the example
above. It changes the skeptic without changing the reviewer:

```toml
[subagents.engine.to.skeptic.antigravity]
model  = "Gemini Neon"
effort = "high"
```

### Let Antigravity pick a model

To let `agy` pick a model for a role, **replace** that role's block with
a native tier. For example:

```toml
[subagents.engine.explorer.antigravity]
model = "flash"
```

Choose `inherit`, `flash_lite`, `flash` or `pro` without `effort`.
Only these tiers belong in [static agent frontmatter](https://antigravity.google/docs/build-plugins).
For named models, homonto sends the full display name through the
`PreToolUse` hook when the coordinator calls `invoke_subagent`. A worker on a
native tier takes its model from its agent file, and homonto sets the model at
dispatch only for a role with a named one. Give a role a named model when its
choice must not change.

`agy models` lists session models. Workers may have fewer choices.
See [troubleshooting](troubleshooting.md#antigravity) if a worker rejects
a model or you cannot find its name in the agent file.

## Database advice without an engine

For a repository where you want advice but no task records, use this
standalone `homonto.toml`. The coordinator, expert inventory and policy
hook work without the homonto MCP server.

```toml
harnesses = ["antigravity"]

[experts.database]
source = "builtin:database"
scope  = "project"
```

```text
Ask the database expert to review the migration in this diff for lock contention.
```

## What gets projected

- **Skills**: `.agents/skills/<name>` (`scope = "project"`) or `~/.gemini/config/skills/<name>` (`scope = "user"`).
- **CLI settings**: `[settings.antigravity]` into `~/.gemini/antigravity-cli/settings.json`.
  Under `[settings.antigravity.permissions]`, use lists of literal rule strings
  for `allow`, `ask` and `deny`. Apply appends missing rules and removes only
  its own entries. It leaves the old `~/.gemini/config/config.json` alone.
- **Runtime plugin** (`.agents/plugins/homonto/`):
  - `plugin.json`: declares the `homonto` plugin.
  - `hooks.json`: wires `SessionStart`, `PreInvocation`, `PreToolUse`, `PostToolUse`, and `Stop` to `homonto runtime hook --harness antigravity`.
  - `mcp_config.json`: starts `homonto runtime mcp --harness antigravity` when an installed package needs the server.
  - `rules/AGENTS.md`: coordinator instructions without touching your root `AGENTS.md`.
  - `skills/<command>/SKILL.md` and `agents/`: command skills and static agent definitions.

Antigravity lists skills and command skills together. When both have the
same name, homonto installs only the skill. For example, `to` comes from
`.agents/skills/to/`, while `to-bypass` comes from the plugin. The next
apply removes older duplicate command links.

The adapter refuses to overwrite a conflicting file or prune a locally edited
one. Move the file aside, review the plan, and reapply. `homonto doctor` checks
the MCP command and arguments against the selected config.

## Runtime limits

- One MCP process owns the config socket. Multiple conversations can use it.
  A second process for the same config must wait until the first exits.
- `agy` may show the plugin's `homonto` server as `homonto_homonto`. The
  hook recognizes both names. Keep the server name in `mcp_config.json`.
- Scoped agents can read their conversation's artifacts and the host's
  built-in skills. Only the coordinator can read the host's MCP directory
  or write conversation artifacts, subject to the agent's other restrictions.
- `PreToolUse` supplies a single-use argument via `overwrite`. Without it,
  MCP calls fail. Do not enter a token manually.
- The project hook approves bound status, handoff, scope, safeguard and draft
  calls without a default permission prompt. It also approves simple `homonto`,
  `onto` and `to` commands when the agent's shell policy allows them. Explicit
  CLI rules still apply. Publication always requests tool permission.
- Use an installed `TypeName` with `invoke_subagent`. The CLI may send a
  single target or a `Subagents` batch. Mixing both forms or including an
  unlisted worker blocks the call. Dynamic definitions are disabled.
  When a child supplies no role, it can read project files and send
  messages only. This can block implementation; report the block to the
  coordinator rather than bypassing the worker policy.
- The coordinator uses `ask_question` for every required answer, including
  clarifications and yes/no choices. If the dialog is dismissed or unavailable,
  the decision stays pending. Tool permission alone cannot approve a draft.
  Approval requires an exact `ask_question` call and a structured response
  (`answers` keyed by question text). Unrecognized results cannot approve a
  publication. Never substitute a chat or shell confirmation.

For a live check of two read-only workers, see the
[Antigravity dispatch lab](../agents/testing.md#antigravity-dispatch-lab).
The lab checks dispatch and child reads. Approval dialogs still need
manual verification.
