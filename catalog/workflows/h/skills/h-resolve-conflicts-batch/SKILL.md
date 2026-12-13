---
name: h-resolve-conflicts-batch
description: Resolve only merge conflicts on multiple open GitHub PRs. Use for /h-resolve-conflicts-batch.
---

# h-resolve-conflicts-batch

Follow [batch selection and handoff](../h-spec/references/batches.md).
Use [h-review-batch](../h-review-batch/SKILL.md) only for PR selection,
pagination, size consent and relationship discovery. Apply
[h-resolve-conflicts](../h-resolve-conflicts/SKILL.md) independently to each
selected PR. No engine, feedback fixes, comments, thread changes or PR merges.

**Success endpoint:** a verified same-head push, evidenced no-conflict
result or blocker per PR. Honor an earlier endpoint or a request to pause.

1. Verify canonical head and base repositories, branches and OIDs. Detect
   shared heads before writes; conflicting targets for the same head need
   explicit disposition. Resolve stacked PRs base first.
2. Serialize shared checkout writes. Refresh and probe each pinned pair
   after any prerequisite moves. A clean pair needs no commit or push.
   Preserve interrupted merges; never transfer a resolution or verification
   result between PRs. If a pair changes, revalidate before proceeding.
3. Push verified conflict-only changes normally to the same head. Reconcile
   uncertain pushes, recheck the remote pair and report actual outcomes.
   Block affected dependents only. Mergeability does not prove CI passed.
