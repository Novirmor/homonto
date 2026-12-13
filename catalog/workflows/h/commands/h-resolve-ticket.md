---
description: Resolve a project ticket through a spike and an installed no/to/onto engine, locally or by verified PR/MR.
agent: homonto
---

# /h-resolve-ticket

Load and follow the `h-resolve-ticket` skill. If it is unavailable, say the
required skill is unavailable, direct the user to install or reapply the `h`
workflow skill bundle (declare `[workflows.h]` if needed and run `homonto apply`),
and stop.

`$ARGUMENTS` identifies one project ticket: a local Markdown path, a tracker
key or URL, or `OWNER/REPO#NUMBER`. Follow the project's delivery policy.

The skill owns spike, engine selection, execution and publication, including the
record-free `no` route. Continue in the same invocation to its success endpoint
unless the user names an earlier endpoint or asks to pause.
