---
name: h-tickets
description: Turn a spec, plan or agreed discussion into verifiable implementation tickets with blockers. Use for /h-tickets or splitting work for independent delivery.
---

# h-tickets

For this invocation follow the [h coordinator contract](../h-analysis/references/coordination.md).

Follow [planning artifacts](../h-spec/references/planning.md) for reading,
approval, writes and recovery. No map or separate spec is required.

**Success endpoint:** a dependency-checked breakdown with coverage and
ready tickets, published only as approved. Honor an earlier endpoint or a
request to pause.

1. Read the source and existing children. Extract accepted outcomes and
   their IDs. For a discussion, assign short criterion IDs in the breakdown
   and include the relevant context in each ticket. An unresolved decision
   is not an implementation task. If material questions remain, present a
   draft with the gaps and stop before publication. When resuming a partial
   batch, compare the intended keys, source revision and blocker graph with
   existing items, including unlinked ones. Preview only missing items and
   repairs. If nothing is missing, report the current ready set without writes.
2. Slice by observable behavior. Each ticket should be verifiable in a
   fresh session and include the necessary code, tests and documentation.
   For example, split search into "Find a document by title" and "Filter
   results by owner", not database/API/UI tickets. For a migration that
   cannot land this way, expand compatibly, migrate in verifiable batches,
   then remove the old form only after every batch is complete.
3. Give each ticket a stable key within its source and one clear outcome:

   ```markdown
   # <Short outcome>
   Kind: implementation
   Key: <stable key>
   Source: <spec reference and revision or agreed context>
   Covers: AC1
   Status: open
   Blocked by: <named prerequisites or none>
   ## Behavior and boundaries
   ## Acceptance criteria
   - [ ] <independently observable outcome>
   ## Verification
   <how to check it and what should happen>
   ## Comments
   ```

4. Trace every in-scope criterion to a ticket and every ticket back to a
   requirement. Remove duplicates and incidental sequencing. If a dependency
   is unclear, give `h-analyst` the affected slices and criteria and ask what
   would prevent independent delivery or verification. Validate all
   blocker references, including external ones. Reject self-links, cycles
   and missing prerequisites before writing. Order prerequisites first;
   use stable order among independent items. Report parallel opportunities.
5. Show the coverage, proposed split and blockers with the write preview.
   Invite corrections to granularity and dependencies in the same approval.
   For local output write one file per ticket in `issues/`, numbering new
   files from `01` or after the highest existing number. For hosted output
   create one child per ticket when a parent exists. Never rewrite the spec
   or close the parent. Use project labels only when applicable. Never mark
   a blocked ticket ready.
6. Report the verified paths or URLs and the ready set: open, unclaimed
   tickets whose prerequisites are confirmed complete. A new blocker is not
   complete merely because it now has an ID. Show `/h-resolve-ticket` with
   one real ready reference, if any, but do not invoke it. For drafts give
   proposed next items without claiming they exist.
