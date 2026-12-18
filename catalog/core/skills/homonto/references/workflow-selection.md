# Choose a workflow for new work

This selection applies to implementation work. Standalone expert analysis,
design and review can finish at their requested deliverable without an engine,
Git repository or lifecycle task. Consult the installed expert inventory first
when domain reasoning is needed; expert selection does not select an engine.

Before creating a task, inspect the request and any recorded workspace task.
Resume a matching task in its recorded engine; ignore other installed engines
after selection. Only inspect a native inventory when selecting or resuming
that lifecycle engine. No never invokes onto/to. Do not ask
again on resume, after compaction, or at a phase boundary. Several plausible
matches require an identity decision first.

For genuinely new work, an explicit user choice of `no`, `to`, or `onto`
(including `/to`, `/onto`, and `/onto-open`) selects that path.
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
- **Full `onto`** — use formal design, specification changes where applicable,
  and evidence gates when the assignment, risk or project policy calls for them.

Recommend the record the user needs to keep. For example, a new feature across
the UI and backend can fit `to`. Split larger changes into
reviewable outcomes and an end-to-end check. A requirement for audited scenario
evidence changes the recommendation to full `onto`. For sensitive or unresolved
risk, recommend full `onto` and explain the risk. An explicit choice still
requires all applicable safeguards and project obligations.

Recommend based on the inspected scope and risk, not the shortest path by
default. Exclude unavailable or invalid options from the actual choice and name
why (missing framework or binding repository policy). Do not install an absent
framework or waive gates as a side effect of the answer. Engine selection is one-way for
this task: do not promote/demote into another engine. If new obligations cannot
be met in the selected engine, report the conflict and ask for a scope decision.

This is a new-change routing decision, not permission to publish, skip
verification, abandon an existing change, or repeatedly approve phases.
After the answer, load the selected dispatcher and continue normally.

Assess actual dispatch capability before creation using
[execution policy](execution.md). Missing optional dispatch does not make a path
unavailable; a repository-required independent review remains a prerequisite.
Informational questions about workflows or code do not authorize creating a change.
