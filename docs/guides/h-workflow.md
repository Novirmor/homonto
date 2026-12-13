# The h workflow: project tickets and GitHub PRs

Research a ticket, implement it locally or deliver a PR/MR. The ticket can
live somewhere other than the code. See [project examples](project-context.md#ticket-intake-and-delivery-for-h)
and [ADR 0109](../adr/0109-separate-ticket-intake-from-delivery.md).
The five commands for reviewing, continuing and resolving conflicts on
existing PRs use GitHub. Only resolving a ticket requires an installed engine.

## Install

```toml
[workflows.h]
source = "builtin:h"
scope  = "project"

[subagents.homonto.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.h-spike.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.h-review.opencode]
model = "anthropic/claude-opus-5-5"

# Needed for /h-resolve-issue — at least one engine:
[engines.to]
source = "builtin:to"
scope  = "project"
# … plus its agents' model blocks
```

In schema 2, select a declared `[repos]` alias; the config directory may be
non-Git. Local Markdown needs no tracker tool. Other trackers use your
existing reader. GitHub operations require authenticated `gh` and the matching
checkout (renames and transfers are resolved by repository ID).

## The commands

| Command | Input | Endpoint | Writes code | Publishes |
|---|---|---|---|---|
| `/h-spike-issue` | ticket | Implementation brief | never | optional GitHub comment after draft approval |
| `/h-resolve-issue` | ticket | Verified local integration or PR/MR | yes, via an engine | remote delivery only, after verification |
| `/h-review-pr` | PR | Review draft | never | review/comment, after you approve the shown draft |
| `/h-continue-pr` | PR | Verified fixes on the same PR | yes, directly | push to the PR branch + one summary comment, after verification |
| `/h-resolve-conflicts` | PR | Verified conflict resolution, or an evidenced no-op | conflicts only, directly | normal push to the same PR head; no comments by default |
| `/h-review-batch` | repo or PR list | Drafts for every PR | never | after one decision over all drafts |
| `/h-continue-batch` | repo or PR list | Continuation or blocker for every PR | yes, directly | per-PR push and summary after verification |

Ticket references: a project-relative Markdown path, a project-defined key
or URL, `https://github.com/OWNER/REPO/issues/N` or `OWNER/REPO#N`. A bare
number needs a unique project mapping. PR references: a URL, `OWNER/REPO#N`, a number, or a unique
head branch.

### `/h-spike-issue` — research only

```text
/h-spike-issue acme/notes#42
/h-spike-issue .scratch/search/issues/01-index.md
```

1. Validate the reference and source scope; check `gh` only for GitHub tickets.
2. Fetch the issue, comments, and linked context.
3. Dispatch `h-spike` workers — one per independent question — with the issue
   packet. They are read-only and return findings with file:line citations.
4. Check every citation against the code.
5. Present the brief: findings, candidate code paths, unknowns, risks, a
   proposed approach, and which workflow fits.
6. Only for GitHub, offer to post it as a comment after exact draft approval.
   Other tickets are read-only: the brief stays in the conversation.

Never edits code, creates branches or workflow state, or pushes.

### `/h-resolve-issue` — ticket to verified change

```text
/h-resolve-issue https://github.com/acme/notes/issues/42
/h-resolve-issue APP-123
```

```text
spike → confirm delivery and engine → implement → review and verify
      → integrate locally or deliver a PR/MR → report evidence
```

1. **Spike first**, always — "the issue looks tiny" is not a reason to skip.
   The brief isn't posted unless you separately ask.
2. **Choose the engine.** An existing matching change resumes. Otherwise the
   coordinator recommends among the installed `no`, `to`, `onto light`,
   and full `onto` paths and asks once.
3. **Run it** under the chosen engine's full contract (see
   [onto](onto-workflow.md), [to](to-workflow.md), [no](no-workflow.md)).
4. **Deliver** under the agreed policy, preserving required records and receipts.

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
4. Dispatch `h-review` with the whole pack and a lens.
5. Validate each finding against the code; drop unsupported ones.
6. Show the draft (findings ranked by severity, verification run, residual
   risk). Post exactly that draft only after you approve it.

### `/h-continue-pr` — act on feedback

```text
/h-continue-pr 57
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
worker per PR runs in bounded waves. The workflow asks whether changes are
independent or connected unless you already said; connected reviews include
relevant cross-PR context and interactions. A PR that can't be fetched is reported as a
failure without stopping the batch. All drafts are shown together, then one
publication decision; the final table reports reviewed / failed / posted
counts and URLs. "All open PRs" over ten asks about cost once.

### `/h-continue-batch` — address feedback across PRs

```text
/h-continue-batch acme/notes#57 acme/notes#58
/h-continue-batch https://github.com/acme/notes limit 5 author alice
```

Selection follows the batch review rules. The workflow asks whether changes are
independent or connected unless you already said. Connected PRs are handled in
dependency order with shared context; a blocked prerequisite blocks its
dependents, not unrelated PRs. Each PR retains the checkout, feedback,
verification, push and reporting safeguards of `/h-continue-pr`.

## Publication rules

- Review comments and spike briefs: posted only after **explicit approval of
  the exact draft shown**. A permission prompt, an earlier approval, or shell
  access never counts.
- Remote `h-resolve-issue`, `h-continue-pr` and `h-continue-batch` publish as part of their invocation,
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
(`COMMENT` / `REQUEST_CHANGES`), shows the exact preview, and publishes only
items you approve through the harness's native question dialog — a permission
reply alone never approves.

Limits: memory-only, at most ten items per batch, 8 KiB per body, 32 KiB per
batch, 15-minute lifetime; restaging invalidates earlier approvals; a restart
needs fresh approval. Headless clients without native questions can't approve
drafts. The tools don't push or create PRs. See
[OpenCode integration](opencode.md#github-draft-tools) and the
[Claude Code approval flow](claude-code.md).

## The agents

| Agent | Role |
|---|---|
| `homonto` | Fetches ticket and PR context, dispatches workers, validates their output, owns every publication. |
| `h-spike` | Read-only issue or conflict-intent research from a supplied packet; one per question. |
| `h-review` | Read-only PR review from a supplied context pack; conflict-only work uses a bounded resolution packet. One per PR or lens. |
