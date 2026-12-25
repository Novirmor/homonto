# Reserve safeguard retries in the workflow runtime

- **Status:** Accepted
- **Date:** 2026-12-25

## Context

The [reassessment procedure](0136-reassess-worker-safeguard-blocks-once.md)
can lose its attempt count during compaction. A filtered child can also
terminate without telling its parent why. A model stop and a rejected tool
request require different decisions.

## Decision

Keep assignment ownership with the coordinator. OpenCode reports a child's
structured `content-filter` finish to its parent separately from permission
handbacks. Do not classify free-form errors or infer a block from silence.
Where the harness lacks this signal, use the worker's explicit report.

The optional coordinator tool `homonto_safeguard` reserves an attempt before
dispatch. A second reservation requires a matching native question and reply.
The coordinator judges whether the answer changes the task. Save the phase
and correlation identifiers under `.homonto/safeguards/`, scoped by config,
harness and session. Keep prompts, answers and provider responses out of it.

## Consequences

Recovery survives restart in the same session. Losing a dispatch response
requires inspecting the original work: a reservation does not prove execution.
Completed and stopped entries prevent replay under the same assignment ID.
The runtime cannot identify the same work under a new ID, dispatch on its
own or continue a closed coordinator. Without the runtime the coordinator
can apply the procedure only from conversation history.
