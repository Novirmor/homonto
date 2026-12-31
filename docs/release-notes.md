# Release notes

The `release` workflow publishes this file as the top of each GitHub release
(`--notes-file docs/release-notes.md --generate-notes`), followed by the
generated commit list. It holds the section for the release being tagged and
the standing known limitations. See the [release checklist](release-checklist.md).

## What's in this release

Four binaries, `homonto` (configuration projector), `onto` (evidence-gated
workflow), `to` (minimal workflow bookkeeper), and `no` (session-only task
router), for Linux, macOS, and Windows on amd64 and arm64. Each binary is a
separate archive. One `SHA256SUMS` covers all 24. Install with mise or the installer:
[installation guide](https://github.com/Novirmor/homonto/blob/v0.45.0/docs/guides/installation.md).
Earlier releases: [CHANGELOG.md](https://github.com/Novirmor/homonto/blob/main/CHANGELOG.md).

### v0.45.0 — Shared engine stages and the `no` CLI

All four binaries are stamped v0.45.0. The embedded catalog is 0.45.0
(onto 0.31.0, to 0.28.0, h 0.22.0, no 0.8.0 and four experts at 0.1.0).

- Workflow snapshots and runtime status share four stages: `plan`, `implement`,
  `verify`, and `finish`. Native phases and records stay intact. `to` needs a
  complete, valid plan to reach `verify`. An archived change with uncertain
  delivery shows `finish / reconcile`.
- The optional `no` binary routes a session-only task through implementation,
  checks, and review. `no next --json` uses the agent's report to choose the
  next step. It runs no checks or delivery commands and writes no records.
  Use `--base alias=branch` to start a `no` worktree from a local branch
  without switching the source checkout.
- `/h-address-feedback-batch` processes ready pull requests while others wait.
  `homonto plan` now shows pending changes to rendered agents.
- Antigravity uses the CLI settings file and merges permission lists with
  your rules. The project hook approves eligible Homonto calls without a
  default prompt. Publication still requires separate permission and approval.
  `doctor` recognizes commands provided by same-named skills.
- Claude Code applies coordinator policy when the main thread omits its role
  and points out-of-scope scratchpad calls to workspace scratch. Both hosts
  remind the coordinator to use native dialogs even for one clarification.

Upgrade installed binaries together. Run `homonto plan`, review the changes,
run `homonto apply`, and restart the host. Antigravity settings now go to
`~/.gemini/antigravity-cli/settings.json`. Review any obsolete entries in
`~/.gemini/config/config.json` yourself; apply leaves that file alone.

### Verification for v0.45.0

Compatibility tests passed with OpenCode 2.7.0 and Claude Code 2.1.358
against a scripted model. In a disposable project, a second apply was
clean and removing the packages preserved user settings on both hosts.
Antigravity 1.6.6 validated the plugin. Pi discovered the projected commands
and skills. Status relay tests passed for Kilo, Crush and Pi. Kilo and Crush
were unavailable for live discovery checks.

OpenCode's live evaluation with `opencode/deepseek-v4.1-flash-free` returned
partial results. The provider reported `provider.free-limit` during the run.
The release owner approved publishing v0.45.0 without a complete set of scores.

The release owner approved skipping these manual checks for v0.45.0 only:

- **Interactive OpenCode 2:** background service and local plugin loading,
  terminal panel, reload and unload, status and handoff, model context and
  compaction, idle notifications and the permission observer.
- **Trusted Claude Code project:** live loading of the coordinator, hooks,
  MCP server and status line.
- **Native GitHub draft prompts:** denial and approval with exact permissions,
  and refusal for unknown sessions, moved directories, changed bindings,
  cancellation, a mismatched service or an unregistered server.
- **Real GitHub sandbox:** denied and approved sends, receipt matching,
  changes to the actor, destination or PR commit IDs, and reconciliation
  after an uncertain send.

## Known limitations

- **Harness requirements.** OpenCode 2 runtime tools need a bound local
  service. Claude Code needs project trust for hooks and the MCP server.
  Headless clients without native questions cannot approve GitHub drafts.
- **`opencode.jsonc` comments are not preserved** by an apply that rewrites
  the file; it is written back as normalized JSON. No-op and link-only applies
  leave it alone.
- **The catalog ships only homonto's own content:** the onto, to, and no
  engines, the h workflow, experts, and standalone skills and commands. Bring
  third-party packages or agents as a `local:` path or a digest-pinned `remote:`
  source. Standalone local skills and commands are bring-your-own. homonto
  never re-resolves a pin to newer content on its own.
- **Secrets need `pass` or an environment variable** at apply time
  (`${pass:…}` / `${ENV}`). MCP configuration and its secrets are managed
  directly in your harness, apart from homonto's own runtime registration.
- **After moving or renaming a repository, run `homonto apply` again.**
  Project links are relative; reapplying refreshes absolute config bindings and
  user-scoped references. Foreign links are never adopted silently.
- **No workspace or onto-state migration.** Finish older work with its original
  release. Config schema 0/1 remains supported because it is still a live format;
  change conversion with registered worktrees is refused rather than rebinding
  them.
- **Antigravity support is experimental.** Named worker models were verified
  on `agy` 1.6.3 only, a role without a named model keeps whatever `Model` the
  coordinator passes, and the internal `h-analysis` skill has not been checked
  loading in Antigravity.
- **Agent permissions are not a sandbox.** The coordinator-only records policy
  still applies, but shell commands can execute arbitrary repository code.
  Permission rules do not enforce every effect of an allowed script.

Details: [README › Scope and limits](https://github.com/Novirmor/homonto/blob/main/README.md#scope-and-limits)
and [troubleshooting](https://github.com/Novirmor/homonto/blob/main/docs/guides/troubleshooting.md).
