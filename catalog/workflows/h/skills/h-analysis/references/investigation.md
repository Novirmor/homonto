# Investigation

Locate the behavior by symbol, filename and naming convention. Follow imports
and call sites from the entry point to the observable result. Check nearby
tests and alternative paths before claiming absence. Rank root-cause
hypotheses by code evidence, including evidence against each. Name the
smallest probe that would distinguish remaining explanations.

## Ticket spike brief

Use the supplied title, body, relevant comments, linked requirements,
verification expectations and known blockers. Identify the source revision
inspected where applicable. Return, in this order:

- **Findings** — what the ticket means in this codebase, each code claim
  cited as `path/to/file.ext:line`.
- **Ticket requirements** — retain supplied source references, revisions and
  accepted decisions. Pair covered criteria (including IDs) with the observable
  result, affected repo aliases and expected check. Identify dependencies and
  distinguish reported status from facts you verified.
- **Candidate code paths** — the files and symbols a fix would touch.
- **Unknowns** — what blocks implementation and where the answer likely lives.
- **Risks** — compatibility, security, migration or data-integrity hazards.
- **Approach sketch** — one short paragraph, prose only. No code, no diffs.
- **Workflow fit** — whether the work suits `no` (model-directed implementation
  and review without lifecycle records), `to` (end-to-end development with a
  resumable plan) or `onto` (formal design or assurance needs), with the deciding facts named. The
  coordinator checks installed options and owns selection.
- **Questions:** — unresolved items the coordinator must answer or ask the
  user; empty when nothing blocks.
