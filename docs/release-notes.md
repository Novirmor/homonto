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
[installation guide](https://github.com/Novirmor/homonto/blob/v0.43.0/docs/guides/installation.md).
Earlier releases: [CHANGELOG.md](https://github.com/Novirmor/homonto/blob/main/CHANGELOG.md).

### v0.43.0 — Generic presets for Kilo, Crush, Pi and custom hosts

All three binaries are stamped v0.43.0. The embedded catalog is 0.43.0
(onto 0.31.0, to 0.28.0, h 0.20.0, no 0.6.0 and four experts at 0.1.0).

- Choose `harnesses = ["generic"]` and one
  [preset](https://github.com/Novirmor/homonto/blob/v0.43.0/docs/guides/generic.md)
  for project and user resources. Share your own TOML preset as a local file
  or a digest-pinned remote archive. Changing the preset moves managed files.
- The generic adapter merges only the `homonto` MCP entry. Other servers and
  settings survive updates and snapshot undo. `doctor` checks local files
  and executables. Workflow enforcement requires a role-aware hook integration.
- Claude Code applies shell policy to `Monitor` commands and recognizes the
  built-in `web-fetch` agent when no local agent shadows it.
- Antigravity recognizes namespaced MCP calls and the host's runtime paths.
  When a command and skill share a name, only the skill is installed.
- `doctor` checks declared tooling across the config root and named repositories.

Upgrade all installed binaries together. Run `homonto plan`, review moves
and removal of duplicate Antigravity command links, then run `homonto apply`
and restart the host.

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
