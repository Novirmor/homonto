---
description: Resolve only merge conflicts on selected GitHub PRs, verifying each pinned head independently.
agent: homonto
---

# /h-resolve-conflicts-batch

Load the `h-resolve-conflicts-batch` skill for the PR list or repository in `$ARGUMENTS`.
If the required skill is unavailable, direct the user to install or reapply the `h`
workflow skill bundle (declare `[workflows.h]` and run `homonto apply`), then stop.
Continue to the skill's endpoint in the same invocation unless the user names
an earlier endpoint or asks to pause.
