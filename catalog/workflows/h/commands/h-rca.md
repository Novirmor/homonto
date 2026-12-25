---
description: Investigate why a failure occurred, what amplified it and how to verify a fix.
agent: homonto
---

# /h-rca

Load and follow the `h-rca` skill. If it is unavailable, say the required
skill is unavailable, direct the user to install or reapply the `h` workflow
skill bundle (declare `[workflows.h]` if needed and run `homonto apply`),
and stop.

`$ARGUMENTS` describes a failure, identifies its evidence or supplies new
results for an earlier RCA. Use the current conversation if omitted.
Dispatch independent `h-analyst` workers and a fresh challenger. Continue
read-only to the RCA in conversation in the same invocation unless the user
names an earlier endpoint or asks to pause.
