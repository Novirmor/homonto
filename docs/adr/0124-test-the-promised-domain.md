# Test the promised domain

- **Status:** Accepted
- **Date:** 2026-12-18

## Context

Onto accepted a formatter that promised exact output for arbitrarily large
integers. One verification run reproduced a conversion failure but treated
the runtime limit and the size of the tests as the supported range.

## Decision

Challenge universal guarantees with a bounded probe at a plausible failure
boundary. A reproduced violation on a supported input fails the scenario
and the verification round. Only the applicable contract can exclude the
input. Apply the same rule to coordinator and skeptic findings.

## Consequences

The coordinator records the counterexample or the applicable exclusion in
the existing evidence. A verification-only assignment can stop at failure;
normal execution follows the repair rules in ADR 0061. A passing sample
does not prove a universal property.
