# Release notes

The `release` workflow publishes this file as the top of each GitHub release
(`--notes-file docs/release-notes.md --generate-notes`), followed by the
generated commit list. It holds the section for the release being tagged and
the standing known limitations. See the [release checklist](release-checklist.md).

## What's in this release

Three binaries, `homonto` (configuration projector), `onto` (evidence-gated
workflow), and `to` (minimal workflow bookkeeper), for Linux, macOS, and
Windows on amd64 and arm64. Each binary is a separate archive, and one
`SHA256SUMS` covers them all. Install with mise or the installer:
[installation guide](https://github.com/Novirmor/homonto/blob/v0.42.0/docs/guides/installation.md).
Earlier releases: [CHANGELOG.md](https://github.com/Novirmor/homonto/blob/main/CHANGELOG.md).

### v0.42.0 — Root cause analysis, guided setup and versioned docs

All three binaries are stamped v0.42.0. The embedded catalog is 0.42.0
(onto 0.31.0, to 0.28.0, h 0.20.0, no 0.6.0 and four experts at 0.1.0).

- Use `/h-rca` to investigate a failure before editing code. Compare a
  failing example with a working one and get a read-only report in the
  conversation. Enable `[workflows.h]` to use it.
- Preview legacy `onto` changes with `onto migrate-light --all --dry-run`.
  Upgrade one with `onto migrate-light <change>` or all active changes
  with `onto migrate-light --all`. Completed archives stay intact.
- Choose OpenCode, Claude Code, experimental Antigravity or a combination
  in the installer. Enable `/no` or `h` without companion binaries. Scripts
  that answer guided setup prompts must include the `/no` question before
  `h`, then the harness choice when any package is selected.
- Worker safeguard stops now use a bounded, session-scoped reassessment
  process. A further attempt requires user clarification.
- Search the [documentation](https://novirmor.github.io/homonto/), switch
  release editions or look up a term in the glossary. Stable releases
  refresh GitHub Pages after publication.

Upgrade all installed binaries together, run `homonto plan` and
`homonto apply` in each project, then restart your coding assistant.

### Verification for v0.42.0

Docker compatibility checks passed with OpenCode 2.6.7 and Claude Code
2.1.358 using a scripted model. Antigravity plugin validation passed on the
host with `agy` 1.6.4. In disposable OpenCode and Claude Code projects the
CLI installed `/h-rca`, produced a clean plan after reapplying and preserved
user settings when removing the packages.

**Owner-approved exceptions for v0.42.0 only:** the free provider rejected
all 24 online OpenCode scenarios on `opencode/deepseek-v4.1-flash-free`
because of its usage limit. No scenario produced a score. We did not run
Claude Code model evaluations or the following manual checks:

- OpenCode's interactive panel, plugin lifecycle, tools, context, compaction,
  notifications and permission observer.
- Native GitHub draft approval, denial, cancellation, permission prompts
  and service, session, directory and binding mismatches.
- Live GitHub sandbox publication and receipts, changed identity,
  destination and PR commits, and uncertain-send reconciliation.
- Full apply, reapply and removal checks in trusted OpenCode and Claude Code
  sessions, including permission order, model variants, plugins, terminal
  settings, hooks, MCP and the status line.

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
  directly in your harness, apart from homonto's own Claude Code MCP server.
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
