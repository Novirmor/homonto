# Suggest the next onto step

- **Status:** Accepted
- **Date:** 2026-12-15

## Context

An empty light scaffold derives build before setup is finished. A recorded
close can require verification again. Neither the recorded phase nor its
first gate alone identifies the skill that owns the next work.

## Decision

Expose a compact, read-only `onto next` for active changes. Reuse artifact
derivation and the recorded phase gates from ADR 0114. Show the suggested
skill and step separately from the first blocking gate. Earlier work can
be repaired in place; later artifacts still require the current exit review.

## Consequences

The command suggests where to resume. The coordinator assesses scope and
evidence. Mutations still check their own preconditions under lock. Existing
handoffs retain their metadata-only format and `gate` lists all decisions.
