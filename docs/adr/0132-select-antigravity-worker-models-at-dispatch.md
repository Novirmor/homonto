# Select Antigravity worker models at dispatch

- **Status:** Accepted
- **Date:** 2026-12-23

## Context

Antigravity 1.6.3 skips static agents with a model outside its native tiers.
An `effort` field can pass plugin validation without selecting a model.
The CLI does accept a model display name in `invoke_subagent`, and a live
probe confirmed the selected model ID in each child's hooks.

## Decision

Keep the role defaults and overrides of ADR 0128. Compile a named model and
effort into one display name in the worker's projected policy. After dispatch
authorization, set `Model` through `PreToolUse.overwrite`. Keep native tiers
in frontmatter. Leave the coordinator's session model to `agy`.

## Consequences

Named worker models depend on the hook and CLI version. `agy models` lists
session models, some of which a worker cannot use. The CLI reports those
errors at dispatch; homonto does not silently select a substitute.
Only a named model is enforced at dispatch: a worker on a native tier keeps
whatever `Model` the coordinator passes with the call.
