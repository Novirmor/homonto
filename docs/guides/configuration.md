# `homonto.toml` reference

Every table and field, with defaults, rules, and an example for each. For
complete configs by situation, see [examples](examples.md).

`homonto plan`, `apply`, `status`, `doctor`, `explain`, `update`, `workspace`,
`worktree`, and `workflow` read `homonto.toml` from the current directory, or
the file named by `--config <path>`. The directory containing it is the
**config root**; relative paths in the file resolve from there, not from your
shell's working directory.

## Contents

| Table | Declares |
|---|---|
| [`schema_version`](#schema_version) | Config format version (top-level key) |
| [`harnesses`](#general-rules) | Default targets: OpenCode 2, Claude Code, experimental [Antigravity](antigravity.md) and [generic](generic.md) |
| [`[settings.generic]`](generic.md#custom-hosts) | One best-effort profile for Kilo, Crush, Pi or another host |
| [`[skills.<name>]`](#skills--skillsname) | Skills |
| [`[commands.<name>]`](#commands--commandsname) | Slash commands |
| [`[subagents.<name>]`](#subagents--subagentsname) | Agent definitions |
| [`[subagents.engine.<role>.<harness>]`](#engine-role-defaults) | Shared model defaults for engine workers |
| [`[subagents.<name>.opencode]`](#agent-models--subagentsnameopencode) | Each agent's model, variant, step budget, extra allowed commands |
| [`[subagents.<name>.claude]`](claude-code.md#turn-it-on) | Optional model, effort, step budget and extra allowed commands |
| [`[subagents.<name>.antigravity]`](antigravity.md#models) | Worker model and effort at dispatch |
| [`[engines.<name>]`](#engines--enginesname) | Engines, the methods for changing code: `onto`, `to`, `no` |
| [`[workflows.<name>]`](#workflows--workflowsname) | Workflow packages. `h` (planning, tickets, PRs) is the only built-in one. |
| [`[experts.<name>]`](experts.md#configuration-fields) | Domain analysis and review, including references to native agents |
| [`[plugins.opencode.<name>]`](#plugins--pluginsopencodename) | OpenCode plugins, and homonto's own `homonto` and `hud` |
| [`[plugins.claude.<name>]`](claude-code.md#homontos-plugins) | homonto's own plugins on Claude Code |
| [`[settings.opencode]`](#settings--settingsopencode) | OpenCode settings |
| [`[settings.claude]`](claude-code.md#what-apply-writes) | Claude Code user settings |
| [`[tui.opencode]`](#terminal-settings--tuiopencode) | OpenCode terminal settings |
| [`[integrations.opencode]`](#integrations--integrationsopencode) | Older switch for the homonto runtime plugin |
| [`[tooling]`](#tooling--tooling) | Shell proxy and code-intelligence providers |
| [`[tmp]`](#scratch-directory--tmp) | One shared scratch directory |
| [`[workflow]`](#workflow-records--workflow) | Where engines keep records, and how many final skeptic passes they run |
| [`[repos]`](#repositories--repos) | Source repositories |
| [`[worktrees]`](#worktrees--worktrees) | Parent directory for registered worktrees |
| [`[integration.<name>]`](#integration-checks--integrationname) | Cross-repository checks |

## General rules

**Everything is optional.** An empty file is valid and projects nothing.

**Validation is strict and fails at load,** naming the offender. Unknown keys
in typed tables are errors, so typos never pass silently:

```console
$ homonto plan
Error: config "…/homonto.toml": parse config: unknown configuration fields:
1| [frameworks.onto]
 |  ~~~~~~~~~~~~~~~ missing table
```

`[settings.opencode]` and `[settings.claude]` pass through native settings
except reserved keys. `[tui.opencode]` follows the OpenCode 2 terminal schema.

**Names** must be non-empty and not index-like (`"0"`, `"-1"`), so they can
safely become JSON keys and file names.

**Targets.** Resources accept an optional `targets` list of `"opencode"`,
`"claude"`, `"antigravity"` and `"generic"`. An omitted list takes the top-level
`harnesses` list, or OpenCode alone when `harnesses` is absent. `"codex"`
fails at load (the pilot was removed in v0.13.0). Claude Code tables
(`harnesses`, `[settings.claude]`, `[subagents.<name>.claude]`) are described
in [Claude Code](claude-code.md).

**Scope.** For `generic`, see the [preset paths](generic.md#preset-paths).
For native integrations, `"project"` installs in `.opencode/`, `.claude/` or `.agents/` under the
config root or selected repository. `"user"` installs in `~/.config/opencode/`
`~/.claude/` or `~/.gemini/config/` and affects every project. Paths below show the OpenCode
default; see [Claude Code paths](claude-code.md#what-apply-writes).

| Resource | `scope` |
|---|---|
| skills, commands, engines, workflows, experts | required |
| subagents | optional, default `project` |

**Sources.**

| Source | Resolves from | Valid for |
|---|---|---|
| `builtin:<name>` | Embedded catalog or [generic preset](generic.md#sharing-presets) | skills, commands, subagents, engines, workflows, experts, presets |
| `local:<name>` | `homonto/subagents/<name>.md`, a package root or a preset file/directory | subagents, engines, workflows, experts, presets |
| `remote:<url>` | A fetched archive; requires `digest` ([remote sources](remote-sources.md)) | subagents, engines, workflows, experts, presets |
| `external:<agent-id>` | A user-owned native agent; requires `description` | experts |

**Secrets** are written as `${pass:path}` or `${ENV_VAR}` and resolved only
during apply. See [secrets](secrets.md).

## `schema_version`

A top-level key (not a table). Current version: **2**.

```toml
schema_version = 2
```

| Value | Meaning |
|---|---|
| omitted, `0`, `1` | Legacy layout: the config root's Git checkout is the implicit source repository; `[repos]` adds siblings. |
| `2` | Explicit layout: `[repos]` lists every source; config root need not be Git; records may live elsewhere; `workflow.git` and `[worktrees]` are available. |

A version newer than the binary supports fails at load: upgrade the binary.
Changing the version of a config that already has engine records is
guarded, not migrated. See [workspaces](workspaces.md) before switching.

## Bring your own MCP servers, skills and commands

Manage your own MCP servers, skills and commands directly in the assistant.
For OpenCode, put servers under `mcp.servers` in `opencode.jsonc` (global or per project),
skills in `.opencode/skills/` or `~/.config/opencode/skills/`, commands in
`.opencode/command/` or `~/.config/opencode/command/`. `apply` never touches
them ([ADR 0085](../adr/0085-bring-your-own-mcp-servers-and-skills.md)).

These fail at load, naming the fix: any `[mcps.*]` table, an `mcp` key under
`[settings.opencode]`, and a `local:` source on `[skills.*]` or `[commands.*]`.
Builtin skills and commands are still declared below.

Upgrading: the first `apply` releases what an earlier release projected. MCP
entries stay in `opencode.jsonc`; links to your own
`homonto/skills/` and `homonto/commands/` content stay where they are. Both
drop out of homonto's state and are yours from then on. `plan` shows each as
a `release`.

## Skills — `[skills.<name>]`

```toml
[skills.handoff]
source = "builtin:handoff"     # a catalog skill
scope  = "user"                # available in every project
```

| Field | Required | Notes |
|---|---|---|
| `source` | yes | `builtin:<name>`. Your own skills are [bring-your-own](#bring-your-own-mcp-servers-skills-and-commands). |
| `scope` | yes | `user` → `~/.config/opencode/skills/`; `project` → `.opencode/skills/`. |
| `repo` | no | A `[repos]` alias; requires `scope = "project"`. |
| `targets` | no | Overrides `harnesses`, e.g. `["opencode", "claude"]`. |

Skills are **symlinked** from the materialized catalog. Changing `scope`
relocates the link.

Builtin skills you can declare on their own: `homonto-test`, and `handoff` and
`grilling`, which can read optional [project context](project-context.md). Package
skills (`onto-*`, `to-*`, `h-*`, `homonto`, `no`) come with their package;
don't declare them individually.

## Commands — `[commands.<name>]`

```toml
[commands.grill]
source = "builtin:grill"     # /grill
scope  = "project"
```

Same fields as skills. A command lands at `.opencode/command/<name>.md` (or
the user-scope equivalent). Packages bring their own commands (`/onto`,
`/to`, `/h-*`, `/no`, …); don't redeclare them. Builtin standalone commands:
`homonto-test`, and `grill` and `handoff`, which also work without their skill
and can read [project context](project-context.md).

## Subagents — `[subagents.<name>]`

```toml
# Your own agent file, projected verbatim (put model: in its frontmatter).
[subagents.security-review]
source = "local:security-review"       # → homonto/subagents/security-review.md
scope  = "project"

# A catalog agent under your own name; builtin agents need a model block.
[subagents.audit]
source = "builtin:onto-reviewer"
[subagents.audit.opencode]
model = "anthropic/claude-opus-5-5"
```

| Field | Required | Notes |
|---|---|---|
| `source` | yes* | `builtin:`, `local:`, or `remote:`. *Omit it entirely to [tune a package agent](#tuning-a-package-agent). |
| `scope` | no | `project` (default) → `.opencode/agent/`; `user` → `~/.config/opencode/agent/`. |
| `mode` | no | `link` (default, symlink) or `copy` (managed real file; local edits are backed up to `.bak`). |
| `repo` | no | A `[repos]` alias; project scope only. |
| `digest` | remote only | `sha256:<64 hex>`. |
| `version` | no | Informational. |
| `targets` | no | Overrides `harnesses`, e.g. `["claude"]`. |

Agent file format, permission rendering, and link vs. copy:
[subagents](subagents.md). Legacy `[agents.<name>]` still parses and becomes a
copy-mode subagent.

## Engine role defaults

Configure each assistant separately. OpenCode uses `model` and `variant`;
Claude Code and [Antigravity](antigravity.md#models) use `model` and `effort`.
For a named Antigravity model, set `model` to its display name.

homonto resolves each field in order, with later settings taking precedence:

1. `[subagents.engine.<role>.<harness>]` sets a default across `no`, `to` and `onto`.
2. `[subagents.engine.<engine>.<role>.<harness>]` overrides it for one engine.
3. `[subagents.<engine>-<role>.<harness>]` tunes the installed agent.

Changing only `model` keeps the inherited `variant` or `effort`. If an
explorer still has no model, it inherits the model and variant or effort
from its engine's implementer. A skeptic inherits from the reviewer the same
way. Both keep any variant or effort set for their own role. See the
[layered Antigravity example](subagents.md#models).

Configure the `h` and expert agents separately. Step budgets and permission
changes belong in the per-agent block.

## Agent models — `[subagents.<name>.opencode]`

**Every builtin agent targeting OpenCode needs a resolved model:** Whether a
package installs it or you declare it with a `builtin:` source. An
[engine role default](#engine-role-defaults) can supply that model.

`local:` and `remote:` agents are projected verbatim and may
**not** have this block; set `model:` in their own frontmatter instead:

```text
parse config: subagents.security-review declares a model override, but its source "local:security-review" is not builtin: — local:/remote: agents are projected verbatim and never rendered, so the override could never apply
```

```toml
[subagents.onto-skeptic.opencode]
model   = "anthropic/claude-opus-5-5"   # required, provider/model
variant = "high"                        # optional provider variant
steps   = 160                           # optional step budget
bash_allow_add = ["make lint"]          # optional exact-command allows
```

| Field | Required | Notes |
|---|---|---|
| `model` | unless supplied by a role default or fallback | `provider/model`. No control characters, line breaks, or `#variant` suffix. |
| `variant` | no | A provider-defined variant (`high`, `xhigh`, `max`, `thinking`, …). Letters, digits, `.`, `_`, `-`. |
| `steps` | no | Positive integer overriding the agent's iteration budget. |
| `bash_allow_add` | no | Exact commands appended to the agent's allowlist. See below. |

An unresolved model fails at load:

```text
parse config: subagents.homonto.opencode model is required
```

A setting OpenCode cannot express is an error, not a no-op:

```text
parse config: subagents.onto-reviewer.opencode sets effort "high", but OpenCode has no effort setting — use variant, or drop it
```

Default step budgets of builtin agents: **1200** coordinator, **300**
implementers, **160** `no-reviewer`, **120** other read-only specialists.

homonto checks a model ID's shape, not whether your provider offers it.

### Tuning a package agent

Package agents can't be redeclared (the names would collide). A
`[subagents.<name>.opencode]` block **without** a `[subagents.<name>]`
`source` means "tune the installed agent":

```toml
[engines.onto]
source = "builtin:onto"
scope  = "project"

[subagents.onto-reviewer.opencode]    # tunes the package's onto-reviewer
model = "anthropic/claude-opus-5-5"
steps = 180
```

This shows only the block that matters. OpenCode still needs a model for the
other `onto` agents.

Tuning an agent nothing installs is an error:

```text
parse config: subagents.onto-skeptic tunes an agent that is not installed — no framework or [subagents.*] declaration provides builtin:onto-skeptic …
```

A tune-only entry cannot set `scope`, `repo`, `mode`, `targets`, `version`,
or `digest`. Put `steps` in the `.opencode` block, not under
`[subagents.<name>]`.

One builtin agent can be installed under one name only. Declaring
`builtin:onto-reviewer` as `[subagents.audit]` is fine on its own, but not
alongside `[engines.onto]`, which already installs it.

### `bash_allow_add`

Appends **exact** commands to an agent's shell allowlist. Patterns, shell
composition, environment assignments, credentials, and destructive or
privilege-escalating commands are rejected at load. Protected asks and denies
in the agent's profile still win. Generate candidates with
`homonto permissions suggest`:

```console
$ printf 'go test ./...\nrm -rf build\nmake lint\n' | homonto permissions suggest
# rejected: … "rm -rf build" is a wrapper, destructive, privilege-escalating, shell, or network-fetching command; refusing
# reviewed suggestions — paste under the agent's [subagents.<name>.opencode] block
bash_allow_add = [
  "go test ./...",
  "make lint",
]
```

Like the rest of this block, it applies to builtin agents only. The shipped
coordinator and implementers already allow general shell use, and protected
asks/denies still win over additions, so an addition changes little there; an
agent whose profile denies shell (`bash: false`, every read-only specialist)
cannot gain additions at all.

## Engines — `[engines.<name>]`

A method for changing code. To pick one, see [choose an engine](workflows.md).

```toml
[engines.onto]
source = "builtin:onto"
scope  = "project"

[engines.to]
source = "builtin:to"
scope  = "project"

[engines.no]
source = "builtin:no"
scope  = "project"
```

On OpenCode, also [set models](#engine-role-defaults) for the agents listed
here:

| Builtin | Installs | OpenCode agents |
|---|---|---|
| `builtin:onto` | 8 skills, 8 commands, runtime plugin | `homonto`, `onto-explorer`, `onto-implementer`, `onto-reviewer`, `onto-skeptic` |
| `builtin:to` | 6 skills, 6 commands, runtime plugin | `homonto`, `to-explorer`, `to-implementer`, `to-reviewer`, `to-skeptic` |
| `builtin:no` | `no` and `homonto` skills, `/no` command | `no-explorer`, `no-implementer`, `no-reviewer`, `no-skeptic` |

Engines coexist; `homonto` is declared once even when several packages
install it. The full inventory is in the [catalog](catalog.md). A `local:` or
`remote:` package root may be declared too; its `framework.toml` defines its
content. `remote:` requires `digest`.

## Workflows — `[workflows.<name>]`

A workflow package covers the work around the code. The only built-in one is
[`h`](h-workflow.md). Don't confuse this table with
[`[workflow]`](#workflow-records--workflow), which configures engine records.

```toml
[workflows.h]
source = "builtin:h"
scope  = "project"

[subagents.homonto.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.h-analyst.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.h-review.opencode]
model = "anthropic/claude-opus-5-5"
```

`builtin:h` installs the `homonto` skill and coordinator, twelve `h-*` commands
and their skills, the internal `h-analysis` skill, and two read-only workers:
`h-analyst` and `h-review`. The OpenCode runtime plugin
(`[plugins.opencode.homonto]`) supplies the GitHub draft tools. `h`
installs **no** engine. Only `/h-resolve-ticket` needs one to implement a change.

**Upgrading:** rename `[subagents.h-spike.<tool>]` to
`[subagents.h-analyst.<tool>]` for each tool, keeping the settings in place.
The old table name is not an alias. Keep `[subagents.h-review.<tool>]` as is
and continue using `/h-spike-ticket` for ticket research.

Builtin roles are fixed. `builtin:h` under `[engines]` fails:

```text
parse config: engines.h source "builtin:h" is a workflow, not an engine
```

Legacy `[frameworks.*]` tables are rejected; rename them to `[engines.*]` or
`[workflows.*]`.

## Plugins — `[plugins.opencode.<name>]`

```toml
[plugins.opencode.opencode-quota]
source = "@slkiser/opencode-quota"   # npm package → OpenCode's plugins array

[plugins.opencode.experimental]
source  = "@acme/opencode-experiment"
enabled = false                       # declared but not loaded
```

| Field | Required | Notes |
|---|---|---|
| `source` | yes for external plugins | npm package or local plugin directory. Two plugins may not share a source. |
| `enabled` | no | Default `true`. |

homonto manages string entries in `plugins`. For a plugin that needs options,
put its `package` and `options` object directly in `opencode.jsonc` instead
of declaring it here. To enable the bundled `permission-observer`:

```toml
[plugins.opencode.permission-observer]
source = "permission-observer"
```

It watches shell permission approvals in memory and, after two explicit
approvals of the same exact command, suggests adding it with
`homonto permissions suggest`. It never edits config.

### homonto's own plugins — `homonto` and `hud`

homonto ships two plugins under the same names on every assistant
([ADR 0096](../adr/0096-declare-homontos-runtime-and-hud-as-plugins.md)).
`source` may be left out: the declaration name is the plugin. homonto decides
where each is installed (the config root's project files) and needs no
marketplace.

```toml
[plugins.opencode.homonto]   # the homonto runtime; on by default with onto, to or h
enabled = false              # turn it off

[plugins.opencode.hud]       # the heads-up display: a placeholder for now
```

| Plugin | OpenCode | Claude Code |
|---|---|---|
| `homonto` | The `homonto-workflow` plugin: context, status panel, coordinator tools, notifications, GitHub drafts | The hooks, the `homonto` MCP server and the coordinator session ([guide](claude-code.md#homontos-plugins)) |
| `hud` | `.opencode/plugins/homonto-hud`: palette → **Open homonto HUD** | A status line row |

On OpenCode, `[plugins.opencode.homonto]` can enable the runtime without
an engine or `h`. On Claude Code it needs `onto`, `to` or `h` targeting
Claude Code. `[plugins.opencode.homonto]`
supersedes `[integrations.opencode] workflow_context`, which keeps working;
declaring both with different values fails at load. The HUD shows only
`homonto hud (preview)` until it is designed.

## Settings — `[settings.opencode]`

Arbitrary keys merged into the **global** OpenCode config
(`~/.config/opencode/opencode.jsonc`):

```toml
[settings.opencode]
model       = "anthropic/claude-opus-5-5"
agents.title.model = "anthropic/claude-haiku-5-5"
update = "disable"
```

homonto sets the main session model only when you declare it here. It manages
each **top-level** key as a unit: `agents.title.model` declares the `agents`
object. Include other agents you want to keep in that object, or manage it
directly in OpenCode. The same applies to `providers` and `permissions`.

Reserved keys fail at load:

| Key | Use instead |
|---|---|
| `mcp` | Your own `opencode.jsonc` (MCP servers are bring-your-own) |
| `plugin`, `plugins` | `[plugins.opencode.<name>]` |
| `model_variant` | `variant` on a specific agent |

## Terminal settings — `[tui.opencode]`

Projects into the OpenCode **V2** terminal config,
`$XDG_CONFIG_HOME/opencode/cli.json` (default `~/.config/opencode/cli.json`).
There is no project-level terminal file.

```toml
[tui.opencode]
theme  = { name = "gruvbox", mode = "system" }
scroll = { speed = 3, acceleration = false }
tabs   = { mode = "auto" }

[tui.opencode.keybinds]
"app.exit"  = ["ctrl+c", "<leader>q"]
"help.show" = false
```

Supported groups follow the [OpenCode CLI config](https://opencode.ai/docs/cli/config):
`theme`, `cursor`, `scroll`, `leader`, `prompt`, `session`, `tabs`, `diffs`,
`attention`, `terminal`, `mini`, `keybinds`, `debug`, `experimental`,
`animations`, `mouse`, `$schema`. Quote keybinding IDs that contain dots.
Unknown fields and invalid values fail before projection.

## Integrations — `[integrations.opencode]`

`workflow_context` is an alias for `[plugins.opencode.homonto] enabled`.
Use the [plugin declaration](opencode.md#the-runtime-plugin) in new configs.

## Tooling — `[tooling]`

Declares which optional developer tools the engines and `h` should use.

```toml
[tooling]
shell_proxy = "rtk"        # rtk | none
code_intel  = "graphify"   # graphify | okf | none
```

| Key | Values | Default | Effect |
|---|---|---|---|
| `shell_proxy` | `rtk`, `none` | `none` | Agents route shell commands through rtk, a token-optimizing CLI proxy. The coordinator also gets an `rtk *` allow. |
| `code_intel` | `graphify`, `okf`, `none` | `none` | Open/design phases ground code claims in that index ([okf](https://github.com/UmairBaig8/okf-generator)). |

homonto **never installs, updates, or runs** a provider. Apply writes a
generated `references/tooling.md` into each dispatcher skill naming exactly
what you declared; the skills warn and continue when a declared provider is
missing. `homonto doctor` probes `PATH` and reports a missing provider as a
warning. Unknown values fail:

```text
tooling.code_intel "ctags" is not a known provider (accepted: graphify, okf, none)
```

## Scratch directory — `[tmp]`

One directory, inside the config root, that every writable agent may use
without prompts.

```toml
[tmp]
dir = ".tmp"   # default when the table is present
```

Apply creates the directory, adds an anchored `/.tmp/` line to `.gitignore`,
and writes `references/tmp.md` into the dispatcher skills and the shared
`homonto` skill so agents put handoff drafts, fetched packets, and scratch
output there instead of random `mktemp` paths. Removing the table withdraws
the references. A change keeps its scratch under `<dir>/<engine>/<change>/`;
[cleanup](workflow-cleanup.md) deletes that folder at close, and
`homonto tmp clean` empties scratch that belongs to no active change. `apply`
itself never deletes the directory's contents.

`dir` must be relative, below the config root, and may not overlap `.git`,
`.opencode/`, `homonto/`, the workflow root, or `.homonto/{catalog,remote,cache}`.
Cleanup and `tmp clean` also refuse a `dir` that overlaps `[worktrees] dir` or
contains a `[repos]` checkout. `[tmp]` takes only `dir`:

```text
tmp.path ".tmp" is an unknown key — [tmp] takes only dir
```

## Workflow records — `[workflow]`

This table configures the engines: where `to` and `onto` keep their records,
and how many final reviews each engine runs.

```toml
[workflow]
root = "docs"        # default
final_skeptic = "auto"
```

### Where records live

| Field | Default | Notes |
|---|---|---|
| `root` | `docs` | Relative to the config root. Schema 2 also accepts external and absolute paths. |
| `git` | `existing` | Schema 2 only. `existing`: records use their Git owner's normal commit policy. `managed`: a homonto-owned records repository with automatic, path-scoped checkpoints. |
| `final_skeptic` | `off` for `no`, `one` for `to`, `two` for `onto` | `off`, `one`, `two`, or `auto`; shared fallback for engines without an override. |
| `final_skeptic_by_engine` | unset | Optional `to`, `onto`, and `no` overrides; each accepts the same values as `final_skeptic`. |

In schema 0/1 the root must stay below the config root (no absolute paths, no
`..`, no escaping symlinks). Schema 2 rules and the managed mode are in
[workspaces](workspaces.md). Changing `root`, `git`, or the schema while
records exist fails closed rather than moving anything.

### Final skeptic passes

In `to`, `onto`, and `no`, a task reviewer checks the immediate change.
Final skeptics review the integrated result before delivery. `"off"` skips
that review; `"one"` combines claims and gaps; `"two"` runs independent
conformance and robustness passes. `"auto"` chooses the first matching row:

| Change | Final passes |
|---|---|
| At least two independent material risks with distinct failure paths and probes | 3 maximum: conformance, robustness and one named risk |
| Unknown base, incomplete diff, unresolved risk, security-sensitive behavior, public API, schema, dependencies, concurrent state changes, irreversible writes or multiple source repos | 2 |
| Explanatory prose only, without executable instructions, configuration or behavior changes | 0 |
| Everything else | 1 |

The final verification record includes the selection, rationale, candidate and
outcomes. Changes after review require fresh passes. Tests and explicit review
requirements still apply when disabled. Inspect the resolved policy with
`homonto final-skeptic <engine> --config homonto.toml` (omitting the engine
selects `to`). Each engine-specific setting takes precedence over the shared
`final_skeptic`; if neither is set, `no` defaults to `off`, `to` to `one`,
and `onto` to `two`. Skeptic dispatch is instruction-enforced.

`auto` considers the entire change from each source base. For example, a repair
to a private helper still needs two passes if the change introduced a public
API. Test-only edits normally get one pass. A Markdown file that controls agent
behavior does not qualify for the prose exemption. A migration spanning
two repositories does not earn three passes just by matching two labels.
It can earn three if, for example, old clients failing to read the new data
and data loss after an interrupted write need different probes.

A fixed count stays fixed. Under `two`, a change with more than two independent
risks gets conformance and robustness passes and no named third lens; choose
`auto` for the policy to add one.

```toml
[workflow]
final_skeptic = "auto"

# Optional: keep one engine fixed while the others adapt.
[workflow.final_skeptic_by_engine]
to = "one"
```

Overrides are optional and accept the same four values. In this example each
engine uses its override; any omitted override falls back to `auto`, or to
its engine default when the shared setting is also omitted. Unknown engine
keys and invalid values are rejected.

## Repositories — `[repos]`

Name source repositories with aliases. Paths are relative to the config root
or absolute, and must be the top level of a Git worktree.

```toml
# schema 0/1: the config checkout is implicit; list only siblings
[repos]
api = "../api"
web = "../web"
```

```toml
# schema 2: list every source, including the config checkout if it has code
schema_version = 2

[repos]
app = "."
api = "../api"
```

Two aliases may not point at the same repository (same Git common directory),
even through symlinks or linked worktrees. Paths containing `*`, `?`,
backslashes, or control characters are rejected.

What declaring a repository does:

- **Agent access.** For builtin packages, apply grants the coordinator and
  implementers OpenCode `external_directory` access to declared repositories
  (and their worktree namespaces), after a deny rule for every other external
  path. Read-only specialists can read them. Implementers are denied the
  records root. Custom agents get nothing.
- **Per-repo resources.** Project-scoped skills, commands, and subagents can
  target one repository with `repo = "<alias>"`. Each repository
  gets its own state partition (`.homonto/state.<alias>.json`) and is
  labelled `opencode@<alias>` in `plan` and `status`.
- **Change scope.** `onto new` / `to new` select sources with `--repo <alias>`
  (required in schema 2).

```toml
[repos]
api = "../api"

[skills.handoff]
source = "builtin:handoff"
scope  = "project"
repo   = "api"          # links into ../api/.opencode/skills/
```

These grants are **not a sandbox**: OpenCode matches paths lexically, so a
symlink inside a declared repository can lead outside it, and allowed scripts
run with your privileges. Declare only repositories you trust.

## Worktrees — `[worktrees]`

Schema 2 only. The parent directory for registered per-change checkouts:

```toml
[worktrees]
dir = "../execution"
```

No default: without `dir`, no worktrees are allocated. Apply renders
instructions and per-alias permissions; it creates no worktree. Allocation is
`homonto worktree create` (onto/to) or `homonto workspace task create`
(shared tasks). See [workspaces](workspaces.md).

## Integration checks — `[integration.<name>]`

Schema 2 only. Named checks that run against a task's actual checkouts when
any listed repository changed:

```toml
[integration.api-web-contract]
repos   = ["api", "web"]           # changing any of these selects the check
repo    = "web"                    # which checkout the command runs in
cwd     = "tests/contract"         # path inside that checkout ("." = root)
command = ["npm", "run", "contract"]
```

| Field | Notes |
|---|---|
| `repos` | Unique declared aliases, or `["*"]` for every repository in `[repos]`. `"*"` must be the only entry. |
| `repo` | One of `repos`. |
| `cwd` | Required; relative, no `..`, no symlink escape. |
| `command` | Non-empty argv array (not a shell string). Use `["bash", "-c", "…"]` if you need a shell. |

The command receives `HOMONTO_INTEGRATION_CONTEXT`, the path of a JSON file
with every participating checkout:

```json
{
  "version": 1,
  "task": "api-contract",
  "engine": "no",
  "check": "api-web-contract",
  "repos": {
    "api": {"path": "/work/execution/api/…", "revision": "<commit>", "git_dir": "<git-dir>"},
    "web": {"path": "/work/execution/web/…", "revision": "<commit>", "git_dir": "<git-dir>"}
  }
}
```

A check over every repository selects on any change and pins all of their
checkouts, so the whole set is verified together:

```toml
[integration.everything]
repos   = ["*"]
repo    = "web"
cwd     = "."
command = ["make", "e2e"]
```

Scripts must read those paths, not guess sibling locations. Run checks with
`homonto workspace task check`; see [workspaces](workspaces.md#workspace-tasks).

## Removed and legacy tables

| Table | Status |
|---|---|
| `[frameworks.*]` | Rejected. Use `[engines.*]` / `[workflows.*]`. |
| `[mcps.*]` | Rejected. MCP servers are bring-your-own; configure them in `opencode.jsonc`. |
| `local:` on `[skills.*]` / `[commands.*]` | Rejected. Your own skills and commands are bring-your-own. |
| `[models.<tool>.<tier>]` | Rejected. Model tiers were removed; use per-agent `[subagents.<name>.opencode]`. |
| `[agents.<name>]` | Parses; folds into a copy-mode `[subagents.<name>]`. |
| `[marketplaces.claude.*]` | Rejected. `[plugins.claude.*]` accepts only `homonto` and `hud`. Install other plugins with `claude plugin install`. |

## A complete annotated example

```toml
schema_version = 2

[workflow]
root = "docs"

[repos]
app = "."

[skills.handoff]
source = "builtin:handoff"
scope  = "project"

[commands.grill]
source = "builtin:grill"
scope  = "user"

[engines.onto]
source = "builtin:onto"
scope  = "project"

[engines.to]
source = "builtin:to"
scope  = "project"

[workflows.h]
source = "builtin:h"
scope  = "project"

[tooling]
shell_proxy = "rtk"

[tmp]
dir = ".tmp"

[plugins.opencode.permission-observer]
source = "permission-observer"

[settings.opencode]
model = "anthropic/claude-opus-5-5"

[tui.opencode]
theme = { name = "gruvbox", mode = "system" }

# Coordinator and workflow agents are configured independently.
[subagents.homonto.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.engine.explorer.opencode]
model = "anthropic/claude-haiku-5-5"
[subagents.engine.implementer.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.engine.reviewer.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.engine.skeptic.opencode]
model = "anthropic/claude-opus-5-5"
variant = "high"
# Override only the variant for onto's skeptic.
[subagents.engine.onto.skeptic.opencode]
variant = "max"
[subagents.h-analyst.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.h-review.opencode]
model = "anthropic/claude-opus-5-5"
```

Here `onto-skeptic` keeps the shared skeptic model and uses `max` instead
of `high`. See [engine role defaults](#engine-role-defaults) for precedence
and inheritance.
