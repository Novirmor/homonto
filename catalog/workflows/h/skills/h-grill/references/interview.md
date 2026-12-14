# Design interview

Start with the intended outcome and the most consequential uncertainty.
Read relevant ADRs, code, tests, manifests, lockfiles and deployment settings
first. Distinguish observed behavior, constraints, proposals and unknowns.
If the code contradicts the docs, cite both and ask about intended behavior
only when evidence cannot settle it. Do not ask the user to list installed
frameworks or versions you can inspect.

Ask one question at a time through the native question tool. Explain which
decision it unlocks, recommend an option with the strongest reason against
it, and offer a viable alternative. Wait for the answer. Follow its consequences
before moving to another topic. Revisit downstream assumptions when an earlier
choice changes. No answer is not consent.

## What to probe

For engineering work, investigate technical choices as well as product behavior.
Ask about material unresolved trade-offs even if the user started with a UI
or business problem. Choose relevant probes, not a fixed questionnaire:

- **Domain and users.** Which actor owns the operation? What exactly counts
  as complete? Try a counterexample: can a partially refunded order still
  be "paid"? Resolve overloaded terms with concrete examples.
- **Technology and runtime.** What deployment targets, devices, licensing,
  team skills, latency or memory limits rule out an option? For a greenfield
  project propose a stack against those constraints. For an existing system
  compare with keeping the current stack, including support and upgrade cost.
- **Frameworks and dependencies.** Which missing capability justifies a new
  framework rather than an existing library or the standard runtime? Check
  compatibility, maintenance, lock-in and the migration path. Ask for the
  acceptable trade-off, not a popularity vote.
- **Architecture.** Where should state and invariants live? Which modules
  must deploy together? Compare a module in the current process with a
  separate service using failure modes, ownership and operating cost.
- **Data and contracts.** Test concurrency, consistency, tenancy, privacy,
  API compatibility, migrations and rollback. What happens after a duplicate
  request or a timeout after commit?
- **Evidence.** Which observable result would overturn the recommendation?
  Pin down meaningful thresholds, representative load, failure recovery
  and the smallest discriminating test. Mark missing measurements unknown.

Example: "The service already uses PostgreSQL. Keeping search there avoids
another deployment, but indexing could slow writes. Can the product tolerate
results lagging by a minute, or must edits appear immediately?" Use the answer
to compare designs; do not silently assume either a new service or a latency
target.

Stop when the remaining choices are cheap to reverse, outside the question
or explicitly deferred. Record the unresolved items instead of guessing.
