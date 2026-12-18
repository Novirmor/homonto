# Recommend to for end-to-end development

- **Status:** Partially superseded by 0123 (light eligibility)
- **Date:** 2026-12-15

## Context

Describing `to` as a choice for small fixes led to applying the eligibility
limits of `onto light` to a separate engine. Someone building a side project
may want to ship whole features while keeping one plan per change.

## Decision

Recommend `to` throughout product development when a resumable plan, recorded
checks and Git history meet the project's needs. Split larger features into
reviewable outcomes and check the combined behavior. Apply light eligibility
only within `onto`. Recommend full `onto` for formal design, evidence gates
or heightened risk. Respect explicit choices and binding project requirements.

## Consequences

A feature spanning multiple modules may fit `to` while ruling out `onto light`.
The shared review loop applies throughout. Project growth alone triggers no
engine conversion.
