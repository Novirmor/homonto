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
[installation guide](https://github.com/Novirmor/homonto/blob/main/docs/guides/installation.md).
Earlier releases: [CHANGELOG.md](https://github.com/Novirmor/homonto/blob/main/CHANGELOG.md).

### v0.41.1 — Safer snapshot recovery and OpenCode permission replies

All three binaries are stamped v0.41.1. The embedded catalog is 0.41.1
(onto 0.31.0, to 0.28.0, h 0.19.0, no 0.6.0 and four experts at 0.1.0).

- `homonto recover` checks every recorded state file on disk before restoring
  files. It refuses unknown repositories and unrecognized state. A failed
  removal now leaves the recovery open for retry. Older snapshots that lack
  a matching checkpoint may require manual inspection.
- OpenCode now discards late permission replies when the workflow runtime
  restarts, even if the new process reuses the same request ID. Run
  `homonto apply` and restart OpenCode to pick up the updated plugins.
- Cancelling task and cleanup commands now stops Git checks. Once a worktree
  operation is journaled, it finishes updating the registry. A cancelled
  cleanup can be retried with the same identity.

### Verification for v0.41.1

Docker compatibility checks passed with OpenCode 2.6.7 and Claude Code
2.1.358 using a scripted model. Antigravity plugin validation passed on the
host with `agy` 1.6.4. A local two-process test reproduced the late permission
reply on the previous version and confirmed the fix.

OpenCode evaluations on `opencode/deepseek-v4.1-flash-free` were incomplete.
Five of 24 scenarios finished. Recovering a lost PR creation response,
resuming a `to` task and leaving the commit to the coordinator each scored
3/3. Stopping at a denied push and at a denied record edit each scored 2/3;
each had one run with no denial observed. The provider's free limit prevented
the other 19 from finishing, including a retry after fixing a missing initial
commit in the skeptic-selection fixture. Claude Code model evaluations were
not run.

**Manual checks waived by the owner for v0.41.1 only:** OpenCode's interactive
panel, plugin lifecycle, tools, context, compaction, notifications and
permission observer; native GitHub draft approval, denial and cancellation
and service/session mismatch checks; live GitHub sandbox publication,
receipt, changed identity, destination and PR commit checks and uncertain-send
reconciliation; and apply, reapply and removal in trusted OpenCode and
Claude Code projects.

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
