---
description: Research several project tickets and return a separate checked brief for each.
agent: homonto
---

# /h-spike-ticket-batch

Load the `h-spike-ticket-batch` skill for the tickets or collection in `$ARGUMENTS`.
If the required skill is unavailable, direct the user to install or reapply the `h`
workflow skill bundle (declare `[workflows.h]` and run `homonto apply`), then stop.
Continue to the skill's endpoint in the same invocation unless the user names
an earlier endpoint or asks to pause.
