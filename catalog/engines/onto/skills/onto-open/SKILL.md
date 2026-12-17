---
name: onto-open
description: onto phase 1 — open a change. Use when starting a new change or when the dispatcher routes here (phase open) — clarifies requirements, checks for scope splits, and creates the change workspace with a proposal (the task list is derived later, in design).
---

# onto-open — Phase 1: Open

Turn an idea, feature request, or problem statement into a change workspace
with an unambiguous proposal. Nothing is designed and nothing is built here.
Apply the shared [autonomous workflow policy](../homonto/references/autonomy.md),
including workspace roots and dirty-work decisions, even on direct entry.
Follow the [delivery loop](../onto/references/delivery.md): capture the endpoint
and supported scope, and validate delivery targets before freezing source bases.
Ground the proposal now. Defer design and build instructions until their phases,
even while waiting for an explorer.

## Entry check

- No workspace exists yet for this work, **or** `onto state <name> --json`
  reports `phase: open` or a dispatcher-routed `derived_phase: open`, with
  `workflow: full`.
- `/onto` and `/onto-open` explicitly select onto. For unselected new
  work, return to the dispatcher for the shared workflow-selection decision.
- If the workspace has a `notes.md`, read it first — resume from its
  Pending items; never re-ask what Confirmed already answers.
- Any other state → route back through `/onto` (the dispatcher rederives the
  real phase). On a downward mismatch, repair open artifacts without changing
  the later recorded phase.

## Steps

### 1. Clarify

