---
name: h-address-feedback-batch
description: Address feedback on multiple GitHub pull requests, including /h-address-feedback-batch.
---

# h-address-feedback-batch

For this invocation follow the [h coordinator contract](../h-analysis/references/coordination.md).

Address feedback using the `h-address-feedback` process for each selected PR,
with a batch-wide view of their relationships. The invocation authorizes the
same per-PR actions as `h-address-feedback` for the selected PRs, not force-pushes,
history rewrites, unverified changes, or changes outside their feedback scope.
Do not require an engine or create lifecycle records unless explicitly selected.
Follow the shared [workspace policy](../homonto/references/workspace-policy.md)
and [autonomy policy](../homonto/references/autonomy.md).

**Success endpoint:** every selected PR has a verified feedback outcome or
an explicit failure or blocker, with a final per-PR report. Continue in the
same invocation unless the user names an earlier endpoint or asks to pause.

## Selection

Use only steps 1–3 (parse, preflight, enumerate) from
[`h-review-batch`](../h-review-batch/SKILL.md), including pagination,
deduplication and batch-size consent. Resolve each canonical PR and verify its
source. Reuse valid authentication and confirmed source mappings within the
invocation. Report the selected scope. Selection needs PR identities and ref
metadata; build each complete feedback pack when its PR is ready to start.

If the user supplies `/h-review-batch` findings, match them by canonical
PR and reviewed refs, never by row position. Revalidate each on its current
head. A failed review is not evidence that a PR has no actionable feedback.

## Relationships

Before implementing, ask once whether the selected changes are independent or
connected unless the user already made that clear. For connected changes,
inspect base/head relationships and cross-PR context; a shared goal does not
prove a branch dependency. If a dependency could change fix order and remains
unclear, ask `h-analyst` to trace it using the affected feedback and pinned
diffs. Verify the evidence and ask the user about any remaining ordering gaps.

Independent PRs are ready after selection and the relationship decision.
For connected changes, establish a dependency order, consider shared intent and
interactions, and start each dependent only after its prerequisites finish
successfully. Collect the dependent's context on the then-current pinned refs.
Keep fixes on their own branches and within their own feedback scope. If a
prerequisite fails or the order is ambiguous, block affected dependents and report
why; unrelated PRs may proceed.

## Execute and report

Run [`h-address-feedback`](../h-address-feedback/SKILL.md) to completion for
each ready PR, using its trust, checkout, verification and publication steps.
Use bounded parallel read-only fetches where available, and start work on a
ready pack without waiting for other PRs' packs. The batch adds no review or
verification pass of its own. Use isolated workspaces or serialize writes;
never switch a shared checkout while another PR is being edited or verified.

Reuse each complete pinned pack within its PR while the evidence is current,
including as input to any targeted analysis. If refs move during collection,
rebuild that PR's pack once; if the rebuilt snapshot also moves, report a
blocker. Follow the context pack's bounded retry rules for transient fetches.
When a PR is waiting for a retry, required check or user decision, continue
other ready PRs where possible. Reconcile remote mutations before retrying.

Report progress as each PR finishes or is deferred, with its current stage and
any reason for waiting. In the final report give each PR URL, outcome, elapsed
time, pushed commit, verification, comment URL, remaining feedback or blocker,
and dependency impacts, as applicable. Do not claim an unrun check passed.
