---
description: Split a spec, plan or discussion into independently verifiable implementation tickets with dependencies.
agent: homonto
---

# /h-tickets

Load and follow the `h-tickets` skill. If the required skill is unavailable,
direct the user to install or reapply the `h` workflow skill bundle
(declare `[workflows.h]` if needed and run `homonto apply`), then stop.

Use `$ARGUMENTS` as the source or instructions, otherwise use the discussion.
Create the breakdown only; do not start implementation. Continue to the
skill's success endpoint in the same invocation unless the user names an
earlier endpoint or asks to pause.
