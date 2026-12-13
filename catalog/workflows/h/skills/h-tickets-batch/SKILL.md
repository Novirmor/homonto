---
name: h-tickets-batch
description: Split multiple specs or plans into dependency-linked implementation ticket sets. Use for /h-tickets-batch.
---

# h-tickets-batch

Follow [batch selection and handoff](../h-spec/references/batches.md) and
[h-tickets](../h-tickets/SKILL.md) for every source. One spec producing
many tickets needs only the single-source command.

**Success endpoint:** coverage per source and a combined dependency graph
with ready items. Honor an earlier endpoint or a request to pause.

1. Draft all breakdowns before publishing any. Qualify ticket keys and
   criterion IDs by source. Link a shared prerequisite once, with its own
   accountable parent; never merge unrelated tickets with similar titles.
2. Check coverage per spec, then validate the combined graph for cycles,
   missing dependencies and conflicting ownership across specs. Keep
   affected items as drafts. Do not expose private references across projects.
3. Preview the full split and cross-links. Obtain native approval per
   destination before writing, including local tickets. Create prerequisites
   first. A declined or failed prerequisite blocks dependent creation;
   never drop its edge to make the rest appear ready. Reconcile partially
   created sets by source and stable key before retrying.
4. Return parent links, confirmed items, missing edges and the verified
   ready set for `/h-spike-ticket-batch` or `/h-resolve-ticket-batch`.
   Do not start either command.
