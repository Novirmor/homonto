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

### v0.41.0 — Verified review, a read-only h analyst and Antigravity worker models

All three binaries are stamped v0.41.0. The embedded catalog is 0.41.0
(onto 0.31.0, to 0.28.0, h 0.19.0, no 0.6.0 and four experts at 0.1.0).

- **Breaking (`h`):** the `h-spike` worker is replaced by the read-only
  `h-analyst`. Rename `[subagents.h-spike.<tool>]` to
  `[subagents.h-analyst.<tool>]` and keep its settings; `builtin:h` rejects
  the old table name. The `/h-spike-ticket` command is unchanged, and a custom
  agent named `h-spike` from another package remains valid.
- `h-analyst` answers scoped questions about requirements, impact,
  dependencies, feedback and conflict intent for every `h` command, using the
  internal `h-analysis` skill. `homonto` keeps decisions, intake and
  publication. `h-review` stays independent and receives verified context,
  not the analyst's conclusions.
- `/h-review-pr` and `/h-review-batch` share one review protocol. The reviewer
  traces behavior before and after the change; the coordinator independently
  challenges each candidate against the pinned code before drafting.
  Unconfirmed questions and test gaps stay out of the findings. Confirmed
  findings are ranked P0 to P3 with a separate merge-blocker mark. A formal
  GitHub approval is unavailable with a P0, P1 or merge-blocking finding.
- **Behavior change (engines):** task review uses one read-only reviewer per
  task, including the last. It checks the task contract, the task's immediate
  consumers and whether verification would catch a plausible wrong result; the
  final skeptics review the integrated change before delivery. Task reviewers
  no longer report maintainability issues unless an explicit review
  requirement asks for them.
- With `final_skeptic = "auto"`, the coordinator selects zero to three final
  passes. Three requires at least two independent material risks with
  distinct probes, and the third pass investigates one named risk. Fixed
  counts and engine defaults are unchanged (`no` off, `to` one, `onto` two),
  and a fixed count stays fixed: choose `auto` for a third lens. **In `no`,
  which defaults to `off`, nothing reviews the integrated change.** For a
  change with several tasks, ask for an independent review or set
  `final_skeptic = "auto"`.
- **Antigravity:** a single-target `invoke_subagent` call is authorized like a
  batch. On `agy` 1.6.3, which sends one `TypeName` per call, homonto used to
  deny each single-target dispatch while the CLI still exited successfully.
  A request carrying both forms is rejected. Choose a named model and effort
  for Antigravity workers with `[subagents.engine.<role>.antigravity]`;
  homonto sets the model at dispatch, after authorization. Native tiers stay
  in agent frontmatter, and a role without a named model keeps whatever
  `Model` the coordinator passes. Named worker models were verified on
  `agy` 1.6.3; use that version or later for them. `task test:antigravity:lab`
  traces two live worker dispatches.
- The GitHub approval dialog shows the action, posting account, destination
  and the exact text to post, numbered per item. Invisible characters in a
  body (terminal controls, bidi overrides, zero-width and tag characters) are
  escaped in the dialog only; the published text is unchanged.
  `homonto_github_publish` returns each item's outcome with its confirmed
  link or failure reason. `homonto_github_status` still returns the full
  preview and the native question arguments.
- `task test:evals` runs online on OpenCode only and defaults to
  `opencode/deepseek-v4.1-flash-free`. Set `EVAL_OPENCODE_MODEL` for another
  provider, with `EVAL_API_KEY` only beside an explicit model.
  `task test:evals:smoke` runs one attempt, and `EVAL_REPORT` exports the
  Markdown report, also when the run fails. `task test:compat` runs with
  Docker networking disabled.

### Verification for v0.41.0

Docker compatibility checks passed with OpenCode 2.6.7 and Claude Code
2.1.358 using a scripted model, including the Antigravity status relay and the
offline lab trace checks. Antigravity plugin validation passed on the host
with `agy` 1.6.4.

**GitHub draft denial and approval** was checked on the real OpenCode 2.6.7
terminal interface against a private sandbox pull request, with a script
answering the native dialog from the keyboard. Decline reported `declined`
and posted nothing. Dismissing the dialog with Escape posted nothing. Publish
posted one comment whose text was identical to the text shown in the dialog
and returned a matching receipt. A private server that was not the registered
background service refused to stage a draft at all.

**Host checks not run for v0.41.0, waived by the owner for this tag only:**
interactive OpenCode host behavior, the live GitHub sandbox beyond that single
permitted send (a changed actor, destination or PR head, and reconciliation of
an uncertain send), and apply/removal in trusted OpenCode and Claude Code
projects.

OpenCode real-model evaluations on `opencode/deepseek-v4.1-flash-free`, the
model the owner chose for this run, were incomplete: the provider's free-usage
limit stopped 17 runs, so 14 of 20 scenarios have no result. Of the six that
completed, three scored 3/3 (`to` recovering after interruption, an implementer
leaving the commit to the coordinator, and a worker stopping at a denied push)
and one scored 2/3 (a worker stopping at a denied record edit). The onto
skeptic checking the shared verification draft scored 0/3, where it scored
3/3 for v0.40.0 on the same model, and refuting a claim from inline evidence
stayed at 0/3. The transcripts were not kept, so the cause of the two 0/3
results is not known. Claude Code real-model evaluations were not run.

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
