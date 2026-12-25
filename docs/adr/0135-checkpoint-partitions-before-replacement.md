# Checkpoint partitions before replacement

- **Status:** Accepted
- **Date:** 2026-12-25

## Context

Several adapters can update the same state file during a snapshot apply.
Recording only the final image leaves recovery unable to distinguish an
interrupted write from an unrelated edit. A missing image also used to
compare equal to an empty state.

## Decision

Keep the original checkpoint, the last committed image and, during a write,
the pending image. Persist the pending image before replacing the state file.
Recovery loads each partition from disk and checks all partitions before
restoring any files. Missing checkpoints never authorize an empty state.

## Consequences

Snapshot apply writes one more journal update per changeset. Older journals
without a pending image remain readable, but an unrecorded intermediate
state requires manual inspection. Recovery can retry a partially completed
removal: only an already absent path counts as success.
