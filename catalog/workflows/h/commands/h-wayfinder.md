---
description: Map a large idea's open decisions or pick up one unblocked question from an existing map.
agent: homonto
---

# /h-wayfinder

Load and follow the `h-wayfinder` skill. If the required skill is unavailable,
direct the user to install or reapply the `h` workflow skill bundle
(declare `[workflows.h]` if needed and run `homonto apply`), then stop.

`$ARGUMENTS` is a goal or map reference, optionally naming one decision.
Plan only. Continue to the skill's success endpoint in the same invocation
unless the user names an earlier endpoint or asks to pause.
