# Separate project context from domain expertise

- **Status:** Accepted
- **Date:** 2026-12-13

## Context

A team wants agents to respect its conventions and understand a legacy system.
Packaging those facts as a `company` or `legacy` expert would duplicate the
project's own records and make every consumer depend on a specialist just to
learn what a term means.

## Decision

Keep three responsibilities distinct:

- **Project context** records what is true here: terminology, constraints,
  accepted decisions and system history. Link to the project's own sources
  from its agent instructions ([ADR 0094](0094-read-project-context-instead-of-owning-tracker-providers.md)).
- **A skill** teaches a reusable method. A writer can apply a migration
  checklist directly without delegating the task.
- **A domain expert** applies a method to evidence and returns a judgment.
  Pair a domain skill with distinct analyst and reviewer roles when a task
  benefits from specialist analysis or independent review.

The initial builtin domains are architecture, UI/UX, database and security.
Teams can supply their own specialists. A team-specific method can justify
one; the existence of internal documentation alone does not.

## Consequences

Projects can update their facts without repackaging experts. The caller must
identify the relevant sources and pass them to the specialist. Missing facts
remain explicit assumptions or questions. An expert's proposal does not
supersede an accepted project decision.
