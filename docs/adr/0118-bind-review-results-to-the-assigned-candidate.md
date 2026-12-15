# Bind review results to the assigned candidate

- **Status:** Accepted
- **Date:** 2026-12-15

## Context

The coordinator required an explicit completion status that not every skeptic
was instructed to return. Retrying every review after an evidence request
wastes work, but repeating only the reporting skeptic after a repair leaves
the new candidate partially reviewed.

## Decision

Use the same completion and blocked statuses for engine reviewers and skeptics.
Identify the candidate, assignment, evidence and stable findings. Completion
describes the review, not acceptance. Retry a blocked pass with the missing
evidence, retaining unaffected results for the same candidate. After a repair,
review the affected tasks and refresh all required final passes against the
new candidate. Evaluate `auto` over the entire change. One pass covers claims
and gaps together; two split those lenses across independent reviewers.

## Consequences

Rechecks can focus on the repair while still covering the final candidate.
The coordinator records findings in existing engine evidence. The CLI resolves
policy; it cannot attest that a worker completed a review.
