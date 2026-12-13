---
description: Write a handoff document so a fresh agent can continue this work.
---

# /handoff

Compact this conversation into a handoff document for a fresh agent with no prior
context. If the `handoff` skill is installed, follow it; otherwise apply the same
contract below.

Preserve relevant project context from the selected root's agent documentation
(AGENTS.md or equivalent). Optional docs/agents/domain.md describes terminology
and decision documents; docs/agents/issue-tracker.md describes ticket references
and the tools the project uses. Include the canonical ticket reference and
context document paths when relevant, including local files if that is the
project's tracker. Missing context is not a reason to install tools or create
configuration; use supplied facts and mark unresolved references. Do not read
unrelated tickets or publish anything to a tracker.

Use the harness's native question tool (OpenCode's built-in `question` tool, Claude Code's
`AskUserQuestion`, or Antigravity's `ask_question`) if user input is needed; if unavailable, denied, or dismissed,
return the handoff with the decision pending without assuming consent.

When `references/tmp.md` names a declared workspace tmp directory, write
`handoff-<YYYYMMDD-HHMMSS>.md` there. Otherwise return the handoff in
conversation; do not require an external-directory write. Write for a reader
who has the repo but none of this chat. Capture decisions and their reasons, not
a transcript. Reference durable artifacts (specs, plans, ADRs, issues, commits,
diffs) by path or URL rather than restating them.

Cover: **Goal**, **Current state**, **Done** (with commit shas / paths),
**Next** (ordered, specific), **Key files & pointers**, **Open questions &
decisions** (with rationale), **Gotchas**, and **Suggested skills**.

Keep it self-contained, redact any secrets, and print the saved path when one
was written.

`$ARGUMENTS`, if present, describes the next session's focus — weight the Next and
Key-files sections toward it.
