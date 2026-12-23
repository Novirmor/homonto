# Verify h review findings before drafting

- **Status:** Accepted
- **Date:** 2026-12-23

## Context

A real changed line can support a false claim: an unchanged caller may
already guard the failing input. Checking locations and duplicate threads
cannot distinguish these cases. The former critical label also grouped a
likely bug with a release blocker.

## Decision

Single and batch PR reviews share a protocol. The reviewer traces changed
behavior and reports candidates. The coordinator independently challenges
each against pinned evidence before drafting. It already owns the probes
that a read-only reviewer cannot run ([ADR 0035](0035-deny-shell-access-to-concurrent-specialists.md)).

Rank confirmed findings P0–P3 by impact and urgency. Record merge blockers
separately so even a limited defect can violate a required contract. Formal
approval excludes P0, P1 and any merge blocker.

## Consequences

Verification costs coordinator time. A fresh agent per finding would add
another full context handoff for each claim and multiply batch costs.
The coordinator sees the original claim, so the protocol requires checking
counterevidence, not simply accepting reviewer agreement.
