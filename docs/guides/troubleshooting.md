# Troubleshooting

Start in the directory containing `homonto.toml`. Pick the first symptom
you see:

| Symptom | First check | Where to look |
|---|---|---|
| The shell can't find a binary or shows the wrong version | `homonto version` | [Installation and PATH](#installing) |
| A model, key or table causes an error | `homonto plan` | [Config errors](#loading-the-config) |
| A link is broken, a file conflicts or the model hasn't changed | `homonto status` | [Apply and file conflicts](#applying) |
| A command appears locally but CI fails | Check whether the runner has `.homonto/` | [Fresh checkouts](#fresh-checkouts) |
| A script captures no output or exits unexpectedly | Check stdout, stderr and the exit code | [Scripting](#scripting) |
| A change won't advance | `onto gate <change>` or `to status` | [onto](#onto) · [to](#to) |
| A worktree or old task blocks cleanup | `homonto workspace inspect` | [Workspaces](#workspaces) |
| A ticket or PR command is missing | Check `[workflows.h]` | [Planning and tickets](#planning-and-tickets) |
| An assistant can't see the commands or tools | `homonto doctor` | [OpenCode](#opencode) · [Claude Code](#claude-code) · [Antigravity](#antigravity) · [Generic presets](#generic-presets) |

## Installing

**`homonto: command not found` after the installer.** The installer never
edits your shell profile; it prints an `export PATH=…` line. Run it, add it
to `~/.bashrc` / `~/.zshrc`, and open a new shell.

**mise installed `homonto` but `onto`/`to` print the wrong version or are
missing.** Your mise is too old to honor `matching_regex` and installed the
`homonto` archive under every alias. Run `mise self-update` (2026.10.19 is
verified), then `mise install`. Check with `mise exec -- onto version`.

**Checksum mismatch.** The download didn't match `SHA256SUMS`, so nothing was
installed. Retry; compare against the release page's `SHA256SUMS` if it
persists.

**`go build .` fails: output "homonto" already exists and is a directory.**
A local `homonto/` content directory sits next to `main.go`. Build to a path:
`go build -o ./bin/homonto .`, or use `go install .` / `task build`.

**Version prints a development string.** Plain `go install` doesn't stamp
versions. Use a release, mise, or `task install`.

**New binary, old skills.** Installing a binary doesn't touch projected
content. Run `homonto update` in each workspace. `onto doctor` / `to doctor`
report version skew until you do.

## Loading the config

Errors name the file, the key, and usually the fix:

| Error contains | Fix |
|---|---|
| `subagents.<name>.opencode model is required` | Set a model for the named agent or its [shared engine role](configuration.md#engine-role-defaults). The `homonto` coordinator needs its own block. |
| `declares a model override, but its source "local:…" is not builtin:` | Remove the block; put `model:` in the local agent file. |
| `is a workflow, not an engine` | Move `builtin:h` to `[workflows.h]` (or `onto`/`to`/`no` to `[engines]`). |
| `unknown configuration fields` + `[frameworks.…]` | Rename to `[engines.*]` / `[workflows.*]`. |
| `models.opencode.<tier> is an unknown table` | Model tiers were removed; use per-agent `[subagents.<name>.opencode]`. |
| `is missing required scope` | Add `scope = "project"` or `"user"`. |
| `is tune-only; scope, repo, mode… would be ignored` | A block without `source` tunes an installed agent; remove declaration fields or add a `source`. |
| `homonto no longer manages MCP servers` / `settings.opencode key "mcp" is not accepted` | Move the servers into your own `opencode.jsonc` and delete the `[mcps.*]` tables. Servers an earlier apply wrote are already there. |
| `your own skills are bring-your-own` / `your own commands are bring-your-own` | Put the files in `.opencode/skills/` / `.opencode/command/` (or the `~/.config/opencode/` equivalents) and delete the table. Links an earlier apply made stay in place. |
| `settings.opencode` key `plugins` or `plugin` is reserved | Use `[plugins.opencode.<name>]` for a string entry, or configure a package with options [directly in OpenCode](opencode.md#other-plugins). |
| `OpenCode has no effort setting` | Use `variant`. |
| `targets … codex` | Choose from `opencode`, `claude` and `antigravity`. |
| `[tmp] takes only dir` | `[tmp]` has one key, `dir`. |

## Applying

**`error: env var X is not set` / pass errors.** A secret couldn't resolve;
nothing was written. Set the variable, install `pass`, or add the entry.

**Conflict on a skill, command, or agent link.** A real file or a foreign
symlink is at the target. homonto never overwrites it. Move it away and
re-apply.

**A tool file is "unparseable".** Fix or restore the JSON; homonto won't
overwrite what it can't parse.

**Comments disappeared from `opencode.jsonc`.** Any apply that rewrites that
file normalizes it to JSON. No-op and link-only applies keep comments.

**Something I added by hand was pruned.** A declared resource that exactly
matched disk was adopted; removing the declaration then prunes it. The TOML
is the source of truth for what it declares.

**Moved the repository; links look broken.** Run `homonto plan` and
`homonto apply` from the new path; eligible links are repaired. If a
conflict remains, inspect the link and `.homonto/state.json`.

**Changed a model, agent didn't change.** Run `homonto plan` and
`homonto apply`, then open a fresh session. If the agent still uses the
old model, check for a [per-agent override](configuration.md#engine-role-defaults)
and use `homonto explain subagent <name>` to find the file your assistant loads.

**Plan says `No projection changes; catalog re-materialization pending`.**
Expected after a binary upgrade, a model change, or a `[tmp]`/`[tooling]`
change: generated catalog content must be rewritten but no projected link
moves. `homonto plan` lists rendered subagent files that will change and shows
model and effort changes when available. Run `homonto apply`; it reports
`No projection changes; catalog re-materialized.`

## Fresh checkouts

**`homonto plan --exit-code` returned `2` after a clean clone.** Git
restores the project's links, but `.homonto/catalog/` lives on each
developer's machine. A pending apply here can mean missing local files.

1. Run `homonto plan` and check the destinations.
2. Run `homonto apply` to build the catalog. For an `onto` project, run
   `onto init` to recreate empty record directories that Git omitted.
3. Run `homonto plan --exit-code` again. Expect exit `0`. Review
   `git status --short` for changed or new files.

For automation, use the [CI example](examples.md#check-a-fresh-clone-in-ci) to
catch missing files even when `apply` recreates them.

## Scripting

**Captured nothing.** Human-readable output such as `homonto version` goes
to stderr. Use `homonto version 2>&1` to capture it. For machine-readable
results, keep diagnostics separate. For example, from the config root:

```sh
policy=$(homonto final-skeptic to) || exit 1
printf 'Final review policy: %s\n' "$policy"
```

If this prints an empty policy, check `homonto version`. Versions before
v0.39.0 printed the policy to stderr.

**Exit codes.** `plan --exit-code`: `2` pending. `status --exit-code`: `2`
pending, `3` drift. `onto doctor --quiet` / `to doctor --quiet`: non-zero on
findings.

## onto

**Mutating commands refuse: "has no [engines.onto] table" / "run `homonto apply`".**
Declare `[engines.onto]` and apply. `[workflows.h]` alone doesn't install
onto.

**`advance` refuses.** Run `onto gate <change>` and resolve the first blocking
item. Missing `design.md` requires the design itself. A stale verification
requires fresh checks. Non-blocking build settings do not explain a refusal.

**`advance` to close refuses: dirty worktree.** `onto dirt <change>` shows
each path classified. Commit this change's own records and resolve `source`
paths; another change's records never block.

**`close` refuses.** Check in order: phase is `close`; artifacts exist;
`verify-result pass` with one passing `Result:` line; no source commits since
that pass (re-verify, or reopen for a real fix); `onto merge-deltas` done;
`guides`, `integration`, `close-confirmed`, base anchors recorded;
dependencies integrated; clean source.

**`complete-integration` rejects `merge:<sha>`.** It must be a real two-parent
merge containing the verified candidate, reachable from the recorded base
branch. Squash, rebase, and fast-forward merges don't qualify. Merge with
`git merge --no-ff`, or open a PR and record `pr:<url>`.

**Archived change still shows "integration pending".** Record a receipt for
**every** selected repository (`--repo <alias>` each). If archiving was
interrupted, rerun `onto close <change>` first.

**`evidence record`: unknown Scenario-ID.** Declare it once: in a delta spec
under a scenario, or (with no delta files) on its own line in `tasks.md` or
`verification.md`. Delta files live at `specs/<capability>.md`.

**Repeated verify failures.** Three or more failed rounds while still failing
is a doctor finding: decide to accept the deviation or keep fixing.

## to

**Mutating commands refuse.** Declare `[engines.to]` and apply.

**`to done --verified` refuses a new completion.** Run `to doctor` to check
the plan. Finish unchecked tasks, include `Final Verify:` and supply the
actual result via `--evidence`. If the goal already holds and no tasks were
needed, use the [no-change form](to-reference.md#to-done).

**`to done` refuses a scoped change.** Every selected repository must be clean
and Git-readable. Commit or resolve the listed paths, or restore a removed
`[repos]` alias.

**Change is `done` but still in `tasks/`.** An interrupted archive. Re-run
the same finishing command (`to done <name> --verified` or
`to abandon <name>`).

**"another to command is in progress (lock held at …)".** A concurrent
command, or a killed one. A lock whose pid is gone is reclaimed
automatically; a lock with no readable pid must be removed by hand.

## Workspaces

**`worktree create` refuses the base.** It must match the change's frozen
commit **and** target branch. Choose targets at `onto new` / `to new` with
`--base alias=branch`.

**Can't reuse a change name.** An abandoned onto record still in
`changes/<name>/`, or a retained worktree binding, reserves it. Run
`onto cleanup preview <name>` (or `to cleanup preview <name>`), resolve any
blocker it lists, then `cleanup apply <name> --identity <id> --yes`.

**`cleanup apply` refuses.** `ineligible` means the change is still active or
an onto integration receipt is missing: finish or abandon it. `blocked` names
the reason: uncommitted or ignored record files (commit them), a dirty
worktree or one whose HEAD left its retained branch, or two generations with one name (pass the
`--identity` from `cleanup list`).

**Managed mutation blocked: pending checkpoint.** Fix the Git identity or hook
problem, run `homonto workspace recover`, inspect state, then continue.

**`worktree remove` refuses although `git status` is clean.** Check for
ignored files, submodule changes, `assume-unchanged` / `skip-worktree`
entries, and whether the target branch locally contains the worktree HEAD.

## Planning and tickets

**`/h-continue-pr` disappeared.** Use `/h-address-feedback`. Four commands
were [renamed in v0.39.0](installation.md#renamed-h-commands). If you only
see the old names, check `homonto version`, run `homonto plan` and
`homonto apply` in the config root, then reload the assistant.

**`/h-grill` works but `/h-resolve-ticket` asks for an engine.** Only
implementation needs `no`, `to` or `onto`. [Add an engine](h-workflow.md#install)
and reapply, or use `/h-spike-ticket` for a research brief.

**`/h-tickets` returned drafts instead of creating issues.** Check the
[project's tracker and delivery instructions](project-context.md#ticket-intake-and-delivery-for-h).
A reader alone cannot create tickets. Provide a destination and an available
writer, then approve the proposed batch.

## OpenCode

**No workflow panel or context.** Check that OpenCode 2 can find `homonto`
on `PATH`. Target OpenCode with onto, to or h, or declare
`[plugins.opencode.homonto]`. Run `homonto apply` and open a session in
the config root. Use `/reload` to reload the plugin.

**`service_metadata_missing`.** Run `opencode service start` before starting
`opencode run`. A standalone server cannot authorize workflow tools.

**Multiple implementers editing the same checkout.** Check whether more than
one OpenCode service uses the same session database. Use one service per data
directory. If you see duplicate writers, pause them and compare the current
diff with their assignments before resuming the remaining work once.

**GitHub draft tools fail.** They need `[workflows.h]`, OpenCode 2's bound
local service, and native question support; headless clients can't approve.

**Removed workflow bridge.** Delete `workflow_bridge` and any
`source = "homonto-workflow"` declaration. Use
`[plugins.opencode.homonto]` to override the default.

## Claude Code

**No coordinator or runtime tools.** Start `claude` in the
[trusted config root](claude-code.md#trust-the-config-root) and run
`homonto doctor`. Check that the package targets `claude` and that the
session can find `homonto` on `PATH`.

**Project `agent` or `statusLine` conflict.** Check `.claude/settings.json`.
Choose which value should control the session, or disable the corresponding
[plugin or status line](claude-code.md#homontos-plugins).

## Antigravity

**`agy models` lists a model, but `invoke_subagent` rejects it.** The session
and its workers can have different model choices. For example, in a Gemini
session on `agy` 1.6.3, the CLI listed `Claude Sonnet 5.5 (Medium)` but
rejected it for a worker. Pick a name from the dispatch error's choices,
then run `homonto plan` and `homonto apply`. homonto does not pick a
replacement for you.

**The worker's Markdown file has no `model:` line.** For a named model,
check `[subagents.engine.<role>.antigravity]` in `homonto.toml` and run
`/hooks` inside `agy`. The `PreToolUse` hook supplies the display name at
dispatch. Only [native tiers](antigravity.md#let-antigravity-pick-a-model)
appear as `model:` in the generated file.

**The config rejects `effort`.** Use `model = "Gemini Neon"` with
`effort = "high"`, or `model = "Gemini Neon (High)"` without `effort`.
Check for an inherited effort before using a full display name or a tier.
For Antigravity, omit `variant`, `#high` and provider prefixes.

**The plugin validator warns about missing skill names.** Run
`agy plugin validate .agents/plugins/homonto --json` from the project root.
The CLI can infer a command skill's name from its directory. Check other
findings separately, then run `homonto doctor` to check the MCP command.

## Generic presets

**`doctor` finds the files but the host does not list a command.** Check
the [preset's command directory](generic.md#preset-paths) and the resource's
`scope`. Pi uses prompts, while Crush prefixes project commands with
`project:`. See the [host discovery checks](generic.md#check-the-installation).

**The MCP server starts but rejects a call.** The server needs a fresh
binding for each call. Check that the [hook integration](generic.md#runtime-and-safety-enforcement)
forwards the acting agent's identity and replaces the arguments with the
hook response before dispatching the tool.

**Planning reports a foreign `homonto` server.** Check the `mcp` or
`mcpServers` object in the file named in the error. Move or rename your
existing `homonto` entry, or configure `mcp_file` to use another file the
host reads. Leave unrelated servers in place.
