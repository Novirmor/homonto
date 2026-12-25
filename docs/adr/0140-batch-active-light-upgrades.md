# Batch active light upgrades

- **Status:** Accepted
- **Date:** 2026-12-25
- **Extends:** [0123](0123-retire-onto-light.md)

## Context

Upgrading changes one at a time makes it easy to miss full changes that
still carry a light verification result. Upgrading on read would discard
review decisions during inspection.

## Decision

Offer `onto migrate-light --all` with a read-only preview. Use the same
transition as `onto set workflow <name> full` for every selected active
record. Validate the batch before saving, then replace each state file
atomically. All light releases used schema 3, so the existing reader suffices.

## Consequences

A malformed record blocks the batch; a named upgrade can proceed independently.
An interrupted write can leave some changes upgraded. Retrying skips them
because the transition removes both light markers. This avoids a separate
workspace journal. Archived and abandoned records retain their original history.
