---
description: Interview me about the product, technology, frameworks and architecture, and capture decisions in project docs.
agent: homonto
---

# /h-grill

Load and follow the `h-grill` skill. If the required skill is unavailable,
direct the user to install or reapply the `h` workflow skill bundle
(declare `[workflows.h]` if needed and run `homonto apply`), then stop.

`$ARGUMENTS` names the design, source or decision to examine. With no
argument use the current discussion. Continue to the skill's success endpoint
in the same invocation unless the user names an earlier endpoint or asks to pause.
