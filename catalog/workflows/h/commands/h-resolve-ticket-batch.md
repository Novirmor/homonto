---
description: Implement selected project tickets in dependency order with separate verification and delivery.
agent: homonto
---

# /h-resolve-ticket-batch

Load the `h-resolve-ticket-batch` skill for the tickets or collection in `$ARGUMENTS`.
If the required skill is unavailable, direct the user to install or reapply the `h`
workflow skill bundle (declare `[workflows.h]` and run `homonto apply`), then stop.
Continue to the skill's endpoint in the same invocation unless the user names
an earlier endpoint or asks to pause.
