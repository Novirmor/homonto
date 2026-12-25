# Distinguish explicit policy stops from generic filters

- **Status:** Partially superseded by
  [0139](0139-reassess-every-safeguard-the-same-way.md) (a policy stop is
  no longer terminal)
- **Date:** 2026-12-25

## Context

A provider can report both `content-filter` and `cyber_policy` for one
worker. The more specific signal can arrive later, on execution failure.

## Decision

Prefer the explicit policy code. Surface it to the parent without provider
response text. The coordinator binds it to the original assignment and
records a terminal state, including when a clarification is pending.

## Consequences

Generic filters retain the [bounded reassessment procedure](0137-reserve-safeguard-retries-in-the-workflow-runtime.md).
A late policy signal cannot undo a dispatch that already started. It stops
further reservations once recorded. Free-form errors remain unclassified.
