---
name: h-spike-ticket-batch
description: Research multiple project tickets without implementation, including blocked work. Use for /h-spike-ticket-batch.
---

# h-spike-ticket-batch

Follow [batch selection and handoff](../h-spec/references/batches.md).
Accept ticket references or a scoped collection of implementation tickets.
For each, run [h-spike-ticket](../h-spike-ticket/SKILL.md) through its
research endpoint. No engine selection, source edits, branches or pushes.

**Success endpoint:** a citation-checked brief or explicit failure per ticket
and a summary of dependencies. Honor an earlier endpoint or a request to pause.

1. Keep separate packets keyed by canonical ticket, source aliases and
   inspected revisions. Dispatch read-only `h-spike` workers in bounded waves.
   Validate citations per ticket, including any shared findings. Report
   conflicts and blockers without changing tracker status.
2. Keep non-GitHub briefs in conversation. For eligible standalone GitHub
   items, group exact comment previews by destination under the
   [draft policy](../homonto/references/publication.md#comment-and-review-drafts).
   Obtain explicit per-item approval, respecting tool limits, recheck each
   destination and report confirmed comment URLs. A no-post request skips
   all offers. Never publish research nested in resolve by default.
3. Report separate recommendations, unknowns, source revisions and which
   tickets can proceed. Research success is not implementation readiness.
