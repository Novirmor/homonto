# Preserve the writer on resume

- **Status:** Accepted
- **Date:** 2026-12-16

## Context

An interrupted delegated task can look trivial once most of the work is in
the checkout. Reapplying the small-edit exception can silently change who
writes the remaining code.

## Decision

Use the existing assignment and build mode to recover the writer. Reconcile
active work and validate the diff before dispatching remaining edits. Preserve
direct assignments, records ownership and the existing capability fallback.

## Consequences

A small remaining edit can still require an implementer. A finished edit with
missing evidence needs verification, not another writer.
