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

### v0.40.0 — Shared engine roles and evidence-bound delivery

All three binaries are stamped v0.40.0. The embedded catalog is 0.40.0
(onto 0.30.0, to 0.27.0, h 0.18.0, no 0.5.0 and four experts at 0.1.0).

- Share engine role models and variants through
  `[subagents.engine.<role>.<harness>]`; override individual engines through
  `[subagents.engine.<engine>.<role>.<harness>]`. Existing per-agent blocks
  retain precedence. Workflow subagents remain separately configured.
- `no` now includes a read-only `no-explorer`. Across engines, an explorer
  without a model inherits its implementer's model and a skeptic inherits its
  reviewer's, including variant or effort. On Claude and Antigravity this may
  replace inherited session defaults with the paired role's explicit model.
- **Breaking (`onto`):** `onto light`, `/onto-light` and `onto advance --to
  build` are retired. Run `onto set workflow <change> full` to resume a legacy
  change in design. Existing artifacts are preserved; review the proposal,
  complete the design and plan, and verify again. Archives need no upgrade.
- `onto evidence pack` prepares a pending verification draft from the source
  revisions, scenarios and optional patches and captured results. `onto
  evidence preflight` locates the shared draft and prints its digest and
  read ranges. Neither command runs tests or records a verdict.
- Onto verification checks universal guarantees at a likely failure boundary.
  A counterexample on a supported input fails the scenario.
- Coordinators defer later-phase references and use `to-explorer` or
  `onto-explorer` before investigating unfamiliar source code or tests.
- Workflow guidance recommends `to` for end-to-end development with a
  resumable plan per change, including side projects and larger features.
- `onto next <change> [--json]` shows the suggested step and first blocking
  gate for an active change. It distinguishes legacy upgrades, repairs and
  phase exit reviews without changing records.
- `to status` and `to handoff` show checklist progress and the first open
  line. Use `to status --delivery` to find the exact generation after
  verification or archiving and see which recovery step applies.
- `homonto workspace task create` and `inspect` list outstanding integration
  checks in `pending_checks`. The `no` workflow uses the returned checkouts
  directly and reuses valid review results when delivering `h` tickets.
- Engine reviewers and skeptics report completed or blocked checks against
  a specific candidate. Repairs refresh all required final passes; supplying
  missing evidence preserves unaffected results for the same candidate.
- Ticket briefs carry accepted decisions, blockers and covered criteria into
  engine tasks and checks. Resuming a spike refreshes stale evidence only.
- `to` recovery distinguishes a pending archive move from delivery checks.
  `homonto workflow handoff` exposes the recorded completion commits for the
  selected generation. `h` checks closed and merged PRs after a lost response.
- **Breaking (`to`):** first completion now requires `--verified --evidence
  "<command and result>"`, checked task contracts and `Final Verify:` in
  `plan.md`. A task-free plan can explain `No changes:` instead. Interrupted
  archive retries keep the original evidence and completion commits.
- `onto gate` and `onto advance` now check the same phase requirements,
  including missing artifacts, dependencies and stale verification heads.
  In `gate --json` and `state --json` filter by `blocking`; only entries
  with a recording command include `set_command`.
- `no`, `to` and `onto` now share a task review loop. Verify and review
  each outcome before accepting it, then recheck any repairs.
- `no` now defaults to `off` for final skeptic passes. Implementation, testing
  and `no-reviewer` still run. Explicit policies take precedence. To keep the
  previous two passes, set `no = "two"` in `[workflow.final_skeptic_by_engine]`.

### Verification for v0.40.0

Docker compatibility checks passed with OpenCode 2.6.7 and Claude Code
2.1.357 using a scripted model. The Antigravity live check was skipped
because `agy` was unavailable.

OpenCode real-model evaluations using `opencode/deepseek-v4.1-flash-free`
were incomplete: the provider's free-usage limit stopped many scenarios and
the eval command failed. Among completed scenarios, recovery after interruption
for each of `no`, `to`, and `onto`, shared verification-draft checking, and
leaving commits to the coordinator each scored 3/3. The onto skeptic refuted
the incorrect claim from inline evidence in **0/3** runs. Claude Code
real-model evaluations were not run. The owner accepted these evaluation gaps
and the 0/3 result for v0.40.0 only.

**Manual checks waived by the owner for v0.40.0 only:** interactive OpenCode
host behavior, native GitHub draft approval and denial, live GitHub sandbox
publication and reconciliation (including actor, destination and PR changes),
and apply/removal in trusted OpenCode and Claude Code projects. These checks
were not run.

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
