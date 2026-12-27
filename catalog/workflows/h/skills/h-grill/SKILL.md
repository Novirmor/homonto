---
name: h-grill
description: Interview the user about a design and document settled terminology, technology choices, frameworks and architecture. Use for /h-grill or a design interview with glossary and ADR updates.
---

# h-grill

For this invocation follow the [h coordinator contract](../h-analysis/references/coordination.md).

Follow [planning artifacts](../h-spec/references/planning.md) for scope,
source handling and write authority. Use the [design interview](references/interview.md)
even without any standalone skills or experts installed.

**Success endpoint:** a decision summary and the agreed documentation
updates or drafts. Honor an earlier endpoint or a request to pause.

## Capture decisions as they settle

1. Find the project's domain documentation pointer, glossary, ADR index
   and contribution rules. Respect separate contexts: the same word can
   mean different things in billing and fulfillment. If the project has
   `GLOSSARY-MAP.md`, select the relevant glossary before proposing a change.
   If conflicting usage or an unclear technical constraint could change a
   recommendation, give `h-analyst` that question and the relevant examples
   or ADRs. Check its evidence and leave the choice to the user.
2. Keep a running record of decisions, rationale, evidence and open questions.
   When a term settles, draft a concise definition with a distinguishing
   example in the right context. Keep framework details out of the glossary.
   When a technical decision is costly to reverse, has a meaningful rejected
   alternative and would surprise a future maintainer, draft an ADR. Include
   context, options, choice, consequences and a way to verify the assumption.
   For routine choices, the summary is enough.
3. Use project-owned documentation only. Follow its naming, numbering, index
   and supersession rules. Never rewrite an accepted decision in place or
   mark a proposal accepted on the user's behalf. Respect engine-owned record
   boundaries; if a change requires an engine process, return a proposed diff.
   With no documented destination, offer the glossary entries and ADR text
   in conversation. Do not initialize a docs tree or edit agent instructions.
4. For requested local doc edits, show the paths and exact changes together
   and obtain native approval before writing. Recheck originals and numbering,
   preserve concurrent edits and validate links and index entries afterward.
   Without approval keep drafts. A tracker destination alone never authorizes
   changes to project docs, or vice versa.
5. Summarize decisions by name, link written artifacts and distinguish drafts,
   unresolved risks and the next question. The summary can feed `/h-spec`
   directly. Do not implement, publish tickets or start a lifecycle.
