# Classify adapter plan errors

- **Status:** Accepted
- **Date:** 2026-12-27

## Context

The same foreign hooks file stopped one host but permitted a partial apply on another. The projector inferred severity from a host name.

## Decision

Abort for invalid projections and ownership conflicts, including foreign links. Skip only explicitly unavailable integrations, preserving native fault isolation for host-local errors. Generic projection does not require the host executable.

## Consequences

A mixed installation stops before applying any changes when ownership of managed paths is disputed. Existing native unreadable-settings warnings still identify partial plans.
