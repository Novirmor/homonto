# Share engine role models

- **Status:** Accepted
- **Date:** 2026-12-23

## Context

The three engines use equivalent worker roles, but ADR 0016 requires users to
repeat their model selections for each engine. Adding an explorer to `no` would
also invalidate existing OpenCode configurations.

## Decision

Allow optional per-harness model and variant or effort defaults for the four
engine roles, with field-by-field per-engine overrides. Explicit per-agent
settings take precedence; workflow and expert agents remain independent.
For every engine, an explorer without a selected model inherits its
implementer's model and variant or effort, and a skeptic inherits its
reviewer's. Role-specific tuning remains in effect.

## Consequences

Users can configure the same roles once without changing existing per-agent
overrides. Fallbacks also preserve existing `no` configurations, but can make
an explorer or skeptic use a model chosen for another role. Role names are now
a small public configuration contract and models still need separate harness
selections. A model override inherits a shared variant unless it also changes
the variant, which may require care across providers. This partially supersedes ADR 0016's
requirement that every agent name its own model, not its removal of tier routing.
