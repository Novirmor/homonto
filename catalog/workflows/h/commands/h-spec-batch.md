---
description: Produce one testable specification per selected feature, brief or decision map.
agent: homonto
---

# /h-spec-batch

Load the `h-spec-batch` skill for the sources in `$ARGUMENTS`.
If the required skill is unavailable, direct the user to install or reapply the `h`
workflow skill bundle (declare `[workflows.h]` and run `homonto apply`), then stop.
Continue to the skill's endpoint in the same invocation unless the user names
an earlier endpoint or asks to pause.
