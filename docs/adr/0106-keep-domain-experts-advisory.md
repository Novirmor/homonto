# Keep domain experts advisory

- **Status:** Accepted
- **Date:** 2026-12-13

## Context

A database specialist can recommend a safe migration sequence. If installing
that specialist also imposed a design phase or a review gate, combining it
with a security expert could give one task two competing delivery processes.

## Decision

**Experts do not define the flow of work.** They can specify what to check,
which evidence matters and how to assess it. The caller decides when to
consult an analyst or reviewer. Installing an expert adds no mandatory step,
and consulting one neither selects nor switches an engine.

Following [ADR 0093](0093-separate-core-projection-from-development-engines.md):

- The selected engine owns implementation phases, verification and gates.
  A workflow such as `h` owns its external process. The coordinator handles
  delegation, state changes, commits and authorized publication.
- Managed expert agents are read-only. They return findings, proposed artifacts
  and acceptance criteria to the caller. They cannot run shell commands,
  delegate, write code or change lifecycle records. Referencing a user-owned
  agent grants no process authority and leaves its native permissions with
  the user.
- Standalone analysis or review can end with advice, without an engine,
  Git repository or lifecycle records. Implementation requires a separate
  request or an implementation goal already in scope.

## Consequences

The same [domain expertise](0105-separate-project-context-from-domain-expertise.md)
can serve `onto`, `to`, `no` or an independent consultation. The coordinator
must reconcile conflicting advice and pass relevant criteria to the writer.
Domain review cannot replace a required reviewer or skeptic, waive a check,
or authorize publication. A mandatory domain check belongs in the governing
engine or workflow policy.
