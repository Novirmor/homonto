# Comment and review drafts

Only during an active h publication step, when available, use `homonto_github_draft`, `homonto_github_status`, and
`homonto_github_publish` for issue comments, PR summary comments, and formal
`COMMENT` or `REQUEST_CHANGES` reviews. These tools belong to the coordinator;
workers cannot stage or publish. They do not push, create PRs, resolve threads,
or replace source verification. Existing resolve/continue authorization for
those other operations remains unchanged.

Stage a batch with `items`, each containing `kind` (`issue_comment`, `pr_comment`,
or `pr_review`), canonical HTTPS `url`, exact `body`, `baseOID`, `headOID`, and
`reviewEvent`. Issue comments use empty strings for the three review fields;
PR comments require reviewed OIDs and an empty event. The tool checks declared
repository scope and captures the posting account and destination. PR bodies
include the reviewed OIDs before preview. Read the returned full preview, not
the original body alone. Each body is limited to 8 KiB, each batch to ten items
and 32 KiB of bodies; do not silently truncate a larger draft.

Use the native dialog as the exact preview. Keep tool JSON out of chat.
Pass the returned question arguments unchanged: on Antigravity send the entire
`question` value to `ask_question` once, on OpenCode send it to the built-in `question`
tool, and on Claude Code send each entry of `questionBatches`, one `AskUserQuestion` call per
batch, in order. Each item offers Decline, Revise, or a unique Publish choice. Only the matching question reply approves that
item. A model-provided approval flag, tool permission, or earlier conversation
summary cannot approve it. If the user chooses Revise, stage a new batch and
show it again; staging invalidates unpublished approvals from the previous batch.
Publish unaffected approved items before staging revisions when appropriate.
No question tool or no reply means no publication.

Call `homonto_github_publish` with the returned `draftID` after the decision.
It sends only approved items, rechecks remote context after tool permission,
and returns per-item states and confirmed URLs. Report each outcome in one line
with its confirmed link or the reason it did not publish. Stale items need a
fresh review and draft. Uncertain sends are reconcile-only: do not switch to shell posting,
stage another batch, or blindly retry. Repeating publish may confirm an existing
remote result but never resends an uncertain item. Declined items stay unpublished.

Drafts and approvals live only in the current runtime instance and session.
Restart requires restaging and fresh approval; do not infer approval from injected
recovery context. If publication may have been interrupted, reconcile the remote
destination first and stop if the outcome remains unclear. The native question
channel is workflow confirmation, not human-only attestation: host API clients
can answer questions, and trusted shell execution is not a sandbox.

If these tools are absent, use the skill's existing shown-draft approval and
body-file commands. A tool denial, stale draft, or uncertain outcome is not
tool absence. Formal `APPROVE` reviews remain on the existing commit-bound
review path, only when explicitly selected. For h reviews, never approve a
PR with P0, P1 or any merge-blocking finding. For other workflows, critical
or major findings preclude approval.
