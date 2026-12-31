# Share engine stage names

- **Status:** Accepted
- **Date:** 2026-12-30

## Context

`to` and `onto` name the same work differently and group it into different
phases. In particular, `to` can record `done` before the requested delivery.
`no` already uses the same task loop, but held its order only in agent instructions.

## Decision

Use `plan`, `implement`, `verify`, and `finish` as common stage names for
progress. Show substages when observable and keep native commands and record
formats. Treat `done` as the outcome of reaching the requested endpoint.

Ship `no next` as a stateless router for the coordinator's session reports.
It accepts the coordinator's account of what happened and returns the next
step, including a return to implementation on a repair. It runs no checks or
delivery commands and creates no workflow records. This amends
[ADR 0067](0067-separate-workflows-from-engines.md).

## Consequences

Status can distinguish `finish` from native `to done` without claiming to know
whether delivery happened. `no` gains a repeatable loop but cannot recover
evidence from a previous session or establish that a check ran.
