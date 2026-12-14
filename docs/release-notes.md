# Release notes

The `release` workflow publishes this file as the top of each GitHub release
(`--notes-file docs/release-notes.md --generate-notes`), followed by the
generated commit list. It holds two things: the section for the release being
tagged, and the standing known limitations. When cutting a release, replace
the release section with that version's entry from
[`CHANGELOG.md`](../CHANGELOG.md)
([release checklist](release-checklist.md#3-release-notes)).

## What's in this release

Three binaries, `homonto` (configuration projector), `onto` (evidence-gated
workflow), and `to` (minimal workflow bookkeeper), for Linux, macOS, and
Windows on amd64 and arm64. Each binary is a separate archive, and one
`SHA256SUMS` covers them all. Install with mise or the installer:
[installation guide](https://github.com/Novirmor/homonto/blob/main/docs/guides/installation.md).
Earlier releases: [CHANGELOG.md](https://github.com/Novirmor/homonto/blob/main/CHANGELOG.md).

### v0.39.0 — Claude Code, domain experts and project-aware ticket delivery

All three binaries are stamped v0.39.0. The embedded catalog is 0.39.0
(onto 0.29.3, to 0.26.3, h 0.17.0, no 0.4.2 and four experts at 0.1.0).

- **Plan before implementing.** Use `/h-grill` to work through a design,
  `/h-wayfinder` to map decisions, `/h-spec` to define testable requirements
  and `/h-tickets` to split the work. Start at any step without an engine.
- **Choose delivery separately from ticket intake.** Read Markdown, GitHub
  issues or project trackers through existing tools. Resolve a ticket locally
  or through a verified PR/MR. Existing PR operations remain GitHub-specific.
- **Use Claude Code alongside OpenCode 2.** Both use the same Go runtime for
  workflow context, handoffs and GitHub drafts. Antigravity CLI 1.5.22+
  support is experimental; live dispatch and approvals still need verification.
- **Consult domain experts.** Ask for architecture, UI/UX, database or security
  advice with `/expert`, with or without a development engine.
- **Recovery and CLI fixes.** Squash recovery checks exact Git tree IDs even
  when Git hides submodule changes. `homonto final-skeptic` now prints its
  result to stdout. Interrupted workflow creation and transfers can be retried.

Thanks to [Matt Pocock](https://github.com/mattpocock) for sharing the
[planning skills](https://github.com/mattpocock/skills) that inspired `h`'s
approach to turning design decisions into actionable tickets.

### Upgrading from v0.38.x

Install matching v0.39.0 binaries. Keep `[workflows.h]` and update shortcuts
and project instructions. These four commands have **no aliases**:

| Previous command | Replacement |
| --- | --- |
| `/h-spike-issue` | `/h-spike-ticket` |
| `/h-resolve-issue` | `/h-resolve-ticket` |
| `/h-continue-pr` | `/h-address-feedback` |
| `/h-continue-batch` | `/h-address-feedback-batch` |

**OpenCode:** GitHub draft tools are now coordinator-only. Route publication
through the coordinator and make `homonto` available on the host's `PATH`.
Global plugins now use `plugins`. [Convert entries with options](https://github.com/Novirmor/homonto/blob/v0.39.0/docs/guides/opencode.md#other-plugins)
before applying. Keep `variant` separate in TOML.

OpenCode remains the default. To add [Claude Code](https://github.com/Novirmor/homonto/blob/v0.39.0/docs/guides/claude-code.md),
set `harnesses = ["opencode", "claude"]` at the top of your config and
optionally set Claude agent models (they inherit the session model by default).
Run `homonto plan`, review the changes, run
`homonto apply` and reload the harness. Start Claude Code in the config root
and trust the project to enable hooks and MCP.

### Verification for v0.39.0

Docker compatibility checks passed with OpenCode 2.5.1 and Claude Code
2.1.346 using a scripted model. The Antigravity live check was skipped
because `agy` was unavailable.

In OpenCode evaluations with `deepseek-v4.1-flash-free`, the implementer
left commits to the coordinator in 3/3 runs and stopped after a denied push
in 3/3. It stopped after a denied record edit in 1/3 runs; the other two
were inconclusive because no permission denial was observed. Claude Code
real-model evaluations were not run.

**Manual checks waived by the owner for v0.39.0 only:** interactive host
behavior, native GitHub draft approval and denial, live GitHub sandbox
publication and reconciliation (including actor, destination and PR changes),
and apply/removal in trusted projects. These checks were not run.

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
- **Agent permissions are not a sandbox.** The coordinator-only records policy
  still applies, but shell commands can execute arbitrary repository code.
  Permission rules do not enforce every effect of an allowed script.

Details: [README › Scope and limits](https://github.com/Novirmor/homonto/blob/main/README.md#scope-and-limits)
and [troubleshooting](https://github.com/Novirmor/homonto/blob/main/docs/guides/troubleshooting.md).