[Carry requirements forward](../homonto/references/execution.md#carry-requirements-forward).
Seed clarification with accepted decisions and boundaries. Cite the source
in the proposal where permitted and keep supplied criterion IDs in Acceptance
Scenarios. Leave proposed solutions open for design.

Before opening source or tests, give `onto-explorer` the unresolved question about
behavior ownership, callers or test coverage under [focused exploration](../homonto/references/execution.md#focused-exploration).
Spot-check the decisive claim, then carry the explorer's citations and the
check into Grounding for reuse in design. Attribute reads to the agent that
performed them.
Identify material gaps in goals, behavior, constraints, and acceptance criteria.
Resolve codebase facts by investigating; ask one focused question at a time only
when the remaining answer is user intent. Do not require a fixed number of Q&A
rounds or ask the user to confirm facts the repository settles. Ground every
claim about the existing codebase in
your configured code-intelligence provider's queries when available — the
preflight may have recorded a direct-file-reading fallback in `proposal.md`
`## Grounding`; grounding in real file reads is required either way, guesswork
never is.

When grounding spans more than one area of the codebase, split it into
targeted questions and dispatch an `onto-explorer` per question
**concurrently** — they are read-only, so there is no reason to serialize
them. Synthesize the returns yourself and record what was actually inspected in
`## Grounding`. A subagent cannot ask the user; resolve its technical questions
yourself before deciding that a user question is necessary.

The clarification must end in a summary covering:

- **Goals** — the problem actually being solved, expected outcome
- **Non-goals** — explicitly out of scope
- **Scope boundaries** — modules/users/platforms/data in and out
- **Key unknowns** — open assumptions, risks, dependencies
- **Draft acceptance scenarios** — core success path + important edge cases

Present the summary when it helps the user follow the work, then continue. Ask
for correction only if a material requirement remains unresolved; do not add a
second approval round after the underlying questions are answered.

### 2. Split preflight

If the request spans multiple independent capabilities, journeys, or
milestones — anything that could be designed, built, verified, and closed
independently — propose a split: per item, a name, goals, non-goals,
dependencies, and core scenarios.

If splitting changes delivery order, independently visible scope, or which
capability the user receives, ask whether to split, keep one change, or adjust
the boundary. If the candidates are only technical task decomposition, choose
the smallest cohesive changes yourself and continue.

### 3. Create the workspace

Initialize an authorized empty managed records root before any scaffold write.
Reuse the user's recorded isolation choice, or ask once before `onto new` under
the shared execution policy; immediately after creation allocate schema-2
bindings (or create the safe source branch), before any records/source commit.
Do not defer allocation to build: combined records commits advance frozen bases.

Derive a concise kebab-case name from the request and create
`<workflow-root>/changes/<name>/`; ask about the name only when two plausible names encode
different scope. Create each artifact from its canonical template:

- **Fresh work only:** create the workspace via the binary: `onto new <name>
  --workflow full`
  with `--dir "<configRoot>"` and one `--repo <declared-alias>` for each source
  repository in scope (schema 2 requires explicit aliases, not an implicit config repo).
  In schema 2, first [choose and pull the base](../homonto/references/workspace-policy.md#choose-and-pull-the-base)
  for each repo, then pass it as repeated `--base <alias>=<local-branch>`; for
  example `--base api=main --base web=develop` for different repo targets.
  Selecting `api=main` leaves a dirty feature
  checkout untouched; do not switch or clean it just to choose the base.
  (`onto new` creates `onto-state.yaml` carrying `change`, `workflow: full`,
  `phase: open`, `created`; and an empty `proposal.md`. It does **not** scaffold
  `tasks.md` — a full change's task list is derived from the confirmed design in
  onto-design, not written here). Then record the creation fields the same way:
  - Schema 2 creation freezes `repo_bases` from those selections. Check
    each with `onto set base-ref <name> <commit> --repo <alias> --dir "<configRoot>"`
    and `onto set base-branch <name> <branch> --repo <alias> --dir "<configRoot>"`.
    These validate immutable values, not retarget them. Worktree creation must
    match both the frozen commit and target; never use config/records HEAD as source.
  - Legacy combined state uses the scalar `onto set base-ref <name> <commit>`
    and `onto set base-branch <name> <branch>` setters. Resolve the commit and
    target branch in that source checkout before implementation, not from a
    managed records repository. Keep the diff anchor separate from the target.
  - `onto set deps <name> --dep <a> --dep <b>` for each `Depends-on:` entry
    (omit entirely when there are none).
- **Downward-mismatch recovery:** when the dispatcher routed an existing
  workspace here, do not run `onto new` and do not replace its state. Preserve
  its ID, anchors, dependencies, and existing artifacts; recreate only a
  missing `proposal.md` or `notes.md`, then refresh the proposal review token.
- `notes.md` — template: `references/notes.md`. Created NOW, seeded with
  the confirmed clarification summary. From this point, update it before
  ending **any** turn that produced new decisions — this is the
  compaction-recovery checkpoint.
- `proposal.md` — template: `references/proposal.md`; fill the skeleton `onto
  new` created. State the intended scope, non-goals, and acceptance scenarios;
  the concrete task list is **not** written here — it follows from the design.

Everything in the proposal must trace back to the confirmed clarification
summary — no invented scope.

Review the proposal against the request, clarification summary, and grounding.
Fix any mismatch, summarize the resulting scope, then record the review token;
the binary refuses to leave open without it:

```
onto set proposal-approved <name> "YYYY-MM-DD <one-line review summary>"
```

## Exit checklist

- [ ] Workspace exists with `onto-state.yaml`, `notes.md`, `proposal.md`,
      all template-conformant and consistent with the confirmed summary
      (no `tasks.md` yet — it is derived in design)
- [ ] `notes.md` Confirmed section reflects every settled decision
- [ ] `proposal.md` `## Grounding` is filled — the queries run, or the
      recorded fallback if the provider was unavailable/declined; never left
      blank (the close lint blocks a blank Grounding at archive)
- [ ] Every material intent question is resolved; any split decision that
      changed user-visible delivery is recorded
- [ ] `onto set proposal-approved <name> "<evidence>"` recorded — `onto
      advance` refuses to leave open without it
- [ ] If recorded phase is open, advanced open → design via `onto advance
      <name>` after review; on a downward mismatch, skipped advance and handed
      directly to `onto-design` so the unchanged later phase cannot route back
      into open
- [ ] Proposal and notes edited for clarity with `onto-no-slop`; no style receipt required
- [ ] **Record the workspace**: in managed mode, checkpoint manual Markdown
      before the state transition with `homonto workspace checkpoint --path changes/<name> --message "Record open phase"`;
      binary state mutations checkpoint automatically. Existing mode retains
      named `git add` and `git commit` in the records' Git owner, never a
      blanket commit of source or user dirt.
- [ ] Load `onto-design` and continue in the same invocation unless the user
      named open as the endpoint or asked to pause
