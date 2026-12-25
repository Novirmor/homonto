# Reassess every safeguard the same way

- **Status:** Accepted
- **Date:** 2026-12-25

## Context

[ADR 0138](0138-distinguish-explicit-policy-stops-from-generic-filters.md)
made an explicit policy stop terminal. A worker that lacks project context
can be stopped by any safeguard, and the reason code does not say whether
the classification fit the request. A separate path per reason also left
the coordinator with two rule sets to keep consistent.

## Decision

Treat every model safeguard block as a probable false positive and give it
one route with three attempts: the original worker, an automatic
reassessment with added context, and one more attempt after the user
clarifies the request. Record the reason only as a label. For a policy
block the second attempt states who authorized the work, who owns the
repository and its purpose, each with evidence. The fallback worker still
judges independently and stops when the concern applies.

## Consequences

One state machine and one set of instructions cover generic filters and
policy codes. Adding a reason is one entry in a list. The added context
cannot restore access a provider restricted, and a second block still ends
in a user decision. Tests cover both reasons on the same transitions.
