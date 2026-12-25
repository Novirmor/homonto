# Reassess worker safeguard blocks once

- **Status:** Accepted
- **Date:** 2026-12-25

## Context

A worker can miss project context that explains a legitimate request. Replaying
the whole workflow after a model refusal risks repeating completed writes.

## Decision

Offer one optional `safeguard_fallback` builtin per harness. The coordinator
can see the worker's refusal, inspect partial work and supply the missing
context. It sends only the interrupted assignment for independent reassessment
and one retry. User refusals, permission denials and workflow gates remain
separate decisions.

A clarification from the user can change the assignment's interpretation.
When the automatic retry leaves a concrete ambiguity, the coordinator asks
once and sends the clarified assignment for a final attempt. Repeating the
same request without new information would only recreate the block.

## Consequences

The fallback can finish source edits but needs the coordinator to run shell
checks. The retry relies on a live coordinator seeing an explicit model block;
it cannot recover a terminated session. Projects that omit the worker need
no additional model configuration.
