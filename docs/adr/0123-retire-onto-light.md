# Retire onto light

- **Status:** Accepted
- **Date:** 2026-12-17

## Context

The reduced path duplicated routing, verification and repair rules. In a
product trial it missed a required upgrade across two cooperating repositories.
Another run reached correct code but never completed verification. `to` already
supports product development with a resumable plan and recorded checks.

## Decision

Offer `no`, `to` and `onto`. Onto always follows open, design, build, verify
and close. Remove the light command, skill, shortcuts and scope thresholds.
Keep diff measurements and the configured final skeptic policy.

## Consequences

Read historical records as written. Active light work requires an explicit
`onto set workflow <name> full`. Keep its artifacts and repository bindings,
return to design and invalidate downstream decisions, including the reduced
proposal review. A full change whose only legacy marker is a light
verification scale keeps its design and build and redoes verification and
close decisions. A reduced pass cannot
authorize a merge or archive. If archival stopped after the directory move,
restore the active directory before upgrading. Completed archives stay intact.
