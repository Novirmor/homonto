# Project native OpenCode 2 configuration

- **Status:** Accepted
- **Date:** 2026-12-13

## Context

OpenCode reads each agent as one format. Adding native fields to a legacy
agent can silently disable its permission rules. At the top level, a native
`plugins` array shadows the entire `plugin` list, including user entries.

## Decision

Render catalog agents with ordered `permissions` and a single model reference.
Keep `variant` separate in TOML. Invalidate cached renders on upgrade.

Manage global plugin strings in `plugins`. When adding or updating an entry
in a file with only `plugin`, move the whole string list in order. Refuse
ambiguous conversions and collisions with configured package objects. If
both keys exist, use only the native array: merging could enable dormant code.
Prune by recorded value rather than rebuilding retired entrypoint paths.

## Consequences

Users with legacy option tuples must convert them before adding a plugin.
Unrelated applies do not migrate plugin lists. The exact-link cleanup from
ADR 0079 and state-only terminal cleanup from ADR 0081 still apply.
