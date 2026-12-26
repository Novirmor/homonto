# Example configurations

Complete setups you can copy, grouped by what you want to do. Unless a block
names another file, put the TOML in `homonto.toml`. Replace the model IDs with
ones your provider offers, and run `homonto plan` before `homonto apply`.

If you already have a config, merge the matching tables. TOML doesn't allow the
same table twice.

| Goal | Examples |
|---|---|
| [Set up an engine](#set-up-an-engine) | [Reviewed edits with `no`](#reviewed-edits-with-no) · [Solo developer on `to`](#solo-developer-on-to) · [Team on `onto`](#team-on-onto) · [All engines and `h`](#all-engines-and-h) · [Two engines on Antigravity](#two-engines-on-antigravity) |
| [Plan and review without an engine](#plan-and-review-without-an-engine) | [Tickets and PR review with `h`](#tickets-and-pr-review-with-h) · [Standalone skills with project context](#standalone-skills-with-project-context) |
| [Keep your own tools](#keep-your-own-tools) | [Your own MCP servers and skills](#your-own-mcp-servers-and-skills) · [Your own skills, commands and agents](#your-own-skills-commands-and-agents) · [Team secrets](#team-secrets) · [Personal setup for all projects](#personal-setup-for-all-projects) |
| [Customize what gets installed](#customize-what-gets-installed) | [Different models per role](#different-models-per-role) · [One catalog agent on its own](#one-catalog-agent-on-its-own) · [A pinned remote agent](#a-pinned-remote-agent) · [OpenCode plugins](#opencode-plugins) · [Turn off the runtime plugin](#turn-off-the-runtime-plugin) · [Shell proxy, code index and scratch directory](#shell-proxy-code-index-and-scratch-directory) |
| [Work across repositories](#work-across-repositories) | [Records inside the code repository](#records-inside-the-code-repository) · [Separate control directory and records](#separate-control-directory-and-records) · [Sibling repositories without schema 2](#sibling-repositories-without-schema-2) |
| [Share a setup with a team](#share-a-setup-with-a-team) | [Pin versions with mise](#pin-versions-with-mise) · [Check a fresh clone in CI](#check-a-fresh-clone-in-ci) |
| [Everyday commands](#everyday-commands) | [Prompts for engines and `h`](#prompts-for-engines-and-h) · [Check change status from a script](#check-change-status-from-a-script) · [Undo an apply](#undo-an-apply) · [Clean up finished work](#clean-up-finished-work) |

## Set up an engine

### Reviewed edits with `no`

`/no` runs in your current agent and keeps no records. In this example `no-explorer` inherits the implementer's
model and variant, and `no-skeptic` inherits the reviewer's. The installer
sets all four OpenCode models explicitly.

```toml
[engines.no]
source = "builtin:no"
scope  = "project"

[subagents.no-implementer.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.no-reviewer.opencode]
model = "anthropic/claude-opus-5-5"
```

```text
/no replace the hand-rolled retry loop in client.go with the backoff package we already vendor
```

### Solo developer on `to`

Use `homonto` and `to` from the same release. This setup keeps the plan
under `docs/tasks/` and sets models for the OpenCode agents in this
project. It leaves the global OpenCode model alone.

```toml
[engines.to]
source = "builtin:to"
scope  = "project"

[subagents.homonto.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.to-explorer.opencode]
model = "anthropic/claude-haiku-5-5"
[subagents.to-implementer.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.to-reviewer.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.to-skeptic.opencode]
model = "anthropic/claude-opus-5-5"
```

In a terminal, review the plan, confirm the apply, then create the task
directories:

```sh
homonto plan
homonto apply
to init
```

In a new OpenCode session in the project, try:

```text
/to add a --json flag to `notes list`
```

Run `to status` in a terminal to see active work. See the
[task lifecycle](to-workflow.md#the-flow) for where completed tasks go.

### Team on `onto`

Records live in `docs/`, committed with the code. In a new repository, run
`homonto init` first so `.homonto/` stays ignored. Put the following in
`homonto.toml` to give reviewers and skeptics stronger models and skeptics a
larger step budget.

```toml
[engines.onto]
source = "builtin:onto"
scope  = "project"

[subagents.homonto.opencode]
model = "anthropic/claude-opus-5-5"
steps = 1500

[subagents.onto-explorer.opencode]
model = "anthropic/claude-haiku-5-5"

[subagents.onto-implementer.opencode]
model = "anthropic/claude-sonnet-5-5"

[subagents.onto-reviewer.opencode]
model   = "anthropic/claude-opus-5-5"
variant = "high"

[subagents.onto-skeptic.opencode]
model   = "anthropic/claude-opus-5-5"
variant = "max"
steps   = 200
```

```console
$ homonto apply --yes && onto init
$ git add -A && git commit -m "Adopt onto"
```

```text
/onto-open add per-user rate limiting to the public API
/onto login fails when the email has uppercase letters
```

### All engines and `h`

The coordinator asks once per new task which engine fits, unless you name one.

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

[workflows.h]
source = "builtin:h"
scope  = "project"

[subagents.homonto.opencode]
model = "anthropic/claude-opus-5-5"

[subagents.onto-explorer.opencode]
model = "anthropic/claude-haiku-5-5"
[subagents.onto-implementer.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.onto-reviewer.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.onto-skeptic.opencode]
model = "anthropic/claude-opus-5-5"

[subagents.to-explorer.opencode]
model = "anthropic/claude-haiku-5-5"
[subagents.to-implementer.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.to-reviewer.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.to-skeptic.opencode]
model = "anthropic/claude-opus-5-5"

[subagents.no-implementer.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.no-reviewer.opencode]
model = "anthropic/claude-opus-5-5"

[subagents.h-analyst.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.h-review.opencode]
model = "anthropic/claude-opus-5-5"
```

```console
$ homonto apply --yes && onto init && to init
```

### Two engines on Antigravity

Use `to` for a small fix and `onto` for a change that needs a design and
verification record. Share the same workers' model choices, then increase
review effort for `onto` alone.

```toml
# homonto.toml
harnesses = ["antigravity"]

[engines.to]
source = "builtin:to"
scope  = "project"

[engines.onto]
source = "builtin:onto"
scope  = "project"

# Both engines use these defaults.
[subagents.engine.explorer.antigravity]
model  = "Gemini Hydrogen"
effort = "low"

[subagents.engine.implementer.antigravity]
model  = "Gemini Neon"
effort = "high"

[subagents.engine.reviewer.antigravity]
model  = "Gemini Carbon"
effort = "medium"

# Keep Carbon, but give the onto reviewer more reasoning effort.
[subagents.engine.onto.reviewer.antigravity]
effort = "high"
```

| Role | `to` | `onto` |
|---|---|---|
| Explorer | Hydrogen (Low) | Hydrogen (Low) |
| Implementer | Neon (High) | Neon (High) |
| Reviewer | Carbon (Medium) | Carbon (High) |
| Skeptic | Carbon (Medium) | Carbon (High) |

The skeptic inherits its own engine's reviewer settings. To give it a
different model, see [Override one role](antigravity.md#override-one-role).

```sh
homonto plan
homonto apply
agy plugin validate .agents/plugins/homonto --json
agy
```

## Plan and review without an engine

### Tickets and PR review with `h`

Spike issues and review or continue PRs without installing an engine.
(`/h-resolve-ticket` additionally needs an engine.)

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

```text
/h-spike-ticket acme/notes#42
/h-review-pr https://github.com/acme/notes/pull/57
/h-address-feedback 57
/h-resolve-conflicts acme/notes#57
/h-review-batch https://github.com/acme/notes limit 15
/h-address-feedback-batch https://github.com/acme/notes limit 15
```

### Standalone skills with project context

Use `grilling` and `handoff` (plus their `/grill` and `/handoff` slash
commands) without installing an engine, `h`, the coordinator or model blocks.
Optional domain and tracker conventions live in your own Markdown files:

```toml
# homonto.toml
[skills.grilling]
source = "builtin:grilling"
scope  = "project"

[skills.handoff]
source = "builtin:handoff"
scope  = "project"

[commands.grill]
source = "builtin:grill"
scope  = "project"

[commands.handoff]
source = "builtin:handoff"
scope  = "project"
```

```markdown
<!-- AGENTS.md -->
## Project context

- Domain and terminology: docs/agents/domain.md
- Issue tracker and ticket references: docs/agents/issue-tracker.md
- Triage labels (when used): docs/agents/triage-labels.md
```

```markdown
<!-- docs/agents/domain.md -->
# Domain context

Glossary and architecture decisions live in `docs/adr/`.

<!-- docs/agents/issue-tracker.md -->
# Issue tracker

Tickets are Linear IDs (for example `APP-123`). Read the ticket with the
project's configured Linear tool; do not modify ticket state from generic
skills.
```

```text
/grill stress-test the billing retry design against APP-123
/handoff APP-123 — summarize open questions and next steps
```

`homonto init`, `plan`, and `apply` never generate, modify, or prune
`AGENTS.md` or `docs/agents/*.md`. See [project context](project-context.md).

## Keep your own tools

### Your own MCP servers and skills

homonto doesn't manage MCP servers or skills you write yourself. Put them
where OpenCode looks; `apply` never touches them.

```jsonc
// ~/.config/opencode/opencode.jsonc (every project) or ./opencode.jsonc (this one)
{
  "$schema": "https://opencode.ai/config.json",
  "mcp": {"servers": {
    "codegraph": {"type": "local", "command": ["codegraph", "serve", "--mcp"]}
  }}
}
```

```text
~/.config/opencode/skills/house-style/SKILL.md   ← every project
.opencode/skills/house-style/SKILL.md            ← this project
```

homonto manages what it ships: engines, `h`, experts, builtin skills and
commands, agents, plugins and settings.

### Your own skills, commands and agents

Skills and commands are bring-your-own: write them straight into OpenCode's
directories. Agents can still come from your own content through `local:`.

```text
.opencode/
├── skills/release/SKILL.md
└── command/changelog.md
homonto/
└── subagents/security-review.md
```

```toml
[subagents.security-review]
source = "local:security-review"
scope  = "project"
```

`.opencode/skills/release/SKILL.md`:

```markdown
---
name: release
description: Use when cutting a release — bump the version, update CHANGELOG.md, tag, and push.
---

# Release

1. Run `task check`; stop on failure.
2. Move "Unreleased" entries in CHANGELOG.md under the new version heading.
3. Commit "release vX.Y.Z", tag `vX.Y.Z`, push the tag.
```

`.opencode/command/changelog.md`:

```markdown
---
description: Draft a CHANGELOG entry for the current branch.
---

Read `git log main..HEAD` and draft an "Unreleased" entry grouped by
Added / Changed / Fixed. $ARGUMENTS
```

`homonto/subagents/security-review.md` (copied as is; set its model
here, not in `homonto.toml`):

```markdown
---
name: security-review
description: Use to audit a diff for injection, authorization, and secret handling; returns ranked findings.
mode: subagent
model: anthropic/claude-opus-5-5
permissions:
  - {action: edit, resource: "*", effect: deny}
  - {action: shell, resource: "*", effect: deny}
  - {action: subagent, resource: "*", effect: deny}
---

Review the supplied diff. For each finding give file:line, severity, and the
smallest fix. Do not edit files.
```

### Team secrets

Your MCP servers live in the repository's `opencode.jsonc`, which you own.
Reference secrets with OpenCode's own `{env:…}` substitution so the committed
file never holds a value; each developer supplies them.

```jsonc
// opencode.jsonc — committed
{
  "$schema": "https://opencode.ai/config.json",
  "mcp": {"servers": {
    "github": {
      "type": "local",
      "command": ["github-mcp-server", "stdio"],
      "environment": {"GITHUB_PERSONAL_ACCESS_TOKEN": "{env:GITHUB_TOKEN}"}
    }
  }}
}
```

```sh
# .env.example — committed
GITHUB_TOKEN=
```

homonto's own `${ENV}` and `${pass:}` references still work in values it
manages, such as `[settings.opencode]`; see [secrets](secrets.md).

### Personal setup for all projects

Keep one config in a dotfiles repository and project it into your global
OpenCode config. Everything is `scope = "user"`.

```toml
# ~/dotfiles/ai/homonto.toml
[skills.handoff]
source = "builtin:handoff"
scope  = "user"

[skills.grilling]
source = "builtin:grilling"
scope  = "user"

[commands.handoff]
source = "builtin:handoff"
scope  = "user"

[commands.grill]
source = "builtin:grill"
scope  = "user"

[settings.opencode]
model       = "anthropic/claude-sonnet-5-5"
agents.title.model = "anthropic/claude-haiku-5-5"
update = "disable"

[tui.opencode]
theme  = { name = "gruvbox", mode = "system" }
scroll = { speed = 3, acceleration = false }

[tui.opencode.keybinds]
"app.exit" = ["ctrl+c", "<leader>q"]
```

```console
$ homonto apply --config ~/dotfiles/ai/homonto.toml
```

You now have `/handoff` and `/grill` in every project.

## Customize what gets installed

### Different models per role

Mix providers by role: cheap and fast where an agent reads, strong where it
judges.

```toml
[engines.to]
source = "builtin:to"
scope  = "project"

[subagents.homonto.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.to-explorer.opencode]
model = "openai/gpt-5-mini"
steps = 80
[subagents.to-implementer.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.to-reviewer.opencode]
model = "openai/gpt-5"
variant = "high"
[subagents.to-skeptic.opencode]
model = "anthropic/claude-opus-5-5"
variant = "high"
```

Changing a model and re-applying re-renders only the agents that use it.

### One catalog agent on its own

Use a shipped agent without installing its engine. Here the `onto` reviewer
becomes a general reviewer named `audit`:

```toml
[subagents.audit]
source = "builtin:onto-reviewer"
scope  = "project"

[subagents.audit.opencode]
model = "anthropic/claude-opus-5-5"
steps = 180
```

Not valid alongside `[engines.onto]`, which already installs
`onto-reviewer`; tune that one instead.

### A pinned remote agent

```toml
[subagents.reviewer]
source = "remote:https://example.com/agents/reviewer.tar.gz"
digest = "sha256:0000000000000000000000000000000000000000000000000000000000000000"
scope  = "project"
```

Apply fetches, validates, and checks the digest before writing anything; a
mismatch aborts. Roll back by restoring an earlier digest (served from
cache); reclaim cache with `homonto cache gc`. See
[remote sources](remote-sources.md).

### OpenCode plugins

```toml
[plugins.opencode.opencode-quota]
source = "@slkiser/opencode-quota"

[plugins.opencode.permission-observer]
source = "permission-observer"           # bundled

[plugins.opencode.experimental]
source  = "@acme/opencode-experiment"
enabled = false
```

### Turn off the runtime plugin

Keep the engine, but without the status panel and injected context:

```toml
[engines.to]
source = "builtin:to"
scope  = "project"

[plugins.opencode.homonto]
enabled = false

[subagents.homonto.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.to-explorer.opencode]
model = "anthropic/claude-haiku-5-5"
[subagents.to-implementer.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.to-reviewer.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.to-skeptic.opencode]
model = "anthropic/claude-opus-5-5"
```

### Shell proxy, code index and scratch directory

```toml
[engines.onto]
source = "builtin:onto"
scope  = "project"

[tooling]
shell_proxy = "rtk"        # you install rtk; homonto only tells the skills
code_intel  = "graphify"   # or "okf"

[tmp]
dir = ".tmp"

[subagents.homonto.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.onto-explorer.opencode]
model = "anthropic/claude-haiku-5-5"
[subagents.onto-implementer.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.onto-reviewer.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.onto-skeptic.opencode]
model = "anthropic/claude-opus-5-5"
```

After apply, `.tmp/` exists and is gitignored, and the skills carry generated
`references/tooling.md` and `references/tmp.md`:

```console
$ cat .homonto/catalog/skills/onto/references/tooling.md
…
## Shell proxy — rtk

Run `rtk --version`. On success, all subsequent shell operations in every
workflow phase go through rtk …
```

## Work across repositories

### Records inside the code repository

The config repository is also a source and holds the records.

```toml
schema_version = 2

[workflow]
root = "docs"
git  = "existing"

[repos]
app = "."
api = "../api"

[worktrees]
dir = "../execution"

[engines.to]
source = "builtin:to"
scope  = "project"

[subagents.homonto.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.to-explorer.opencode]
model = "anthropic/claude-haiku-5-5"
[subagents.to-implementer.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.to-reviewer.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.to-skeptic.opencode]
model = "anthropic/claude-opus-5-5"
```

```console
$ to new add-search --repo app --repo api --base api=main
$ homonto worktree create add-search --workflow to --repo app --base main --branch to/add-search --json
$ homonto worktree create add-search --workflow to --repo api --base main --branch to/add-search --json
```

### Separate control directory and records

```text
/work/control/   homonto.toml (not Git)
/work/records/   managed records repository
/work/api/  /work/web/   sources
/work/execution/ worktrees
```

```toml
# /work/control/homonto.toml
schema_version = 2

[workflow]
root = "../records"
git  = "managed"

[repos]
api = "../api"
web = "../web"

[worktrees]
dir = "../execution"

[integration.api-web-contract]
repos   = ["api", "web"]
repo    = "web"
cwd     = "tests/contract"
command = ["npm", "run", "contract"]

[integration.api-unit]
repos   = ["api"]
repo    = "api"
cwd     = "."
command = ["go", "test", "./..."]

[engines.onto]
source = "builtin:onto"
scope  = "project"

[engines.no]
source = "builtin:no"
scope  = "project"

[subagents.homonto.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.onto-explorer.opencode]
model = "anthropic/claude-haiku-5-5"
[subagents.onto-implementer.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.onto-reviewer.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.onto-skeptic.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.no-implementer.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.no-reviewer.opencode]
model = "anthropic/claude-opus-5-5"
```

A session from setup to cleanup:

```console
$ cd /work/control
$ homonto apply --yes
$ homonto workspace init --yes                       # creates /work/records with an initial commit
$ onto init

# An onto change spanning both repositories
$ onto new versioned-api --repo api --repo web --base api=main --base web=main
$ homonto worktree create versioned-api --workflow onto --repo api --base main --branch onto/versioned-api --json
$ homonto worktree create versioned-api --workflow onto --repo web --base main --branch onto/versioned-api --json
$ homonto workspace task create versioned-api --engine onto --change versioned-api --repo api --repo web --isolation worktree
#   … build in the returned worktree paths …
$ homonto workspace task check versioned-api --writers-paused
$ homonto workspace checkpoint --path changes/versioned-api/notes.md --message "Record decisions"

# A `no` task in parallel, on another repository
$ homonto workspace task create tidy-logs --engine no --repo web --isolation existing
```

`api-web-contract` runs whenever `api` or `web` changed; `api-unit` only
when `api` changed. Each command reads `$HOMONTO_INTEGRATION_CONTEXT` for the
checkout paths.

### Sibling repositories without schema 2

No `schema_version`: the config checkout is the implicit main source.

```toml
[repos]
api    = "../api"
shared = "../libs/shared"

[engines.onto]
source = "builtin:onto"
scope  = "project"

# Installed into ../api only
[skills.handoff]
source = "builtin:handoff"
scope  = "project"
repo   = "api"

[subagents.homonto.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.onto-explorer.opencode]
model = "anthropic/claude-haiku-5-5"
[subagents.onto-implementer.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.onto-reviewer.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.onto-skeptic.opencode]
model = "anthropic/claude-opus-5-5"
```

```console
$ homonto plan
repos (repo-tagged project resources project only into their named repo):
  api  /work/api
  shared  /work/libs/shared
opencode:
  …
opencode@api:
  + skill.handoff = …
$ onto new add-pagination --repo api
```

## Share a setup with a team

### Pin versions with mise

Commit both files so every developer and CI run the same binaries and the
same projection:

```toml
# mise.toml
[tool_alias]
homonto = "github:Novirmor/homonto"
onto    = "github:Novirmor/homonto"

[tools]
homonto = { version = "0.42.0", matching_regex = "^homonto_" }
onto    = { version = "0.42.0", matching_regex = "^onto_" }
```

```console
$ mise install
$ homonto apply
```

Upgrading later:

```console
$ mise use homonto@latest onto@latest
$ homonto update
$ git commit -am "Upgrade homonto to latest"
```

### Check a fresh clone in CI

For the [team `onto` setup](#team-on-onto), commit the projected
files and the [pinned `mise.toml`](#pin-versions-with-mise).
On a fresh checkout, Git restores the links but not their targets in
`.homonto/` or empty directories under `docs/`. Rebuild them before checking
the plan. Check Git separately so `apply` cannot hide changes to the
committed projection:

```yaml
# .github/workflows/homonto.yml
name: homonto
on: [pull_request]
jobs:
  projection:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: jdx/mise-action@v2
      - run: |
          homonto apply --yes
          onto init
          homonto plan --exit-code
          onto doctor --quiet
          changes=$(git status --porcelain --untracked-files=all)
          if [ -n "$changes" ]; then
            echo "$changes"
            exit 1
          fi
```

This checks files Git can see. It cannot compare ignored state or a
developer's global settings. Use `homonto status --exit-code` in a workspace
that has already been applied (`2` pending, `3` drift). `homonto plan
--exit-code` returns `2` when another apply is pending.

## Everyday commands

### Prompts for engines and `h`

From OpenCode, with the packages installed:

```text
# Let the coordinator pick (it asks once, with a recommendation)
/onto add CSV export to the reports page

# Explicit paths
/onto-open redesign the permission model for shared notebooks
/onto the importer drops the last row when the file has no trailing newline
/to add a --dry-run flag to the sync command
/no bump the Go toolchain to 1.26.12 and fix any vet findings

# Endpoints and pauses
/onto add CSV export — stop after design so I can review it
/to-plan migrate the cron jobs to the scheduler; plan only

# Resume after a break or a context reset
/onto
/to

# GitHub
/h-resolve-ticket acme/reports#112
/h-resolve-conflicts acme/reports#118
/h-review-batch https://github.com/acme/reports author bob

# Utilities
/grill the plan in docs/changes/csv-export/design.md
/handoff focus on the remaining verify findings
```

### Check change status from a script

```console
$ onto status
csv-export: build — skeleton ok

$ onto gate csv-export --json | jq -r '.[]? | select(.blocking) | "\(.header): \(.set_command // .question)"'
$ onto state csv-export --json | jq '{phase, derived_phase, pending_gates}'
$ to status --all --json | jq '.tasks[] | "\(.change) \(.phase)"'
$ homonto workflow snapshot --json | jq '.'
$ onto graph --json | jq '.cycles'
$ onto doctor --quiet && echo healthy
```

### Undo an apply

```console
$ homonto apply --snapshot --yes
$ homonto snapshot list
$ homonto snapshot undo <apply-id>
undo apply <apply-id>? [y/N] y
```

Undo refuses without changing anything if a managed value was edited after
the apply.

### Clean up finished work

An abandoned onto change keeps its record in `changes/` and reserves its
name. Cleanup archives it and removes any clean, integrated worktrees; it
refuses while record files are uncommitted:

```console
$ onto abandon spike-x
spike-x: abandoned (was at phase open)
$ onto cleanup list
onto/spike-x	blocked	identity=13a7e345	changes/spike-x
  archive: changes/archive/2026-10-27-spike-x
  blocked: cleanup: workflow records have uncommitted or ignored content; preserve/checkpoint it before archiving: ?? docs/changes/spike-x/onto-state.yaml
?? docs/changes/spike-x/proposal.md
$ git add docs/changes && git commit -m "Abandon spike-x"
$ onto cleanup preview spike-x
onto/spike-x	cleanup-pending	identity=13a7e345	changes/spike-x
  archive: changes/archive/2026-10-27-spike-x
  apply: onto cleanup apply spike-x --identity 13a7e345 --yes
$ onto cleanup apply spike-x --identity 13a7e345 --yes
onto/spike-x	cleanup-complete	identity=13a7e345	changes/archive/2026-10-27-spike-x
$ onto new spike-x
created change "spike-x" at …/docs/changes/spike-x
```

Across `to` and `onto`, from a control directory:

```sh
homonto workflow cleanup list --json --config /work/control/homonto.toml \
  | jq -r '.items[] | select(.status == "cleanup-pending") | "\(.workflow) \(.change) \(.identity)"'
```

The coordinator does this for you when it closes a change. For blockers and
retries, see [clean up finished changes](workflow-cleanup.md).
