---
name: h-spec
description: Synthesize a project specification from a discussion, brief, decision map or tracker item. Use for /h-spec or writing a feature spec outside an engine lifecycle.
---

# h-spec

For this invocation follow the [h coordinator contract](../h-analysis/references/coordination.md).

Follow [planning artifacts](references/planning.md) for sources, destinations
and publication. A discussion alone is enough. Do not require a decision map
or start another interview.

**Success endpoint:** one project spec with verifiable acceptance criteria,
its source references and any unresolved decisions. Honor an earlier endpoint
or a request to pause.

1. Read the supplied material, including any `/h-grill` summary, glossary
   and accepted ADRs. For a map, follow relevant answer links and
   check unresolved children and uncertainties. For a revision, read the
   existing spec and preserve stable criterion IDs, history and unrelated
   sections. Check current behavior against code and tests where available.
   If a disputed behavior or constraint affects an acceptance criterion,
   ask `h-analyst` to reconcile the relevant sources for that criterion.
   Check its citations and keep unsettled product choices open.
2. Write from the affected person's perspective. Include only decisions
   supported by the evidence. Separate requirements from proposed solutions.
   Cover important failure, permission, migration and compatibility cases
   when relevant. Prefer a small number of observable scenarios over a
   catalogue of internal modules.

   ```markdown
   # <Outcome>
   Kind: spec
   Key: <stable effort and spec key>
   Status: draft | ready
   Sources: <brief, decisions, project constraints>
   ## Problem and users
   ## Intended behavior
   ## Acceptance criteria
   - AC1: Given … when … then …
   ## Decisions and rationale
   <technology, framework, architectural boundaries and trade-offs where relevant>
   ## Verification
   - AC1: <observable check, boundary and expected result>
   ## Out of scope
   ## Open questions and assumptions
   ```

3. Check each criterion against its verification method. Prefer existing
   public interfaces and cite relevant prior tests. Proposed checks are not
   passing evidence. Mark the spec draft if any material decision is missing,
   a requirement conflicts with accepted policy or its outcome cannot be
   checked. Name exactly what would unblock it; never invent consent.
4. Present or save `spec.md` for a local effort, or one spec on the chosen
   tracker. Return its reference, readiness and any gaps. A ready spec can
   be passed to `/h-tickets`; do not create children or start work here.
