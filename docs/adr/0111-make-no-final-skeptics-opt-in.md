# Make final skepticism opt-in for no

- **Status:** Accepted
- **Date:** 2026-12-14

## Context

The minimal engine already has an implementer and a separate reviewer.
ADR 0090 added two more reviews by default, even for small local changes.

## Decision

Default the final skeptic policy for `no` to `off`. Keep implementation,
verification and `no-reviewer`. Keep `no-skeptic` available for explicit
requirements and the shared or per-engine settings from ADR 0092.

## Consequences

Unconfigured projects avoid two extra passes but lose their independent
conformance and robustness checks. Set `no = "two"` under
`[workflow.final_skeptic_by_engine]` to retain both. The defaults for `to`
and `onto` stay at one and two passes respectively.
