# PR review protocol

## Coordinator: choose the scope

Give the primary `h-review` worker the whole PR. Name the risks suggested by
the diff, its consumers and the acceptance criteria. Pass this protocol and
the [draft rubric](draft-format.md) as absolute, worker-readable paths or
inline text alongside the ready pack. A lens is a question to investigate:

| Signal | Lens and question |
|---|---|
| Changed branches, defaults or state | Correctness: which boundary input or transition breaks an invariant? |
| New abstraction or dependency | Architecture: which responsibility moves, and what coupling or duplicated policy follows? |
| Changed API, schema, config or persisted data | Regression: can existing consumers, old data and mixed versions still work? |
| External calls, retries or fallback | Reliability: what happens after partial success, cancellation, or a swallowed error? |
| New trust boundary | Security: where are authorization and input constraints enforced before use? |
| Shared state or asynchronous work | Concurrency: which interleaving loses an update or leaves resources live? |
| Hot path or growing collection | Performance: how do calls, memory and work scale at realistic sizes? |
| Changed behavior or tests | Testing: what wrong result would still pass? |
| Ticket, public promise or project rule | Contract: what requirement, documentation or applicable decision disagrees with the implementation? |

Use the relevant lenses together. For a single PR with an independent high-risk
question, give a second worker that question and the same snapshot, without
the first worker's conclusions. In a batch, keep one worker per PR.

## Worker: trace behavior

1. Establish the intended change from the description, linked criteria and
   existing contracts. Start with the design and the code that implements it.
   Identify what must change and what must still hold.
2. For each changed behavior, compare the preimage in the pinned diff with
   head. Follow inputs through callers, checks and side effects to observable
   results, including consumers outside the diff. Trace a normal case and the
   most relevant boundary or failure case. Check each affected consumer of
   a changed contract. Request exact pinned excerpts for missing links.
3. Inspect the tests and their assertions. Pick a plausible broken result:
   would the test fail for that reason? Would a correct refactor still pass?
   Name the smallest distinguishing case. Green CI alone proves neither.
4. Cover every hand-written change in scope; check generated output against
   its source. Continue after the first defect. Account for each affected
   behavior and acceptance criterion with evidence or an explicit gap.
   Report a material coverage gap under Verification; missing tests alone
   do not prove a product defect.

Return one candidate per root cause, anchored to the smallest relevant changed
range. Give the trigger, old and new outcomes, expected behavior and its
source, concrete impact, and the supporting call path or reproducer. Include
the smallest fix or regression check. Cite the applicable rule for a policy
violation. Flag intentional changes only when they break a demonstrated
obligation. Keep pre-existing issues, personal preferences and routine lint
out of findings.

## Coordinator: independently verify before drafting

Reconstruct each candidate from the pinned evidence yourself. Try to disprove
it: was it already broken, is the path unreachable, does a caller guard it,
does a downstream guarantee prevent the effect, or is this the intended
contract? Check whether existing tests exercise the exact trigger. Use a
focused probe when needed and permitted; distinguish static evidence from an
observed run. Agreement between workers is not proof.

- **Confirmed** — the change introduces or exposes an actionable defect on a
  reachable path. Keep the evidence and impact; assign priority and merge
  advice using the draft rubric.
- **Disproved** — discard the candidate, including duplicates of a rejected
  claim.
- **Insufficient evidence** — obtain the missing pinned context and reassess.
  If a hypothesis remains unresolved with a complete review, put the specific
  question or verification gap outside Findings. A missing required component
  or uncovered review scope means the review is incomplete, not clean.

Merge duplicates by root cause across lenses and existing threads, preserving
distinct triggers. Reference an existing thread rather than reposting it.
Before reporting no findings, check the worker's coverage against the file
inventory and criteria. Record residual risks even when no defect survives.
