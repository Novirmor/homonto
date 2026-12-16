---
name: homonto
description: Shared homonto reference for configuration, expert composition, catalog projection, workspace tasks, and selecting an engine; it does not dispatch work.
---

# homonto knowledge reference

Use this skill when you need to explain or reason about homonto configuration,
catalog projection, or the choice between onto, to and no engines. It is a
reference, not a workflow dispatcher and it does not authorize mutations.

Follow the [workspace and dirty-work policy](references/workspace-policy.md),
including for direct skill entry. The generated `references/workspace.md` names
the exact config, records, source, and worktree roots; inspect before writes.

## References

Engine and h skills link these shared policies; load the one the step needs.

| Reference | Read it when |
|---|---|
| [autonomy](references/autonomy.md) | Deciding whether to ask, what the trusted shell allows, bootstrap, uncertainty, preserving state |
| [workflow selection](references/workflow-selection.md) | Choosing `no`, `to`, `onto light`, or full onto for new work; light eligibility and escalation |
| [execution](references/execution.md) | Carrying requirements into tasks, dispatching workers, parallel repositories, exploration, permission blocks, terminal cleanup and evidence |
| [workspace policy](references/workspace-policy.md) | Roots, dirty work, worktrees and receivers, source anchors, records checkpoints |
| [review triage](references/review-triage.md) | Deciding what a review or skeptic finding becomes, and whether a repair is proportionate |
| [debugging](references/debugging.md) | An unexpected failure during implementation or verification |
| [publication](references/publication.md) | Pushing, opening or updating PRs, and posting approved comments or reviews |

## homonto

homonto reads `homonto.toml` and projects declared resources into OpenCode, or into the
experimental Claude Code harness when `harnesses` names it. `homonto plan` previews changes; `homonto apply` reconciles them;
`homonto status`, `homonto doctor`, and `homonto explain` inspect state. Treat
`.homonto/` and homonto-projected `.opencode/`, `.claude/`, or `.agents/` links as managed data. Change the
source configuration and re-apply instead of editing projections.

The catalog ships skills, commands, and agents with the binary. A `[workflows.*]`,
`[engines.*]` or managed `[experts.*]` declaration installs its package. Each expanded agent needs
its own `[subagents.<name>.opencode]` model route on OpenCode; on Claude Code
`[subagents.<name>.claude]` is optional and the session model is the default.

## Experts

Project context supplies facts, skills supply methods and experts advise on
evidence. Experts do not define the flow of work. Consult the inventory in
the current coordinator's instructions. When an expert is selected,
load `expert` and its domain skill for analysis, design, review or an implementation
handoff. Analysis and design can finish without Git or an engine lifecycle.
Implementation keeps one selected engine and passes domain knowledge to its writer.
Builtins cover architecture, UI/UX, database and security. Local/remote expert
packages use the same contract. `external:` entries reference user-owned native
agents and optional skills without taking ownership of their files or permissions.

## MCP servers, own skills and extra tools

MCP servers and the user's own skills and commands are bring-your-own: homonto
does not manage them. When a user asks to add an MCP server, edit their
`opencode.jsonc` (global or project) directly, referencing secrets with
OpenCode's `{env:VAR}`, or on Claude Code their `.mcp.json` (never the
`homonto` server entry homonto owns); add their own skills under
`.opencode/skills/` or `~/.config/opencode/skills/` (Claude Code:
`.claude/skills/` or `~/.claude/skills/`) and commands under the matching
`command/` (Claude Code: `commands/`) directory. Never add `[mcps.*]` or a `local:` skill or command to
`homonto.toml`; both fail at load. `[tooling]` still declares shared providers
such as a shell proxy or code intelligence, and builtin skills and commands are
still declared in `homonto.toml`, followed by `homonto plan` and
`homonto apply`. `docs/guides/configuration.md` documents every field.

`[repos]` names trusted sibling Git worktrees. For engines, h or experts,
apply renders those resolved paths as OpenCode external-directory permissions
(on Claude Code, agent policies homonto's hook enforces) for builtin workers and
the coordinator, with a deny baseline for other external
paths. Read-only specialists retain shell/edit denials. Validated managed expert
workers receive the same read context; other custom agents receive no rule.
Declared repositories and their symlinks are trusted rather than sandboxed;
add a repo declaration rather than approving an arbitrary directory at runtime.

## Choose A Workflow

- **onto** serves work that needs a reviewable handoff and evidence-backed
  transitions: `open -> design -> build -> verify -> close`. Its `light` preset
  skips the design phase for eligible work. Both default to two final skeptics.
- **to** supports end-to-end product development with a resumable plan per
  change: `plan -> do -> done`. It suits ongoing work such as a side project.
- **no** provides an implementer and reviewer without a binary or lifecycle.
- **h** is an independently installed workflow for project tickets and GitHub PRs.

All engines may coexist at installation. Pick exactly one per task using
[new-change workflow selection](references/workflow-selection.md)
— an explicit command selects its path, while an unspecified new change gets
one recommended choice prompt. Preserve the selected engine on resume; do not
mix artifacts or convert the task into another engine. Follow shared
[execution policy](references/execution.md) for repository parallelism and
checkout-aware integration checks; no's shared metadata is not lifecycle state.

## Agent Entry Points

One coordinator agent serves both workflows: the `homonto` primary loads the
dispatcher skill for the change's workflow and owns its mutations, decisions,
commits, and delegation. `/onto`, `/to`, and every `/h-*` command route into
it.

When answering a question about an installed repository, inspect its declared
framework and projection state before claiming what is active. Keep the answer
direct and name the command or agent the user needs next.
