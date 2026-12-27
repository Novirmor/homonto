# Key retry records by harness identity

- **Status:** Accepted
- **Date:** 2026-12-27

## Context

Question dialects are implementation details. Renumbering them or sharing one between hosts could reset or misattribute a retry reservation.

## Decision

Bind the ledger to the harness ID, config and session. Read the frozen legacy key only when the new record is absent. Write the new key on the next successful transition.

## Consequences

Existing limits survive upgrades. Once present the new record wins, even if unreadable; an obsolete record cannot revive earlier permissions.
