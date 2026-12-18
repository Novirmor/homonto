# Separate to archival from delivery

- **Status:** Accepted
- **Date:** 2026-12-15

## Context

A session can stop after verification, during the archive move or after a PR
was created but before the response arrived. The same task name may already
refer to a new generation. A local archive cannot answer what the remote did.

## Decision

Keep `completed` terminal for workflow observers. Report a verified `to`
archive as an informational event with delivery unknown. In the exact-generation
handoff distinguish finishing the move from reconciling delivery. Include the
stored completion commits when available, never current name-based bindings
for archives. Share the task parser with `to done` when routing active work.

The coordinator compares the verified candidate and actual destination before
resuming. Resolve uncertain PR creation across all states before retrying.

## Consequences

Old archives stay out of active context. Local reads need no network, new
receipt store or archive edits. Missing evidence can require investigation;
the agent must still observe the endpoint requested for this assignment.
