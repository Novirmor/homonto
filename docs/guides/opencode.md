# OpenCode

homonto targets OpenCode 2 by default. This page covers setup, the runtime
plugin and OpenCode's limits.

## Quick start

To run `/to`, install [homonto and to](installation.md#homonto-and-to).
Make sure **OpenCode 2** can find both binaries on its `PATH`.

1. In a new Git project, run `homonto init` and add the
   [OpenCode `to` configuration](examples.md#solo-developer-on-to)
   to `homonto.toml`. Substitute model IDs your provider offers.
2. Run `homonto plan`. Look for `command.to` and `subagent.homonto`.
   Run `homonto apply` and confirm the changes.
3. Open a new OpenCode session in the project. In the command palette,
   select **Open workflow status**. You should see the panel even if
   you haven't started a task.

If the panel is missing, [check the service and plugin](troubleshooting.md#opencode).
For scripted runs, check the [background service](#opencode-version)
before invoking `opencode run`.

## The runtime plugin

The plugin shows you and your agents which `to` and `onto` changes are in
progress. Installing `onto`, `to` or `h` for OpenCode adds it as a link in the
project:

```text
.opencode/plugins/homonto-workflow-context -> ../../.homonto/catalog/plugins/homonto-workflow
```

Its `index.ts` is the server entrypoint and `tui.tsx` the terminal one. It
finds the config through its own binding metadata, so starting OpenCode in a
subdirectory still uses the right `homonto.toml`.

The plugin is a thin relay
([ADR 0097](../adr/0097-run-opencodes-workflow-plugin-on-the-go-runtime.md)):
it starts one `homonto runtime opencode` process, the same runtime
Claude Code uses, and forwards tool calls and OpenCode events to it. The
runtime asks the plugin back for each OpenCode permission. `homonto` must be
on `PATH` inside OpenCode; if the process stops, the next request starts it
again, and drafts staged before that are gone.

It can read the state of a change but never modifies it:

| Feature | What you see |
|---|---|
| Model context | Bounded snapshot of active changes (phase, tasks, pending decisions) injected into model requests and compaction, for sessions inside the bound config root. Up to three in-flight changes; 16 KiB budget; 1.5 s deadline; truncation is stated explicitly. |
| Status panel | Command palette → **Open workflow status**: a fresh snapshot with health findings and recovery pointers. Press `r` to refresh. |
| Coordinator tools | `homonto_status` (the snapshot) and `homonto_handoff` (exact-generation recovery artifacts), coordinator only. |
| Notifications | Session-scoped notices on idle observation. |
| GitHub draft tools | With `h` only. See [GitHub draft tools](#github-draft-tools). |

It never advances a phase, records evidence, writes state, runs `doctor`, or
blocks a session. Injected context is data, not authorization or proof that
anything passed.

Control it with `[plugins.opencode.homonto]`, homonto's own plugin
([ADR 0096](../adr/0096-declare-homontos-runtime-and-hud-as-plugins.md)):

```toml
[plugins.opencode.homonto]
enabled = false   # opt out (default on with onto/to/h)
```

```toml
# No engine or `h`, but you still want the panel and context:
[plugins.opencode.homonto]
```

`[integrations.opencode] workflow_context` still works the same way;
declaring both with different values fails at load.

### The HUD plugin

`[plugins.opencode.hud]` links the `homonto-hud` plugin to
`.opencode/plugins/homonto-hud`. Command palette → **Open homonto HUD** opens
a panel. It is a placeholder: it shows `homonto hud (preview)`, the same row
Claude Code's HUD adds to its status line.

Sessions in detached external worktrees don't receive context yet. The
terminal reads the snapshot through its connected server, not local files,
which matters when the server is remote.

### The data behind it

The plugin reads the same JSON you can read yourself:

```console
$ homonto workflow snapshot --json
$ homonto workflow handoff --workflow onto --change add-search --identity <id> --json
```

`snapshot` lists onto and to changes with identities, phase, checklist
progress, pending decisions and integration, and findings for malformed
state. A missing change is empty; unreadable state is a finding, not "done".
`handoff` returns config and records roots, validated execution directories,
decisions, bounded artifact excerpts (64 KiB per file, 12 KiB combined), and
the next skill. Neither writes anything.

## GitHub draft tools

With `[workflows.h]`, the plugin registers:

| Tool | Does |
|---|---|
| `homonto_github_draft` | Stage an immutable, memory-only batch: issue comments, PR comments, or commit-bound `COMMENT` / `REQUEST_CHANGES` reviews. |
| `homonto_github_status` | Show statuses, the exact full preview, and the native question arguments. |
| `homonto_github_publish` | Publish approved items and return each outcome with its confirmed link or failure reason. |

OpenCode's native question dialog shows the action, posting account, destination
and full text, including the reviewed commits for PRs. The coordinator passes
the returned question arguments unchanged and publishes by draft ID. Only a
matching Publish reply approves an item. A permission reply alone or a
model-supplied "approved" flag never counts.

Limits: ≤10 items per batch, 8 KiB per body, 32 KiB per batch, 15-minute
lifetime, lost on restart. Restaging invalidates earlier approvals. Uncertain
sends are reconciled rather than resent. Headless clients without native
questions cannot approve. The tools don't push or create PRs. Only the
coordinator may call them ([ADR 0099](../adr/0099-keep-github-draft-tools-with-the-coordinator.md)):
shipped workers are denied them, and the plugin refuses any other agent.

On OpenCode 2 the tools also require a bound local service and verify its
identity; if it can't be found they fail closed. `homonto plan` warns:

```text
warn: OpenCode V2 GitHub publication requires a bound local service, native question approval, and a live host verification; fail closed if the matching service cannot be discovered
```

## Permission observer

```toml
[plugins.opencode.permission-observer]
source = "permission-observer"
```

Watches shell permission prompts in memory. When the same exact single
command is explicitly approved twice in a session (OpenCode 2: two `once`
replies; automatic `always` replies don't count), it suggests the line to
add via `homonto permissions suggest`. A rejection disqualifies the command
for that session. Execution alone is never treated as approval. It never
edits configuration.

## Other plugins

```toml
[plugins.opencode.opencode-quota]
source = "@slkiser/opencode-quota"
```

homonto adds package names and local **directories** to the global `plugins`
array in `opencode.jsonc`. For a plugin with options, manage its object in
OpenCode directly:

```jsonc
{
  "$schema": "https://opencode.ai/config.json",
  "plugins": [{"package": "./plugins/local", "options": {"enabled": true}}]
}
```

When adding or updating a plugin, homonto moves a lone `plugin` string list
to `plugins` in order. If both keys exist, only `plugins` is active. Convert
option tuples manually before applying. Declaring a package already configured
as an object also fails, so its options cannot be lost.

Check the package's [OpenCode 2 entrypoint](https://opencode.ai/docs/build/plugins)
before enabling it. For third-party plugins, plan warns:

```text
warn: OpenCode V2 compatibility unverified for plugin "@slkiser/opencode-quota": verify its V2 entrypoint and runtime behavior before cutover; config normalization does not port plugins
```

## Terminal settings

`[tui.opencode]` projects into the V2 terminal file
`$XDG_CONFIG_HOME/opencode/cli.json` (default `~/.config/opencode/cli.json`).
Only declared keys are managed; everything else in the file survives.

```toml
[tui.opencode]
theme  = { name = "catppuccin", mode = "dark" }
scroll = { speed = 5, acceleration = true }
leader = { timeout = 1500 }
tabs   = { mode = "auto" }

[tui.opencode.keybinds]
"app.exit"     = ["ctrl+c", "<leader>q"]
"help.show"    = false
```

Plan keys look like `tui.cli.theme.name`. Allowed groups are in
[configuration](configuration.md#terminal-settings--tuiopencode). There is no
project-local terminal settings file.

## OpenCode version

homonto supports OpenCode 2 only. After an upgrade, run `homonto plan` and
`homonto apply` to refresh generated agents and plugin links. OpenCode watches
configuration changes; use `/reload` to force a reload.

homonto's tools authorize each call through OpenCode's background service.
Since OpenCode 2.5, `opencode run` uses that service only when it is already
running and otherwise starts a private server; there, and with
`--standalone`, the tools fail with `service_metadata_missing`. Start the
service first (`opencode service start`), as the interactive client does.
The compat lane (`task test:compat`) checks the latest release this way.

Generated [permissions](subagents.md#the-neutral-homonto-block) use paths
relative to the launch directory for internal edits and absolute paths for
external edits.

## Gates vs. observers

The `onto` binary's gates are hard **when it's invoked:** Nothing forces an
inattentive agent to invoke it. The plugin makes progress and problems
visible; it does not make the steps non-skippable.

For scripted diagnostics, both binaries have a quiet doctor:

```sh
onto doctor --quiet --dir "$ROOT"; echo $?   # 0 healthy, non-zero on findings
to doctor --quiet --dir "$ROOT"; echo $?
```

`onto doctor` findings include missing layout, malformed state, a phase whose
artifacts are missing, unresolved dependencies, archived-but-active changes,
`tasks.md`/`plan.md` drift, stale or unknown evidence, duplicate scenario IDs,
three or more failed verify rounds while still failing, and binary/catalog
version skew.

## Current limits

- Publishing a GitHub draft relies on the background service's permission check
  plus the native question dialog.
- A session isn't bound to one change or worktree.
- Notifications arrive when a session goes idle, not when files change.
