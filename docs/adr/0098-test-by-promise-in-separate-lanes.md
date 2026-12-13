# Test by promise, in separate lanes

- **Status:** Accepted
- **Date:** 2026-12-12
- **Guide:** [`docs/agents/testing.md`](../agents/testing.md)

## Context

The suite grew to about 52,700 lines of Go tests against 42,100 lines of
code, 1,510 top-level tests, about 355 seconds run one after another, with
`t.Parallel` used nowhere. It mixes unlike things in the same packages: pure
logic tables, projections onto temporary homes, full `onto` lifecycles on real
git repositories, safety checks, Node-driven plugin contracts and about 166
assertions that a phrase appears in a skill or prompt. Keeping it up is the
main cost. It still missed what mattered on 2026-12-12: every check passed
while nothing automated showed that OpenCode loads the workflow plugin.

## Decision

A test exists to protect a promise homonto makes. Each promise gets its own
kind of test, with its own home, task and cadence:

| Lane | Protects | Runs |
|---|---|---|
| `unit` | the logic below a boundary | every PR |
| `projection` | config in, native files or a refusal out; idempotence; your own files untouched | every PR |
| `engine` | `onto` and `to` never allow an illegal step and never lose or corrupt records, including after an interruption | every PR |
| `safety` | the numbered guarantees in the testing guide, attacked by a model that makes mistakes or is misled | every PR |
| `compat` | the latest OpenCode and Claude Code load and use what homonto projects (real tool, fake model) | by hand, before releases |
| `evals` | the catalog makes models behave as intended (real tool, real model, repeated runs; a rate, not pass/fail) | by hand, after catalog changes and before releases |

- **Safety is a list.** Guarantees are numbered (S1, S2, …) in the guide.
  Every safety test names the guarantee it attacks, and a check fails when a
  guarantee has no test or a test names an unknown one. The adversary is a
  model that makes mistakes or is misled (prompt injection, a tampered
  question, a replayed approval, the wrong agent); the user and the harness
  are honest.
- **Engines are tested systematically:** interruption at every write, then
  the next run must recover or refuse cleanly, plus random command sequences
  checked against a model of the legal transitions.
- **Projections are compared as whole trees** against reviewed golden
  snapshots, instead of many hand-written assertions.
- **Wording is not tested.** Exact phrases in skills, prompts, docs and error
  messages are not asserted. Each existing phrase check is deleted once an
  eval scenario covers the rule it protects.
- **Compatibility tracks the latest harness releases.** Compat and evals are
  run by a person, not by CI: evals need a real model and judgment on their
  rates, and both are part of the release checklist.
- **Speed:** the per-PR lanes run in parallel and target three minutes. The
  full gate (`scripts/gate.sh`) runs on pushes to `main` and before a release,
  not on every PR.
- Every bug fix lands with a test, in the lane of the promise it broke, that
  failed before the fix.

## Consequences

Tests move out of their packages into lane packages over several steps (the
plan is in the guide); until a file moves, its lane is recorded in the
inventory. PRs no longer run the Docker suites, which this ADR trades for speed:
a regression that only those suites catch shows up on `main`. Compatibility
and evals depend on someone running them before a release.
Rewording a skill no longer breaks a test, but it can lower an eval's rate.
