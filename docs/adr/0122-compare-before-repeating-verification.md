# Compare before repeating verification

- **Status:** Accepted
- **Date:** 2026-12-16

## Context

Coordinators often ran the suite in the same shell call as the first diff
inspection. They could not use that inspection to decide whether a worker's
passing result still applied.

## Decision

Finish comparing the checkout and evidence before scheduling another run.
Include relevant earlier edits in the comparison. Reuse matching results and
run missing, invalidated or independently required checks.

## Consequences

A mismatch may cost an extra tool call. A match can avoid a full suite run.
The comparison does not replace review, final skepticism or required receipts.
