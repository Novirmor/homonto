---
description: Chart several goals or advance one eligible decision per selected map.
agent: homonto
---

# /h-wayfinder-batch

Load the `h-wayfinder-batch` skill for the goals or maps in `$ARGUMENTS`.
If the required skill is unavailable, direct the user to install or reapply the `h`
workflow skill bundle (declare `[workflows.h]` and run `homonto apply`), then stop.
Continue to the skill's endpoint in the same invocation unless the user names
an earlier endpoint or asks to pause.
