# Reserve integrated review for final skeptics

- **Status:** Accepted
- **Date:** 2026-12-23

## Context

Reviewing the entire diff during the last task repeats final review and
makes the cost of checking one task depend on all preceding tasks. Two
general skeptics can still miss a separate failure mode at a new boundary.

## Decision

Use one focused reviewer per task by default, including the last. Check
acceptance, the immediate handoff and whether verification distinguishes a
wrong result. Keep joined-interface checks and the repair loop from
[ADR 0118](0118-bind-review-results-to-the-assigned-candidate.md).

Final skeptics review the integrated result before delivery. Only `auto`
can select a third pass for two independent material risks with distinct
probes. Assign one risk to robustness and reserve the other for a named
lens. Keep fixed counts and engine defaults.

## Consequences

`off` leaves task review and final verification without an independent
whole-change review. `auto` may spend another context on a focused probe.
Counting risk labels or changed files instead would reward overlap. Task
reviewers no longer report clarity or maintainability issues such as dead code,
duplication or misleading names; ask for them through an explicit review
requirement. A fixed count stays fixed: under `two` a change with more than two
independent risks gets no named third lens, so `auto` is the setting that adds
one. The coordinator records the failure paths and rationale; the CLI resolves
the configured policy, not the number of actual dispatches.
