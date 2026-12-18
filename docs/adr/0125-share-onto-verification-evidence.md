# Share onto verification evidence

- **Status:** Accepted
- **Date:** 2026-12-18

## Context

The coordinator repeated long evidence packs in both skeptic assignments.
Workers sometimes lacked access to the scripts behind the reported output.

## Decision

Use the existing verification report as a shared index for substantial
worker-readable evidence. Mark the draft pending and keep it stable during
review. Include the probe body when the worker cannot read the script.
Keep small or private evidence in an authorized channel instead.

## Consequences

Both lenses inspect the same candidate independently. Neither a draft nor
an unread path counts as proof. Finalize the report before recording its
hash in receipts. No new sidecar or worker permissions are needed.
