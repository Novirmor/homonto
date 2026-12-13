---
name: h-wayfinder-batch
description: Chart several goals or advance independent decision maps together. Use for /h-wayfinder-batch.
---

# h-wayfinder-batch

Follow [batch selection and handoff](../h-spec/references/batches.md) and
[h-wayfinder](../h-wayfinder/SKILL.md) separately for each effort.

**Success endpoint:** one map outcome per effort and the next available
questions. Honor an earlier endpoint or a request to pause.

1. Separate new goals from existing maps. For a new goal chart the map only.
   For an existing map load all child statuses, claims and blockers. Two
   references to the same map are one selection, not two turns.
2. Advance at most one decision per existing map. Check cross-map blockers
   against actual answers. Link to a shared decision rather than copying an
   answer into unrelated contexts. Ask human choices serially and never
   take over another session's claim.
3. Re-read each map before saving the child answer and updating the index.
   Newly available children wait for the next invocation. Keep unanswered
   questions open. Report blocked maps separately from completed ones;
   identify the latter as possible inputs to `/h-spec-batch`.
