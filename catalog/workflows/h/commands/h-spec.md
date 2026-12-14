---
description: Turn a discussion, decision map or brief into a project spec with testable outcomes.
agent: homonto
---

# /h-spec

Load and follow the `h-spec` skill. If the required skill is unavailable,
direct the user to install or reapply the `h` workflow skill bundle
(declare `[workflows.h]` if needed and run `homonto apply`), then stop.

Use `$ARGUMENTS` as the source or instructions, otherwise use the discussion.
Produce the spec only. Continue to the skill's success endpoint in the same
invocation unless the user names an earlier endpoint or asks to pause.
