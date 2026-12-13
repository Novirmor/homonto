---
name: h-resolve-ticket-batch
description: Implement and deliver multiple project tickets in dependency order. Use for /h-resolve-ticket-batch.
---

# h-resolve-ticket-batch

Follow [batch selection and handoff](../h-spec/references/batches.md) and
[h-resolve-ticket](../h-resolve-ticket/SKILL.md) for every eligible item.
The batch is not one combined change, one engine decision or one PR.

**Success endpoint:** a verified delivery, no-op or explicit blocker for
every selected ticket. Honor an earlier endpoint or a request to pause.

1. Accept an explicit ticket list or a scoped implementation collection.
   For a directory or spec, select open implementation children only.
   Exclude maps, decisions, specs and unrelated files. Check current claims,
   linked criteria and native and textual blockers using
   [ticket scope](../h-spike-ticket/references/tickets.md). Report ineligible
   items. Never implement an unselected prerequisite.
2. Process ready tickets in stable dependency order. Run the required spike
   for each, without an unsolicited comment offer. Recheck earlier briefs
   against current sources. Preserve each resumed task's engine, scope,
   isolation, target and outstanding receipts. Honor an explicit batch-wide
   choice only where compatible. Follow normal selection for undecided work.
3. Serialize writes in shared repositories. Keep each ticket's commits,
   review, verification and integration evidence separate. Never reuse
   another ticket's PR or receipt. Local delivery never grants a push.
   Recheck the receiving base after every delivery; stop an affected task
   if it would inadvertently include another ticket's undelivered commits.
4. Refresh blockers before every dependent. An open PR is not a completed
   prerequisite. Require the project's completion evidence and verify any
   required changes are present on the intended base. Never merge a PR,
   close a ticket or retarget a branch to unblock the queue. Do not wait
   indefinitely for outside changes; report what must happen and continue
   independent work.
5. On resume reconcile each candidate, archive, local result and remote
   delivery before repeating work. Report criterion results, OIDs or URLs
   and the exact outstanding step per ticket. List confirmed GitHub PRs
   for `/h-review-batch` without starting review or publishing comments.
