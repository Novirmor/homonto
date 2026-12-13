# Preserve item scope in batches

- **Status:** Accepted
- **Date:** 2026-12-13

## Context

Several specs may share a decision or a prerequisite. Treating a batch as
one change would let a single approval, review or delivery cover unrelated
work. Repeating isolated commands blindly would miss dependencies.

## Decision

Batch skills own selection, ordering and reporting. The corresponding
single-item skill owns the action and its evidence. Freeze the selected set,
verify external prerequisites without taking them on, and block only affected
dependents. Serialize mutations to shared resources. Preserve separate engine
choices, receipts, publication targets and approvals.

## Consequences

Independent work can finish after a partial failure. Resume requires checking
actual artifacts and current tracker and repository state. There is no batch
transaction, durable scheduler or implicit merge of prerequisite PRs.
