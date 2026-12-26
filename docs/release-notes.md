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
[installation guide](https://github.com/Novirmor/homonto/blob/v0.42.1/docs/guides/installation.md).
Earlier releases: [CHANGELOG.md](https://github.com/Novirmor/homonto/blob/main/CHANGELOG.md).

### v0.42.1 — Post-install checks and safeguard dialog fixes

All three binaries are stamped v0.42.1. The embedded catalog is 0.42.1
(onto 0.31.0, to 0.28.0, h 0.20.0, no 0.6.0 and four experts at 0.1.0).

- Opt in to `/homonto-test` to check a project after installation. Run
  `/homonto-test help` for the integration, release and behavioral suites.
  Results include a Markdown table and JSON. No package enables it by default.
- A safeguard question can no longer bind to two assignments in the same
  session when requests arrive concurrently.
- The guides now distinguish engines, the `h` workflow and tasks, and
  correct the `onto` walkthrough.

Upgrade all installed binaries together. To enable the checks, add the
[standalone command and skill](https://github.com/Novirmor/homonto/blob/v0.42.1/docs/guides/catalog.md#standalone)
to `homonto.toml`. Run `homonto plan` and `homonto apply`, then restart
your coding assistant.

### Verification for v0.42.1

Docker compatibility checks passed with OpenCode 2.6.7 and Claude Code
2.1.358 using a scripted model. Antigravity plugin validation passed on the
host with `agy` 1.6.4. In a disposable project, the CLI installed the
standalone command and skill for all three harnesses. Reapplying left a
clean plan, and removal preserved the existing Claude Code settings.

**Owner-approved evaluation exception for v0.42.1 only.** The online
OpenCode run (`opencode/deepseek-v4.1-flash-free`) did not pass. Five of
24 scenarios completed before the one-hour timeout. The log shows 3/3 for
each engine's context recovery and 3/3 for leaving the commit to the
coordinator. The denied record edit check demonstrated the rule in 2/3
runs; the other run never triggered a denial. No final report was generated.

The bounded integer counterexample (0–255) timed out. The provider's free
usage limit interrupted the other 18 scenarios before they could be scored:

- Matching and stale worker evidence before verification; matching and
  stale untracked inputs after repair.
- Unbounded integer counterexample, final skeptic allocation and recheck
  selection, inline evidence, missing command output and shared draft review.
- Ticket-to-plan transfer, lost PR response recovery, preserving the assigned
  writer, cross-module planning, unfamiliar ownership delegation in both
  `to` and `onto`, denied push and a single local edit with `no`.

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
