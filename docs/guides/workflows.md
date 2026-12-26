# Choose an engine

An engine is the method your agents follow to change code. homonto ships
three. All of them implement, check and review the change. They differ in how
much they write down.

| | [`no`](no-workflow.md) | [`to`](to-workflow.md) | [`onto`](onto-workflow.md) |
|---|---|---|---|
| **Choose it when** | You'll finish in this session | You want a plan you can resume | Someone else must be able to audit the change |
| **You start with** | `/no` | `/to` | `/onto` |
| **Phases** | None | plan → do → done | open → design → build → verify → close |
| **What stays in the repository** | The commits | One `plan.md` per change | Proposal, design, specs, tasks, verification and integration receipt |
| **Final skeptic passes by default** | None | One | Two |
| **Extra binary** | None | `to` | `onto` |

If you're unsure, start with `to`. It suits everyday development, and you can
[promote a change to `onto`](compare-engines.md#3-move-the-task-to-onto) later
without losing the plan.

## Which engine fits this change?

Take a notes app:

| Request | Engine | Why |
|---|---|---|
| Fix a typo in the help text. | `no` | Nobody needs a plan for it next week. |
| Add search across the API and the UI. | `to` | The work spans sessions and needs a plan and checks. |
| Fix a sorting bug and hand over regression evidence. | `onto` | The recipient needs recorded scenarios and results. |
| Change who can read shared notes. | `onto` | A permission change deserves close scrutiny, even as a one-line diff. |

Size alone doesn't decide it. Consider the risk and who will need the record.

## What if I'm not changing code?

You don't need an engine.

| You want to… | Use |
|---|---|
| Think through a design, write a spec or split it into tickets | [`/h-grill`, `/h-spec`, `/h-tickets`](h-workflow.md#planning) |
| Find out why something failed | [`/h-rca`](h-workflow.md#root-cause-analysis) |
| Review a pull request | [`/h-review-pr`](h-workflow.md#h-review-pr) |
| Get architecture, UI, database or security advice | [An expert](experts.md) |

Starting from a ticket? `/h-resolve-ticket` reads the ticket and then runs the
engine you choose.

## Installing more than one

You can install all three engines side by side. Each task uses one engine from
start to finish.

- Type `/no`, `/to` or `/onto` to choose the engine yourself.
- Describe new work without naming an engine, and the coordinator recommends
  one and asks you once.
- Resume a task, and it continues with the engine it started with.

To move an active change between engines, run
[`to promote`](to-reference.md#to-promote) or
[`onto demote`](onto-reference.md#onto-demote-change---as-name---yes)
yourself. Neither works on a change with registered worktrees.

## Next steps

- Install one: [`no`](no-workflow.md#install), [`to`](to-workflow.md#install)
  or [`onto`](onto-workflow.md#install).
- [Try `to` and `onto` in a terminal](compare-engines.md), without a model.
- Read [how engines run a task](engine-rules.md): who does what, when the
  coordinator asks you, and what happens after a review finding.
