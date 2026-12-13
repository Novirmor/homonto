---
name: handoff
description: Compact the current conversation into a handoff document so a fresh agent with no prior context can continue the work. Use when ending a session, switching agents, or before a context reset.
metadata:
  source: adapted from https://github.com/mattpocock/skills (MIT), skills/productivity/handoff
---

# handoff

When installed, follow the shared [workspace and dirty-work policy](../homonto/references/workspace-policy.md).
Carry exact roots and the existing dirt decision into the handoff; inspect before
writing it, and do not re-ask an unchanged preserve/isolate/cleanup choice.

Standalone fallback (the shared homonto skill is optional): use the host cwd,
not a guessed parent repository. Read available configuration to identify roots;
if roots cannot be established, return the handoff in conversation without writes.
Before any authorized file write, inspect the destination and its Git status,
staged/unstaged diffs and untracked paths. Preserve user work; ask once about
conflicting exact paths if no existing decision covers them. Never initialize
Git, automatically stash/reset/delete/commit dirt, or copy `.env` or secrets.
Do not allocate isolation or mutate workflow state in this fallback.

Preserve relevant project context from the selected root's agent documentation
(AGENTS.md or equivalent). Optional docs/agents/domain.md describes terminology
and decision documents; docs/agents/issue-tracker.md describes ticket references
and the tools the project uses. Include the canonical ticket reference and
context document paths when relevant, including local files if that is the
project's tracker. Missing context is not a reason to install tools or create
configuration; use the user's supplied facts and mark unresolved references.
Do not read unrelated tickets or publish anything to a tracker.

Write a handoff document so a fresh agent with no memory of this conversation
can pick up the work and keep going. Save it under the declared workspace tmp
directory when `references/tmp.md` names one, as
`handoff-<YYYYMMDD-HHMMSS>.md`. Otherwise return the handoff in conversation;
do not require an external-directory write.

Use the harness's native question tool for every question to the user, including
clarifications and free-form input, in standalone mode too. On OpenCode use
OpenCode's built-in `question` tool; on Claude Code use `AskUserQuestion`; on Antigravity use `ask_question`. Always display the native dialog box.
If unavailable, denied or dismissed, return the handoff with
the decision pending; do not substitute chat/shell prompts or assume consent.

Write for a reader who has the repository but none of this chat. Capture the
decisions and the reasons behind them, not a transcript. If a fact already lives
in a durable artifact — a spec, plan, ADR, issue, commit, or diff — reference it
by path or URL instead of restating it.

## Sections

- **Goal** — what the work is trying to achieve, in one or two sentences.
- **Current state** — where things stand right now: what runs, what's committed,
  what branch, what's green or red.
- **Done** — what this session finished, with pointers (commit shas, file paths).
- **Next** — the concrete next steps, ordered, specific enough to start on.
- **Key files & pointers** — the paths, symbols, and artifacts the next agent
  needs, each with one line on why it matters.
- **Open questions & decisions** — unresolved choices, and the decisions already
  made with their rationale so the next agent doesn't relitigate them.
- **Gotchas** — traps, flaky steps, non-obvious constraints, and anything that
  cost time to learn.
- **Suggested skills** — skills the next agent should invoke, and when.

## Rules

- Self-contained: a cold agent reading only this doc and the repo can continue.
  If a section would send the reader back to this chat, write the answer instead.
- Redact secrets: no API keys, tokens, passwords, or personal data.
- If the user passed an argument, treat it as the next session's focus and
  weight the Next and Key-files sections toward it.
- When saved, end by printing the path; when returned in conversation, label it
  clearly as the handoff.
