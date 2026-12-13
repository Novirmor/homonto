---
description: Interview me about several designs, separating shared technical decisions from project-specific ones.
agent: homonto
---

# /h-grill-batch

Load the `h-grill-batch` skill for the topics or references in `$ARGUMENTS`.
If the required skill is unavailable, direct the user to install or reapply the `h`
workflow skill bundle (declare `[workflows.h]` and run `homonto apply`), then stop.
Continue to the skill's endpoint in the same invocation unless the user names
an earlier endpoint or asks to pause.
