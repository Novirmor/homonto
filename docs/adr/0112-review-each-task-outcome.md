# Review each task outcome before acceptance

- **Status:** Accepted
- **Date:** 2026-12-14

## Context

`to` calls for review of each task. Light did not specify when to review,
and the full build protocol singled out high-risk and final tasks. A final
skeptic can run too late to prevent dependent work building on a defect.

## Decision

Share one execution loop across `no`, `to` and both `onto` workflows. Verify
and review each independently testable outcome before accepting it. Recheck
repairs on the updated candidate. Direct edits follow the same review rule.
Retain the existing dispatch fallback and explicit independence requirements.

## Consequences

Review may cost more on light changes. Group a fix and its regression test
as one outcome. For isolated batches, review the joined result before checkoff.
Engines keep their own records and final skeptic policies. This is a rule for
the coordinator; a CLI checkbox cannot establish that review took place.
