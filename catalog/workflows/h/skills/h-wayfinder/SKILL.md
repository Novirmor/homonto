---
name: h-wayfinder
description: Map a large uncertain goal into linked decisions or resume one open question across sessions. Use for /h-wayfinder or a decision map, not an implementation backlog.
---

# h-wayfinder

For this invocation follow the [h coordinator contract](../h-analysis/references/coordination.md).

Follow [planning artifacts](../h-spec/references/planning.md) before reading
or writing. Work on decisions, not implementation. Use descriptive titles
as links so the map is readable without opening every item.

**Success endpoint:** a new map or one decision advanced on an existing map,
with the next available questions or the reason none are available. Honor an
earlier endpoint or a request to pause.

For a new or resumed map, if a factual gap could change which decision
comes next, give `h-analyst` that question, relevant sources and prior
answers. Verify the evidence before changing dependencies.

## New goal

1. Establish the destination: what must be known, by whom and for which
   outcome? Look up facts first. For a consequential choice, ask one native
   question with a recommendation and its trade-off. For an engineering
   goal use the [design interview](../h-grill/references/interview.md)
   to surface product and technical decisions without resolving every
   branch or editing project docs. If the work is already
   clear, say why and hand back a direct route to a spec or tickets instead
   of manufacturing a map.
2. Scan across the goal for decisions affecting scope, behavior, constraints
   and verification. Turn each precise question into a separate **decision**
   child. A precise but blocked question still merits a child. Keep vague
   uncertainties on the map. Reject cycles and missing dependencies.
3. Use the following shape. On a hosted tracker use a map parent and decision
   children. Locally use `map.md` and `decisions/` under the effort. Keep
   decisions out of implementation queues and ready-for-agent labels.

   ```markdown
   # <Effort>
   Kind: map
   Key: <stable effort key>
   ## Destination
   ## Constraints and sources
   ## Decisions made
   <!-- One linked sentence per answer; details stay on the child. -->
   ## Still unclear
   ## Out of scope
   ```

   ```markdown
   # <Question in plain language>
   Kind: decision
   Key: <stable key within this map>
   Map: <reference>
   Method: research | choice | experiment
   Status: open
   Blocked by: <named references or none>
   ## Question
   <What would settle this? Which later choice depends on it?>
   ## Answer
   ```

4. Save or present the map and its children together. Number local decisions
   from `01`, appending after the highest existing number on resumption.
   List the first
   available decisions and stop. Charting does not also answer them.

## Existing map

1. Reload the map and enumerate its current children, including all pages.
   The available set is open, unclaimed decisions whose blockers are all
   resolved. Verify membership and status; missing evidence is not resolution.
   Take the requested eligible child or the first in stable tracker order.
   Never take over another person's claim. If blocked, name what must change.
2. Work on one decision per invocation. Recheck ownership before starting
   and before recording. Use the project's claim mechanism if required,
   subject to the same write approval; otherwise do not assume exclusivity.
   Read the relevant prior answers. For research, cite evidence. For a
   choice, use the [design interview](../h-grill/references/interview.md)
   within that question only and get the human's actual decision.
   For an experiment, use existing
   results or describe the smallest missing experiment; do not implement it.
   Leave an unanswered question open.
3. Record the answer, evidence, rationale and implications on the child.
   Mark it resolved only with an answer. Link its gist on the map. Convert
   newly precise uncertainties into children, update affected dependencies
   and distinguish exclusions from decisions. Reconcile concurrent changes;
   never replace a newer map with the session's copy.
4. Recompute the available set. A map is complete only when no unresolved
   decisions or in-scope uncertainties remain. A blocked or claimed set is
   not completion. Give the map reference for resumption or `/h-spec`.
