---
description: Address feedback across GitHub pull requests, ordering fixes when they depend on each other.
agent: homonto
---

# /h-address-feedback-batch

Load and follow the `h-address-feedback-batch` skill. If it is unavailable, say the
required skill is unavailable, direct the user to install or reapply the `h`
workflow skill bundle (declare `[workflows.h]` if needed and run `homonto apply`),
and stop.

`$ARGUMENTS` is a repository URL, optionally followed by `limit N` and/or
`author USER`, or one or more unambiguous PR references.
Continue in the same invocation to the skill's success endpoint unless the
user names an earlier endpoint or asks to pause.
