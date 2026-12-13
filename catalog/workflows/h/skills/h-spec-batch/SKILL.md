---
name: h-spec-batch
description: Synthesize separate project specs from multiple discussions, maps or briefs. Use for /h-spec-batch.
---

# h-spec-batch

Follow [batch selection and handoff](../h-spec/references/batches.md) and
[h-spec](../h-spec/SKILL.md) for each feature.

**Success endpoint:** one spec per feature with readiness and cross-feature
dependencies. Honor an earlier endpoint or a request to pause.

1. Match the selected inputs to their intended outcomes. If several briefs
   describe one feature, reconcile them into one spec. Do not guess whether
   competing proposals represent distinct products.
2. Preserve each spec's key and scope criterion IDs by spec. Compare shared
   contracts, data ownership, compatibility and rollout expectations before
   declaring readiness. Mark affected specs draft when decisions conflict.
3. Check for path or tracker identity collisions before writes. Keep one
   destination per spec and its own verification plan. Report drafts with
   the missing choices and give `/h-tickets-batch` the ready references only.
