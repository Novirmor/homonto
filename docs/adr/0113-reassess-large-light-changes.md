# Reassess large light changes against risk

- **Status:** Superseded by 0123
- **Date:** 2026-12-14

## Context

The size limits in ADR 0078 could force a design phase for a small fix with
many tests. Conversely, skipping `scale --set` could leave a large change
unchecked through close. Size alone cannot establish risk.

## Decision

Use full onto for cross-module coordination, new contracts, architecture,
schema or dependency changes, sensitive behavior and unresolved risk. The
coordinator assesses these even for a one-line change. Above five non-test
files or 200 non-test lines changed, staying light requires a rationale in
`verification.md` tied to the measured diff. Recheck it at pass, advance to
close, delta merge and archive, including interrupted archive recovery.

Hash the ordered repository aliases, frozen bases and raw Git diffs with
line counts, excluding workflow bookkeeping. This includes changed tests
in the identity without counting them toward either threshold. Recording
the reason itself must not invalidate it.

## Consequences

The CLI checks presence and freshness, not the truth of the explanation.
Light changes need a measurable base before a pass. Existing large light
changes may need a new verification report. The workflow state schema stays
unchanged. Legacy workspaces still measure only the config repository.
