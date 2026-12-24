# Delegate context analysis in h

- **Status:** Accepted
- **Date:** 2026-12-23

## Context

A ticket spike, a disputed review comment and a merge conflict can all
require tracing the same behavior through callers. A ticket brief asks the
wrong questions for the latter two. Having the reviewer propose a resolution
also makes it responsible for judging its own recommendation.

## Decision

Use one read-only `h-analyst` for these questions. It selects methods from
the internal `h-analysis` skill according to the evidence needed. A spike
still requires the ticket brief. Other commands delegate when a question
needs investigation and can reuse an answer while its evidence holds.

`homonto` owns authoritative intake, decisions and publication. `h-review`
receives verified context and independently examines the candidate. Analyst
advice cannot satisfy a review or replace the coordinator's verification
([ADR 0129](0129-verify-h-review-findings-before-drafting.md)).

## Consequences

One worker avoids a model assignment per method, at the cost of sharing a
model and permission profile across them. Existing installations must rename
the `h-spike` subagent configuration to `h-analyst` ([ADR 0081](0081-support-only-the-live-version.md)).
The user-facing command remains `/h-spike-ticket`.
