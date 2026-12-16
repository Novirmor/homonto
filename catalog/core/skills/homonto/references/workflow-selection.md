# Choose a workflow for new work

This selection applies to implementation work. Standalone expert analysis,
design and review can finish at their requested deliverable without an engine,
Git repository or lifecycle task. Consult the installed expert inventory first
when domain reasoning is needed; expert selection does not select an engine.

Before creating a task, inspect the request and any recorded workspace task.
Resume a matching task in its recorded engine; ignore other installed engines
after selection. Only inspect a native inventory when selecting or resuming
that lifecycle engine. No never invokes onto/to. Do not ask
again on resume, after compaction, at a phase boundary, or on automatic preset
escalation. Several plausible matches require an identity decision first.

For genuinely new work, an explicit user choice of `no`, `to`, `onto light`, or
full `onto` (including `/to`, `/onto-light`, and `/onto-open`) selects that path.
`/onto` selects the onto family, not its preset: if the user has not chosen light
or full, ask between them.
An existing change or a binding repository policy may constrain the choice;
never silently replace an explicit choice with a different workflow. Explain
an incompatible choice and ask for a compliant path or a scope decision.

If the user has not chosen a path for new work, ask **once before task creation**
(including no work and `to new` or `onto new`) using the native question tool (OpenCode's built-in `question` tool, Claude Code's `AskUserQuestion`, Antigravity's `ask_question`). Offer the viable choices with a short task-specific recommendation
and plain-language reasons:

- **`no`** — implement and review using session evidence when no persistent
  development plan is wanted. Shared workspace bookkeeping still applies.
- **`to`** — develop a product end to end with a resumable plan per change,
  task review and recorded verification. Recommend it for a side project or
  ongoing feature development when a plan and Git history are enough.
- **`onto light`** — keep an evidence-gated handoff for an eligible change
  within an existing contract, without a separate design phase. It uses
  configured final skepticism. Apply the eligibility table below.
- **Full `onto`** — use formal design, specification changes where applicable,
  and evidence gates when the assignment, risk or project policy calls for them.

Recommend the record the user needs to keep. For example, a new feature across
the UI and backend can fit `to` even though it rules out `onto light`. Use
reviewable outcomes and an end-to-end check. A requirement for audited scenario
evidence changes the recommendation to full `onto`. For sensitive or unresolved
risk, recommend full `onto` and explain the risk. An explicit choice still
requires all applicable safeguards and project obligations.

Recommend based on the inspected scope and risk, not the shortest path by
default. Small work may fit either `to` or `onto light`. Show both where viable
and explain the evidence difference. Exclude unavailable or invalid options from the actual choice and name
why (missing framework, binding repository policy, or preset limit). Do not
install an absent framework or waive gates as a side effect of the answer. If
the selected preset later exceeds its limits, follow its normal upgrade to
full onto without another selection prompt. Engine selection is one-way for
this task: do not promote/demote into another engine. If new obligations cannot
be met in the selected engine, report the conflict and ask for a scope decision.

This is a new-change routing decision, not permission to publish, skip
verification, abandon an existing change, or repeatedly approve phases.
After the answer, load the selected dispatcher and continue normally.

## Eligibility and escalation

This table owns preset eligibility at selection and during execution. Phase
skills use it rather than introducing additional thresholds.

| Path | Fits when | Escalate to full onto when |
|---|---|---|
| `onto light` | A bounded bug fix reproduced by a failing test, or a non-bug edit, within one module and an existing contract | Cross-module coordination, architecture/schema/dependency changes, a new public API/capability or changed requirement, a security-sensitive surface, or unresolved scope or risk |
| Full `onto` | The user requests its record, or design/evidence obligations require it | Already the full path; never downgrade it automatically |
| `to` | Full development with a resumable plan, where onto's formal gates are not required | Ask about incompatible obligations; keep this task's selected engine |
| `no` | Implementation and review without lifecycle records | Ask about incompatible scope; keep this task's selected engine |

The following limits apply only to `onto light`. They never cap a `to` project,
its feature count or the number of tasks in a plan.

Inspect the entire diff, including tests. Size prompts reassessment, not automatic
escalation: above five files or 200 added plus deleted lines, excluding tests and
workflow bookkeeping, justify the bounded scope in `verification.md` using the
`scope_id` from `onto scale --json`. Test count alone never forces escalation.
If the change cannot be shown to fit light, use full. A configuration key addition/removal is assessed
by its behavior and compatibility impact: a new public contract or migration
requires full onto; a private implementation detail need not. A small change
touching a security-sensitive surface (secret resolution, remote fetch/verify,
file deletion/pruning, permission/ownership) needs full-scale verification, so it
is not light: offer full at selection, and escalate a light change that reaches one.

Assess actual dispatch capability before creation using
[execution policy](execution.md). Missing optional dispatch does not make a path
unavailable; a repository-required independent review remains a prerequisite.
Informational questions about workflows or code do not authorize creating a change.
