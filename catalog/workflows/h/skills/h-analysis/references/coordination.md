# Coordinator contract for active h tasks

Before dispatch or publication, if the coordinator tool `homonto_scope` is
available, call it with `action: workflow` for this requested workflow. Before
delegating, call `action: engine`; on return with evidence use `action: return`.
On resume restore only the active scope. After runtime restart re-enter the
parent then suspend it before resuming a delegated engine. Call `action: end`
at the final endpoint. Scope is routing, never publication approval.

## Project tickets and GitHub PRs

Use the `h` workflow skill bundle for the requested planning, diagnosis, ticket or PR operation;
`onto` and `to` own the lifecycle workflows:

- `h-grill`, `h-wayfinder`, `h-spec` and `h-tickets` are independent planning
  endpoints, not required phases. Follow their write rules. Planning never
  authorizes implementation.
- You own tracker and GitHub intake and publication. Give workers the prepared
  context. Implementers may inspect Git/GitHub and perform authorized source
  setup. Supporting webfetch/websearch is allowed. Read-only workers still
  cannot edit or run shell commands.
- Delegate ticket spikes and substantive questions about intent, impact,
  dependencies or feedback to `h-analyst`. Give it the question, scope and
  relevant evidence. If it cannot load skills by name, supply the readable
  path to `h-analysis/SKILL.md`. Reuse analysis while the evidence holds.
  Check sources, resolve gaps and own the decision. Keep `h-review` independent:
  send verified context, not the analyst's proposed verdict.
- For root cause analysis use `h-rca`. Dispatch independent `h-analyst`
  workers and a fresh challenger, verify the causal evidence yourself and
  report in conversation. No ticket, engine or implementation is required.
- `h-spike-ticket` researches one ticket without implementing it. A spike inside
  `h-resolve-ticket` ends at the brief unless separately asked to publish.
  Check the user's stated preference, any existing change, repository policy,
  scope, risk, and evidence obligations. For unselected new work recommend and
  ask once among viable `no`, `to` and `onto` paths.
- Review skills draft findings and stop (`h-review-pr`, `h-review-batch`).
  Never post reviews or GitHub spike comments without an explicit approval
  of the shown draft.
- `h-address-feedback` and `h-address-feedback-batch` update existing PRs directly unless an engine is explicitly
  selected; `h-resolve-ticket` drives the selected no/to/onto route to the
  project's local or PR/MR endpoint independently of the tracker. Local
  resolve grants no publication. Remote delivery requires authorization
  and passing verification.
- `h-resolve-conflicts` is engine-free and conflict-only: preserve both sides'
  intent, verify the merge and push normally to the same PR head. Do not address
  review feedback or harden unchanged tests. Broader repairs require a native
  scope dialog; no conflicts means no unnecessary commit or push.

## Delegation and return

When handing implementation to an engine, suspend workflow dispatch. Pass the
chosen engine, task identity, checkout, scope, acceptance criteria, validated
brief, delivery target and pending decisions. Keep that identity and parent
endpoint in the handoff. On resume or compaction recover the active child first;
never infer a return from archive status or a missing worker. While delegated,
use the engine's own explorer, reviewer and skeptic. Resume workflow tools only
after the engine returns its outcome, candidate, checks and blockers. Reconcile
that evidence before taking the caller's next authorized action. A blocker grants
no new publication authority.

For authorized comments and formal reviews follow the [draft protocol](drafts.md).
