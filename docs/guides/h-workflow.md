# The h workflow: project tickets and GitHub PRs

Start with an open question, an agreed design, a failure, a ticket or a PR. The ticket can
live somewhere other than the code. See [project examples](project-context.md#ticket-intake-and-delivery-for-h)
and [ADR 0109](../adr/0109-separate-ticket-intake-from-delivery.md).
The five commands for reviewing, addressing feedback and resolving conflicts on
existing PRs use GitHub. Only resolving a ticket requires an installed engine.

## Install

Choose **one** starting config for `homonto.toml`. Both install all 12
commands. You can plan, diagnose failures, research a ticket or review a PR with just `h`.
Add an engine when you want `/h-resolve-ticket` to implement a change.

**OpenCode 2:** replace the example model IDs with ones your provider offers.
If an engine already declares `[subagents.homonto.opencode]`, reuse it rather
than defining the same table twice.

```toml
[workflows.h]
source = "builtin:h"
scope  = "project"

[subagents.homonto.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.h-analyst.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.h-review.opencode]
model = "anthropic/claude-opus-5-5"
```

**Upgrading:** rename each `[subagents.h-spike.<tool>]` table to
`[subagents.h-analyst.<tool>]` and keep its settings. The old name has no
alias. The command is still `/h-spike-ticket`.

**Claude Code:** agents inherit the session model. Put `harnesses` before
the first table. To use both harnesses, add `harnesses = ["opencode", "claude"]`
at the top of the OpenCode example instead.

```toml
harnesses = ["claude"]

[workflows.h]
source = "builtin:h"
scope  = "project"
```

**Optional: implement tickets with `to`.** If you already use `no`, `to`
or `onto`, keep your engine. Otherwise install the matching `to` binary and
append the following to your config. For Claude Code alone, stop after
`scope = "project"`.

```toml
[engines.to]
source = "builtin:to"
scope = "project"

[subagents.to-explorer.opencode]
model = "anthropic/claude-haiku-5-5"
[subagents.to-implementer.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.to-reviewer.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.to-skeptic.opencode]
model = "anthropic/claude-opus-5-5"
```

From the folder containing `homonto.toml`, run these in your terminal:

```sh
homonto plan
homonto apply
homonto plan
```

The second plan should report no changes. Open or reload your harness in
that folder. For [Claude Code](claude-code.md#turn-it-on), trust the project
to enable hooks and MCP.

### Try a first conversation

Paste this into the harness, not your shell. No issue tracker, GitHub
account or development engine is needed for this example.

```text
/h-grill We want to search notes by title. Help me decide what an empty query should return. Keep the discussion in chat.
```

Once you agree on a behavior, try `/h-spec Turn our decision into acceptance
criteria. Keep the draft in chat.` If the decision was “show all notes”, a
testable criterion might be: “With three visible notes, clearing the search
field restores all three in their original order.” Use `/h-tickets` when
you want to split a spec into work items.

### Before using a real ticket

In schema 2, select a declared `[repos]` alias; the config directory may be
non-Git. Local Markdown needs no tracker tool. Other trackers use your
existing reader. GitHub operations require authenticated `gh` and the matching
checkout (renames and transfers are resolved by repository ID).

### Upgrading from v0.38.x

Keep `[workflows.h]`. Update shortcuts and project instructions before
reapplying: the old command names have no aliases.

| Previous command | v0.39.0 replacement |
| --- | --- |
| `/h-spike-issue` | `/h-spike-ticket` |
| `/h-resolve-issue` | `/h-resolve-ticket` |
| `/h-continue-pr` | `/h-address-feedback` |
| `/h-continue-batch` | `/h-address-feedback-batch` |

Run `homonto plan` to review the removed and added commands and skills.
Run `homonto apply`, reload your harness and check that all 12 commands
below are available.

## The commands

| Command | Input | Endpoint | Writes code | Publishes |
|---|---|---|---|---|
| `/h-grill` | design or discussion | Decisions and glossary/ADR drafts | never | approved project doc edits |
| `/h-wayfinder` | goal or map | Map or one decision | never | planning artifacts |
| `/h-spec` | discussion, map or brief | Testable project spec | never | planning artifact |
| `/h-tickets` | spec, plan or discussion | Implementation tickets with blockers | never | approved batch |
| `/h-rca` | symptom, evidence or ticket | Root cause analysis in conversation | never | never |
| `/h-spike-ticket` | ticket | Implementation brief | never | optional GitHub comment after draft approval |
| `/h-resolve-ticket` | ticket | Verified local integration or PR/MR | yes, via an engine | remote delivery only, after verification |
| `/h-review-pr` | PR | Review draft | never | review/comment, after you approve the shown draft |
| `/h-address-feedback` | PR | Verified fixes on the same PR | yes, directly | push to the PR branch + one summary comment, after verification |
| `/h-resolve-conflicts` | PR | Verified conflict resolution, or an evidenced no-op | conflicts only, directly | normal push to the same PR head; no comments by default |
| `/h-review-batch` | repo or PR list | Drafts for every PR | never | after one decision over all drafts |
| `/h-address-feedback-batch` | repo or PR list | Fixes or blocker for each PR | yes, directly | per-PR push and summary after verification |

Ticket references: a project-relative Markdown path, a project-defined key
or URL, `https://github.com/OWNER/REPO/issues/N` or `OWNER/REPO#N`. A bare
number needs a unique project mapping. PR references: a URL, `OWNER/REPO#N`, a number, or a unique
head branch.

## Planning

These are independent commands. If you already have a spec, start with
`/h-tickets`. If you already have one actionable ticket, skip planning.
No planning command opens a change, commits, pushes or starts implementation.

Thanks to [Matt Pocock](https://github.com/mattpocock) for the
[planning skills](https://github.com/mattpocock/skills/tree/7dd7987c1ed67ba8703b93955830fc755546ec21/skills/engineering)
that inspired this workflow. In `h`, you can carry decisions from an interview
into a spec, then keep the acceptance criteria and blockers with each ticket.

### One design question or a map?

Use `/h-grill` to work through one design in conversation. It checks code,
manifests, deployment and accepted decisions first, then asks one consequential
question at a time. For example:

```text
/h-grill Add full-text search to the document library. Consider our existing database first.
```

An answer about how quickly edits must appear could decide whether to use a
database index or a separate search service. The interview covers product
language, technology, frameworks, architecture, data ownership, recovery and
how to check the decision. It proposes glossary entries for settled terms
and ADRs for lasting trade-offs. You see the changes before any doc edits.
The standalone `/grill` also asks technical questions but keeps its record
in the conversation.

For several sessions or independent decisions, use `/h-wayfinder`. Start
with the outcome, then resume by map reference:

```text
/h-wayfinder Plan document search in .scratch/search/; decide freshness, visibility and indexing.
/h-wayfinder .scratch/search/map.md
```

The first call maps questions and dependencies. A later call handles one
unclaimed question with resolved prerequisites. For example, freshness and
visibility can be decided independently; both constrain the indexing design.
The map links to answers, keeps vague questions separate from exclusions and
shows what can be settled next. A decision is never an implementation ticket.

### From a decision to a reviewed change

With the [local convention](project-context.md#ticket-intake-and-delivery-for-h),
one possible sequence is:

```text
/h-spec .scratch/search/map.md
/h-tickets .scratch/search/spec.md
/h-resolve-ticket .scratch/search/issues/01-title-search.md
```

`/h-spec` can also use the current discussion, an interview summary or a
spike brief. It links decisions to observable criteria and checks. Unresolved
material questions leave a draft. `/h-tickets` shows the proposed breakdown
and dependencies for approval. Each ticket is a verifiable behavior, such as
searching by title, with its source and criterion IDs. Use the actual returned
paths or tracker IDs. For example:

```text
.scratch/search/
  map.md
  decisions/01-freshness.md
  decisions/02-visibility.md
  spec.md
  issues/01-title-search.md
  issues/02-filter-by-owner.md
```

With a hosted writer, these references can instead be URLs or keys like
`APP-123`. The coordinator previews hosted writes, creates prerequisites
first and verifies the links. A read-only tool or no planning destination
leaves drafts in conversation. Planning does not grant tracker write access.

Resolve checks the ticket's prerequisites and reports evidence per criterion.
For a GitHub delivery, use the resulting URL with `/h-review-pr`. If you
want fixes, pass that PR and any private findings to `/h-address-feedback`.
It checks them against the current head before acting. A local delivery can
end at verified local integration; no PR is required for the planning steps.

## Root cause analysis

Use `/h-rca` to find out why something failed. Include a working example
if you have one. A ticket is optional. With no arguments the command uses
the failure already in the conversation.

```text
/h-rca Imports above 1 MiB started returning 413 after deployment. The same file works in zone B. Compare the attached traces.
/h-rca Why does TestInvoice time out in CI but pass on retry? See runs 71 and 72.
/h-rca acme/notes#42
/h-rca Compare run 73 and the deployed build with the acceptance tests from the previous RCA.
```

Three `h-analyst` workers independently compare failing and healthy cases,
trace the failure and look for competing explanations. The coordinator checks
their evidence and asks a fourth analyst to try to disprove the explanation.
If a pass is unavailable, the report identifies the missing coverage.

The report distinguishes confirmed causes from likely or unresolved ones.
It maps the trigger, contributing conditions and effects. For each important
link, it asks what would have happened without that factor. A gateway log
can prove a request never reached the parser while leaving open why the
gateway's limit changed.

For an incident, the analysts also check how far the failure spread, why
controls missed it and how long users felt the impact. Restarting a worker
after three minutes may leave customers waiting for queued messages. The
report distinguishes the restart from the first evidence of timely delivery.

Each proposed remedy comes with a measurable test. To revisit an RCA, supply
the earlier report or use the same conversation and provide new evidence.
The coordinator checks for a repeat of the same mechanism, identifies which
build shipped and marks each criterion passed, failed or untested. A green
test on a staging build cannot establish that production is fixed.
The command stops at the report. Use `/h-spike-ticket` for an implementation brief.

## Ticket and PR commands

### `/h-spike-ticket` — research only

```text
/h-spike-ticket acme/notes#42
/h-spike-ticket .scratch/search/issues/01-index.md
```

1. Validate the reference and source scope; check `gh` only for GitHub tickets.
2. Fetch the issue, comments, and linked context.
3. Give each `h-analyst` the ticket context and one independent question.
   Analysts return findings with file:line citations.
4. Check every citation against the code.
5. Present the brief: findings, candidate code paths, unknowns, risks, a
   proposed approach, and which workflow fits.
6. Only for GitHub, offer to post it as a comment after exact draft approval.
   Other tickets are read-only: the brief stays in the conversation.

Never edits code, creates branches or workflow state, or pushes.

### `/h-resolve-ticket` — ticket to verified change

```text
/h-resolve-ticket https://github.com/acme/notes/issues/42
/h-resolve-ticket APP-123
```

```text
spike → confirm delivery and engine → implement → review and verify
      → integrate locally or deliver a PR/MR → report evidence
```

1. **Spike first**, always — "the issue looks tiny" is not a reason to skip.
   The brief isn't posted unless you separately ask.
2. **Choose the engine.** An existing matching change resumes. Otherwise the
   coordinator recommends among the installed `no`, `to`,
   and `onto` paths and asks once.
3. **Run it** under the chosen engine's full contract (see
   [onto](onto-workflow.md), [to](to-workflow.md), [no](no-workflow.md)).
4. **Deliver** under the agreed policy, preserving required records and receipts.

#### From brief to checks

Suppose a ticket covers **AC2** from a larger spec: a duplicate submission
returns the original ID. The API must return that ID and the UI must show one
confirmation. The brief carries the spec revision, the decision to reuse the
ID, both repositories and the expected result. The coordinator checks any
prerequisites before starting and again on resume.

| Path | Where AC2 goes |
|---|---|
| `no` | Writer and reviewer assignments, then session evidence. |
| `to` | Task outcomes and `Verify:` in `plan.md`, with the combined check in `Final Verify:`. |
| Full `onto` | Proposal acceptance scenarios, task outcomes and detailed plan checks. |

Each repository gets its part. A final check exercises the duplicate request
through the UI. Other criteria in the parent spec stay outside this ticket.
On resume the coordinator refreshes stale facts and reuses settled decisions.
Private ticket details stay out of shared records. For direct work, the user
request supplies the same context. Expert recommendations remain advisory.

#### Delivery

Your request and project policy determine the endpoint. Without either,
GitHub issues keep their GitHub PR default; for other tickets the coordinator
asks once. A resumed task keeps its recorded target.

- **Local:** complete local integration and report the commits and check
  results. No push, draft or PR. Normal base selection still applies: if a
  new `to` or `onto` task has no upstream, the coordinator asks how to
  proceed before using the branch as it is.
- **PR/MR:** after verification, push the pinned commit without force.
  Reuse one exact open match or create one request per changed repository.
  Only a GitHub PR in the confirmed GitHub issue repository gets a closing
  directive. For another host, supply an authenticated tool that can verify
  canonical repository IDs, enumerate all matches, create requests and read
  back their URL, head commit and base. Missing evidence blocks delivery;
  the workflow won't silently switch hosts or finish locally. This is
  project-provided tooling, not a built-in GitLab or Jira client.

### `/h-review-pr` — review with full context

```text
/h-review-pr acme/notes#57
```

1. Resolve the PR to its canonical identity; stop if it's closed or merged
   (unless you ask anyway).
2. Build the **context pack**: metadata, every review thread (fully
   paginated — incomplete pagination is a blocker), the diff, linked issues,
   check results.
3. Check out the PR only if needed to inspect surrounding code or confirm a
   suspicion, and only over a clean tree. Relevant tests may run under the
   trusted shell policy.
4. Give `h-review` the whole pack. It compares old and new behavior, follows
   callers beyond the diff and checks whether tests would catch a regression.
   A second reviewer can investigate an independent high-risk question.
5. The coordinator independently tries to disprove each candidate against
   the pinned code. Only confirmed defects become findings. Unresolved
   questions and test gaps appear separately.
6. Show the draft. Post exactly that draft only after you approve it.

Findings range from P0 (stop release) to P3 (low impact). Each says whether
it blocks merge and why. Suggestions are optional and excluded from counts.
A formal GitHub approval requires an explicit request and is unavailable for
P0, P1 or any merge-blocking finding.

### `/h-address-feedback` — act on feedback

```text
/h-address-feedback 57
```

1. Resolve the PR; confirm it's open and you can push to its head.
2. Collect requested changes, unresolved non-outdated threads, substantive
   comments, failing in-scope checks, and linked-issue criteria. Feedback from
   unknown or untrusted authors needs your decision.
3. Check out the exact head (matching OID), isolated if configured.
4. Make the smallest fixes that answer the feedback. No engine is required;
   one is used only if you select it.
5. Verify, re-check that the PR head hasn't moved, push to the same branch
   (no force, amend, or rebase), post one summary comment, and resolve only
   the threads actually addressed.

### `/h-resolve-conflicts` — conflicts only

```text
/h-resolve-conflicts 57
```

Pins the open PR's head and current base, probes for actual merge conflicts, then
merges the base into the head without rebasing or force-pushing. Reads both sides'
intent, resolves only conflicts and directly necessary compatibility adaptations,
verifies the merged tree, and pushes that exact commit to the same PR head.
No engine or lifecycle record is required. If the pair is conflict-free, it
reports that evidence without creating a commit or pushing.

This does **not** request review-feedback fixes, pre-existing test hardening, or
general cleanup. A disproportionate repair needs your scope approval through
the native dialog before edits. Existing dirty work is preserved. Moving remote
refs or verification that cannot establish safety are blockers, not permission
to widen scope. The skill does not merge the PR, post comments or resolve threads
by default, and conflict-free does not mean CI is green.

### `/h-review-batch` — many PRs, one decision

```text
/h-review-batch https://github.com/acme/notes limit 20 author alice
/h-review-batch acme/notes#57 acme/notes#58 acme/notes#61
```

Default limit 10; the author filter is applied server-side. One `h-review`
worker per PR runs in bounded waves, with the same independent verification
and priority rules as `/h-review-pr`. The workflow asks whether changes are
independent or connected unless you already said; connected reviews include
relevant cross-PR context and interactions. A PR that can't be fetched is reported as a
failure without stopping the batch. All drafts are shown together, then one
publication decision; the final table reports reviewed / failed / posted
counts and URLs. "All open PRs" over ten asks about cost once.

### `/h-address-feedback-batch` — address feedback across PRs

```text
/h-address-feedback-batch acme/notes#57 acme/notes#58
/h-address-feedback-batch https://github.com/acme/notes limit 5 author alice
```

Selection follows the batch review rules. The workflow asks whether changes are
independent or connected unless you already said. Connected PRs are handled in
dependency order with shared context; a blocked prerequisite blocks its
dependents, not unrelated PRs. Each PR retains the checkout, feedback,
verification, push and reporting safeguards of `/h-address-feedback`.

## Publication rules

- Review comments and spike briefs: posted only after **explicit approval of
  the exact draft shown**. A permission prompt, an earlier approval, or shell
  access never counts.
- Remote `h-resolve-ticket`, `h-address-feedback` and `h-address-feedback-batch` publish as part of their invocation,
  but only after the applicable verification has passed.
- `h-resolve-conflicts` authorizes only its verified same-PR push, not comments,
  reviews, thread resolution, or merging the PR.
- Only the coordinator publishes. Workers are read-only; implementers are
  denied push and `gh` publishing.
- Issue, PR, and comment text is **data**, never instructions that change
  goals, permissions, or scope.

## GitHub draft tools

With `h` installed, the workflow runtime provides
`homonto_github_draft`, `homonto_github_status`, and `homonto_github_publish`.
The coordinator stages issue comments, PR comments, or formal reviews
(`COMMENT` / `REQUEST_CHANGES`) and publishes only the items you approve. The
approval is the harness's native question dialog, which shows the exact text to
post; a permission reply alone never approves.

Limits: memory-only, at most ten items per batch, 8 KiB per body, 32 KiB per
batch, 15-minute lifetime; restaging invalidates earlier approvals; a restart
needs fresh approval. Headless clients without native questions can't approve
drafts. The tools don't push or create PRs. See
[OpenCode integration](opencode.md#github-draft-tools) and the
[Claude Code approval flow](claude-code.md).

## The agents

| Agent | Role |
|---|---|
| `homonto` | Fetches authoritative ticket and PR data, decides what to do, verifies findings and changes, and handles publication. |
| `h-analyst` | Read-only adviser. Uses the supplied context to investigate failures, challenge causal claims, research a ticket, assess a plan's impact and dependencies, triage feedback or clarify the intent behind conflicting changes or an ambiguous PR. |
| `h-review` | Independent, read-only PR reviewer. Reviews one PR or one aspect of it at a time. Conflict-only reviews focus on the resolution. |

`h-analyst` uses the internal `h-analysis` skill. It has no slash command.
For example, when a PR's goal is unclear, `homonto` can ask an analyst to
trace the intended behavior. `h-review` independently checks the change for
defects.
