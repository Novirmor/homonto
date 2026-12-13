---
description: Break several specs into linked ticket sets, checking coverage and dependencies across them.
agent: homonto
---

# /h-tickets-batch

Load the `h-tickets-batch` skill for the specs or plans in `$ARGUMENTS`.
If the required skill is unavailable, direct the user to install or reapply the `h`
workflow skill bundle (declare `[workflows.h]` and run `homonto apply`), then stop.
Continue to the skill's endpoint in the same invocation unless the user names
an earlier endpoint or asks to pause.
