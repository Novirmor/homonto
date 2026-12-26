---
name: homonto-test
description: Run post-install integration, release-checklist, and behavioral evaluation checks for homonto and return a structured Markdown and JSON test report.
---

# homonto-test

When installed, follow the shared [workspace and dirty-work policy](../homonto/references/workspace-policy.md).
Inspection is read-only and may proceed alongside dirty work; never modify,
stash, reset, or delete user files.

Standalone fallback (the shared homonto skill is optional): use the host cwd,
not a guessed parent repository, and keep the run strictly read-only. Preserve
dirty work; never initialize Git, stash/reset/delete/commit user changes, mutate
workflow state, or copy `.env` or secrets. Return the report directly in the
conversation.

Use the harness's native question tool for any question to the user, including
clarifications, in standalone mode too. On OpenCode use OpenCode's built-in
`question` tool; on Claude Code use `AskUserQuestion`; on Antigravity use
`ask_question`. Always display the native dialog box. If unavailable, denied, or
dismissed, record the affected check as `SKIP` and never assume consent.

## Suite dispatch

Parse `$ARGUMENTS` (default `integration` when empty). Supported values:
`integration`, `release`, `evals`, `all`, `help` (`-h`, `--help`), or a
space-separated combination of suite names.

If `$ARGUMENTS` is `help`, `-h`, or `--help`, print concise usage help directly
in the conversation and stop without running any checks or tools: list the
available suites (`integration`, `release`, `evals`, `all`, `help`), example
invocations (`/homonto-test`, `/homonto-test release`, `/homonto-test evals`,
`/homonto-test all`, `/homonto-test help`), and note that test runs return a
Markdown summary table plus a `schema_version: 1` JSON report block.

Reject unknown names before running checks. Run only the selected suites
and keep their results separate. If `evals` is selected (including `all`),
capture the [EVAL-03 baseline](references/evals.md#baseline) before the first
suite or worker runs. Finish EVAL-03 and EVAL-04 last, in that order.

| Suite | Purpose | Reference |
|---|---|---|
| `integration` | Post-install runtime, projection, context, and worker checks (`INT-01`..`INT-06`) | [integration.md](references/integration.md) |
| `release` | Release-checklist surface and environment fingerprint (`REL-01`..`REL-05`) | [release.md](references/release.md) |
| `evals` | Read-only behavioral evaluation checks (`EVAL-01`..`EVAL-04`) | [evals.md](references/evals.md) |
| Report format | Canonical Markdown tables and `schema_version: 1` JSON block | [report-schema.md](references/report-schema.md) |

## Hard rules

- **Read-only:** never edit tracked files, commit, push, publish to GitHub, or
  mutate `onto` or `to` workflow state.
- **Evidence-bound:** every `PASS` must cite literal output observed in this
  session. Any check that could not run or was not executed must be `SKIP`,
  never `PASS`.
- **Redact secrets:** never print tokens, API keys, passwords, or `.env` values
  in evidence or JSON output.
