# Preflight the shared skeptic draft

- **Status:** Accepted
- **Date:** 2026-12-18

## Context

An onto coordinator handed both skeptics a generated pack in private scratch.
One worker was denied access. Recovery required sending the same long evidence
twice, even though the workflow already had shared records.

## Decision

Use the active change's pending `verification.md` as the shared location for
builtin skeptics. Check that location before dispatch and provide the same
digest and bounded read ranges to both lenses. Keep private scratch outside
the worker assignment.

## Consequences

The check uses existing record access. It cannot certify runtime permissions
or evidence completeness. Confirm actual worker consumption and keep the
inline fallback for material that cannot be staged safely.
