---
description: Research a project ticket and return an implementation brief without changing code.
agent: homonto
---

# /h-spike-ticket

Load and follow the `h-spike-ticket` skill. If it is unavailable, say the
required skill is unavailable, direct the user to install or reapply the `h`
workflow skill bundle (declare `[workflows.h]` if needed and run `homonto apply`),
and stop.

`$ARGUMENTS` identifies one project ticket: a local Markdown path, a tracker
key or URL, or `OWNER/REPO#NUMBER`.

This command is research. It never edits code, creates branches, starts
workflow state, or pushes. Only for GitHub, after presenting the brief, offer to post it as an
issue comment; posting requires explicit approval of the shown draft. Pending
or declined approval leaves it unpublished. Skip the offer if the user requested
no posting.
Continue in the same invocation to a citation-checked implementation brief
with risks and workflow fit and the optional publication outcome, unless the user
names an earlier endpoint or asks to pause. An explicitly requested closed issue
needs no second approval to research; posting still requires draft approval.
