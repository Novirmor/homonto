# Require a minimal to completion record

- **Status:** Accepted
- **Date:** 2026-12-14

## Context

`to done --verified` could archive the empty file from `to new`. A later
session had no outcome, check or candidate to compare with the delivery.

## Decision

Before leaving `do`, check the existing task fields, completed checkboxes,
`Final Verify:` and non-empty `--evidence`. Allow one `No changes:` reason
instead of a task list when the goal already holds. Keep `--verified` as the
caller's assertion. Capture available source commit IDs in `completion_heads`
with the terminal state write. This optional historical snapshot is additional
context for recovery, not an integration receipt or a new handoff field.

## Consequences

Callers must now supply the result on first completion. The CLI cannot judge
the evidence or prove tests ran. Unscoped work can still finish without Git.
Older archives remain readable; a retry after the terminal write finishes
the move without revalidating the plan or replacing the original snapshot.
A record that carries `completion_heads` is written as schema 2, so an
older binary refuses it as too new instead of failing on an unknown field;
legacy unversioned scope remains legacy and records without the snapshot
retain their earlier schema.
