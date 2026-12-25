# Challenge root causes in h before reporting

- **Status:** Accepted
- **Date:** 2026-12-25

## Context

A ticket spike can recommend a useful implementation path while the cause
of a failure is still uncertain. Several analysts starting from the same
suspected cause can also repeat the same mistake.

## Decision

Give `/h-rca` its own read-only endpoint. Use three independent
[`h-analyst`](0130-delegate-context-analysis-in-h.md) contexts for comparison,
mechanism and alternatives. A fourth sees the candidate explanations and
tries to refute them after the coordinator checks the evidence. Only a
discriminating observation or experiment can move a supported causal chain
to confirmed. Report gaps even when all analysts agree.

Evaluate recovery, deployment and prevention separately. A rollback can
restore service before a fix exists, and a passing test may cover only
one symptom. Check later evidence against the original criteria and the
deployed build, using the conversation or a supplied report for continuity.

## Consequences

This spends four worker calls on a diagnosis without adding worker profiles
or making that cost part of every ticket spike. A host that cannot dispatch
all the workers gets an explicitly partial analysis. A follow-up in a fresh
conversation needs the earlier evidence; RCA creates no lifecycle records.
