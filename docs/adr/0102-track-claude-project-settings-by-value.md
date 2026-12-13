# Track Claude project settings by value

- **Status:** Accepted
- **Date:** 2026-12-13

## Context

Under ADR 0101, a user's explicit denial of a homonto tool looked like
homonto's own rule. Apply removed it. A custom project agent or status line
could also disappear on installation and removal.

## Decision

Use the last applied state for each project setting. Match list entries by
exact JSON value and count, never by command or permission prefix. Append
only missing entries. Leave pre-existing matches unowned. Refuse conflicting
`agent` and `statusLine` values rather than saving arbitrary user data in
state or silently replacing it. On removal, leave edited values in place.

## Consequences

Users must resolve single-value conflicts before installing the integration.
An edited hook is user content, so a newly required hook can appear beside
it. Without prior state, matching settings stay in place on uninstall.
