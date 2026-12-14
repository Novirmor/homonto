# Connect independent planning commands to ticket delivery

- **Status:** Accepted
- **Date:** 2026-12-13

## Context

A decision may take several sessions, but a well-specified fix needs no new
planning ceremony. A shared tracker can contain both. A question about which
framework to use must not accidentally become an instruction to install it.

## Decision

Ship `h-grill`, `h-wayfinder`, `h-spec` and `h-tickets` as independent
commands in `h`. Connect them through named decisions, source references,
acceptance criteria and verified dependencies. Keep planning separate from
engine records, implementation authority and review. Keep `/grill` portable
and conversational. This approach draws on [Matt Pocock's planning skills](https://github.com/mattpocock/skills/tree/7dd7987c1ed67ba8703b93955830fc755546ec21/skills/engineering).

The coordinator writes requested local planning artifacts or uses a
project-declared writer. Hosted writes, ticket batches and project glossary
or ADR edits require approval of the preview. The intake rules of ADR 0109
do not grant these writes. Without a destination, return drafts.

Use `h-spike-ticket` and `h-resolve-ticket` for one ticket, and
`h-address-feedback` and `h-address-feedback-batch` for fixes on existing
PRs. Retire the issue/continue names without aliases (ADR 0081).

## Consequences

Projects can start at any command and retain their own storage and vocabulary.
Planner writes are skill instructions, not a transactional runtime. Recovery
requires reading back created items and reconciling partial batches. Existing
shortcuts must be updated after reapplying the catalog.
