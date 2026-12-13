---
name: h-grill-batch
description: Interview the user about multiple designs and document shared and local choices. Use for /h-grill-batch.
---

# h-grill-batch

Follow [batch selection and handoff](../h-spec/references/batches.md) and
[h-grill](../h-grill/SKILL.md) for each named design.

**Success endpoint:** a decision record per design and an index of shared
choices. Honor an earlier endpoint or a request to pause.

1. Compare goals, terminology, current technologies, frameworks, architecture
   and constraints. Identify the upstream choices that affect several designs.
2. Run one interview, one native question at a time. Name the affected
   designs before each shared choice. Never transfer an answer to another
   context without checking applicability. Then ask only the remaining
   design-specific questions. Keep contradictory requirements visible.
3. Give each decision a named owner and link it from the affected summaries.
   Keep separate glossaries for distinct contexts. Combine doc diffs by
   destination, reconcile conflicting definitions and allocate ADR numbers
   serially. Obtain the single skill's preview approval before editing.
4. Return the summaries or drafts for `/h-spec-batch`, separating unresolved
   questions by design. Do not start implementation.
