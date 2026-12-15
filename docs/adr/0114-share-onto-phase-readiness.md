# Share onto phase readiness across inspection and advancement

- **Status:** Accepted
- **Date:** 2026-12-14

## Context

`gate` could report no decisions when `advance` refused a missing design.
Conversely it listed build choices that did not prevent leaving build and
reported stale verification evidence that `advance` ignored until close.

## Decision

Evaluate the recorded phase once per inspection. Use the same evaluator in
`gate`, JSON state, handoff and every locked advance. Distinguish blockers,
decisions and warnings. Keep build and TDD choices advisory for advancement:
requiring a retrospective setter cannot establish how the work was done.
Refuse stale verification before entering close.

## Consequences

An inspection can now read the dependency graph and Git worktrees. It cannot
guarantee a later write or replace the archive checks. Clients must inspect
`blocking` and tolerate absent setters. Recovery retains only blocking IDs,
fixed labels and optional argv templates, preserving ADR 0027.
