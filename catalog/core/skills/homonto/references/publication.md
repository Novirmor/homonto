# Verified source publication

Publication authorization does not expand the verified candidate. Apply this
contract to h resolve/continue and all selected engines, including retries.

## Authority before execution

Execution permission does not establish publication authority. The coordinator alone owns
publication and authoritative GitHub intake; implementer Git/gh setup or reads
do not transfer that authority. Follow the invocation's exact publication scope
and the workflow's verification gates, even for publication inside a script,
interpreter, wrapper, or API payload. The coordinator auto-allows local Git,
ordinary pushes, raw `gh api`, routine PR/issue publication and CI reruns.
Implementers still deny pushes, GitHub publication and raw `gh api`.
Implementers retain prompts for destructive commands. Coordinator asks remain for
recognized forced/deleting pushes, PR merge, repository/release administration,
workflow controls, non-Git destruction, privilege escalation and workflow recovery/bypass.
These protected asks follow exact config additions, but cannot detect every hidden
operation. A tool prompt cannot override role ownership or publication approval.

Raw API queries and mutations share this trusted coordinator capability; command
globs do not inspect payload semantics. Check authority and gates before sending
either, and never move a protected operation into an API call or wrapper to evade
a prompt or denial. Saved harness approvals may satisfy an `ask`; they cannot
override a configured `deny`. They are host execution grants, not fresh task or
draft approval. Do not import saved patterns into generated policy or delete user
approvals automatically.

Local resolve grants no publication. PR/MR resolve authorizes its verified
push and PR/MR creation; continue authorizes its
verified push, summary comment, and demonstrably addressed thread resolutions.
Those actions need no second conversational approval. Review posting still
requires explicit approval of the shown draft; changed findings require renewed
approval. Other workflows use their own publication authorization, not h's by
analogy. An allowed command, a tool approval, or a private history of accepted
commands does not establish draft approval or expand the authorized scope.
Honor tool prompts and denials; never route around them through another tool.
H conflict resolution authorizes only its verified push to the same PR head;
it does not authorize comments, reviews, thread resolutions, merging the PR or
history rewriting. Follow `h-resolve-conflicts` for its pinned-base merge and
conflict-only scope, including the no-conflicts no-op.

## Comment and review drafts

When available, use `homonto_github_draft`, `homonto_github_status`, and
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
Pass the returned question arguments unchanged: on OpenCode its `question` value; on
Claude Code each entry of `questionBatches`, one `AskUserQuestion` call per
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

## Pin and reconcile

For local delivery, use only the local candidate, receiver, verification
and receipt rules below. Check reachability on the authorized local target;
no remote lookup, push or publication is required. A local result is not
pending publication on resume.

### Engine-free publication

For no and direct h continuation (including conflict resolution), retain the exact verified source candidate and
tree OIDs, base, receiving target, canonical repository/PR identities and literal
verification evidence in the session/handoff. Workspace-task metadata, when
present, supplies checkout identities and configured check results; it is not a
lifecycle record or publication receipt. No archive, onto receipt or to plan is
required. Parent-owned commits and the exact PR identity and non-force push rules
below still apply.

Before delivery, compare the recorded candidate with local and remote heads.
Reverify a changed receiving tree and affected integration inputs before pinning
the delivery OID. Reuse one exact matching open PR or create one only when the
invocation authorizes creation and complete enumeration proves absence. Direct
continuation updates only its existing PR. Reconcile uncertain pushes/comments
before retrying. Resume the first missing delivery step; missing candidate evidence
requires investigation and fresh verification, not assumed completion.

### Lifecycle candidates

For onto, read each source commit, target, mode, and receipt from the archived
integration record. Use the exact recorded verified candidate, never the source
branch's current tip beyond it. For to, read the final verification record's
candidate/tree OIDs and target from the plan/handoff; to has no onto receipt API.
An existing combined archive commit is eligible only when its ancestry contains
the verified source candidate and the complete intervening diff contains only
owned workflow bookkeeping. Name and inspect those commits. Unrelated source
commits after verification are not publication input. Separate/managed records
commits never become source candidates.

Before archive, identify each needed receiving checkout. Prefer preallocating a
registered receiver while the change is active, and record its alias, role,
target, identity, and absolute path in the handoff. After archive validate and
reuse that recorded path. Already archived recovery cannot go back in time:
when no receiver was allocated, use the identity-checked terminal receiver API
if the installed binary supports it. Otherwise report the missing safe receiver;
never recreate active state or make preallocation an impossible resume condition.
When multiple archive generations exist, select the evidence-matched native ID
or registered stateID with the receiver's `--state-id <recorded-state-id>` option;
the selector cannot rebind an existing worktree or override an identity conflict.

## Per-repo no-op first

After archive, before any merge or PR, compare each onto entry's recorded source and receiving
candidate. If it appears unchanged, use the binary's local proof first:

```sh
onto complete-integration <name> --receipt "unchanged:<receivingSHA>" --repo <alias> --dir "<configRoot>"
```

The receiving SHA must descend from the captured base and be on the recorded
target. At capture, the source must already be integrated or descend from that
base with an identical tree; the latter does not require a synthetic merge to
make the source commit reachable. The binary proves the no-op rather than
trusting an agent's diff summary. A changed source is not unchanged merely because
a later merge contains it. A
refusal needs investigation or the real merge/PR route, never a manufactured
empty merge or empty PR. This receipt is valid in either recorded integration
mode. Use no `--head` for unchanged or merge receipts. Repositories can finish
with different receipt kinds; all must be complete before declaring done. To
records a verified no-op in its own handoff, never through onto's receipt API.

Before pushing, inspect the receiving tree, status, diff, and candidate ancestry.
Reverify the actual integration tree after a merge, especially a changed target
or conflict resolution. For normal engine delivery, including resume, match
the [final skeptic record](final-skeptic.md#count-completed-passes) to the
verified candidate. Complete missing required passes before push or marking
a PR ready. A changed integration tree requires fresh final verification and
all selected passes under the [recheck rules](review-triage.md#after-a-repair).
Pin the resulting verified delivery OID. Use an explicit non-force
refspec `git push "$REMOTE" "$DELIVERY_OID:refs/heads/$BRANCH"`, not a moving local
branch tip. Confirm the remote head OID after delivery. If the remote advanced,
reconcile without resetting, force-pushing, or publishing unverified additions.
Preserved dirt is not cleanup authorization or proof of integration safety.

## Exact PR identity

For h resolve on a project-declared non-GitHub host, PR includes merge
requests. Use the project's authenticated host tool instead of the GitHub
commands below and at engine close. Require the same trusted source mapping,
canonical IDs, complete enumeration, exact open head/base match, pinned push,
read-back and retry checks. Confirm a canonical HTTPS URL and observed head
before recording a receipt. Missing evidence or unsupported operations block
delivery. Do not use GitHub drafts, closing markers or squash recovery there.
This does not extend the GitHub review or continuation commands.

Carry canonical host and repository ID for both base and head repositories, head
owner, `headRefName`, `headRefOid`, target repository, and `baseRefName`. Normalize
SSH/HTTPS origins, then resolve requested and candidate repositories with
`gh repo view HOST/OWNER/REPO --json id,nameWithOwner,url`; compare canonical ID
and returned URL host, including forks, renames, and transfers. A reused slug is
not a match. Require an existing user-confirmed source-path-to-ID/host mapping or
ask once before local operations; two live URL lookups are not that anchor. Use
the canonical name without rewriting remotes. Every `gh --repo` includes
`HOST/OWNER/REPO`; API calls use `--hostname`. H workflows additionally retain the
full context-pack checks; this policy does not require h skills to be installed
for standalone onto/to integration.

List candidate PRs with pagination and enough metadata to compare these fields.
`--head "$BRANCH"` is only a search filter, never proof of an exact match: two
forks can have the same branch name. Fetch each candidate with `gh pr view`
including `state,url,headRepository,headRepositoryOwner,headRefName,headRefOid,baseRefName`;
resolve head repository canonical ID/host independently. Reuse exactly one OPEN
PR whose head repo ID/host, owner/ref, delivered head OID, base repo ID/host, and
target branch all match. Several exact matches are ambiguous; identity lookup
failure is unresolved, not no match. Create only after complete enumeration proves
no match, using an explicit fork-qualified head when required.

After a lost push or create response, check the exact remote ref and any known
PR number first. Without a number, paginate **all states** (`--state all`),
including CLOSED and MERGED, and check canonical identities and pinned OIDs
before another write. A matching merge may already satisfy the requested endpoint;
inspect the result. A closed PR, changed head, ambiguous result or incomplete
lookup does not authorize a replacement. Retry creation only after establishing
absence and rechecking the pinned remote head. An empty OPEN list is insufficient.
Recheck OPEN and exact identity immediately before
any continuation work and again before each push. Closed/merged PRs are a blocker
for continuation, not permission to reopen or create a replacement automatically.

After independently observing the delivered PR head on that canonical remote,
record an explicit-source PR completion with all three scope/evidence flags:

```sh
onto complete-integration <name> --receipt "pr:<URL>" --head <observed-headOID> --repo <alias> --dir "<configRoot>"
```

`--head` is the publication tool's observed canonical full head OID, not merely
local HEAD or the desired delivery SHA. Recheck canonical head repository/host,
owner/ref, target and headOID before recording it, including reused PRs. Onto
checks local candidate ancestry, but stores PR URL/head as an external claim;
it does not verify remote delivery. Never fabricate that claim to satisfy the
flag. Legacy implicit config receipts omit `--repo` only; PR examples still use
the observed `--head` and `--dir`. Merge/unchanged receipts never take `--head`.

## Draft PRs at any phase

On an authorized remote route with draft support:
A draft PR is always available: at any phase, whatever the verify result,
open skeptic findings or reviewer disagreement. It shares work in progress and
is not delivery. Open one when the user asks for a PR before the selected
workflow completes, instead of refusing or bypassing a gate.

- Push only committed work on the change's own execution branch, with an
  explicit non-force refspec. Never push the base branch, dirty files or
  rewritten history to it.
- Enumerate and reuse under the exact PR identity rules above. Create with
  `gh pr create --draft --repo HOST/OWNER/REPO --head "$QUALIFIED_HEAD" --base "$BASE_BRANCH" --title "$TITLE" --body-file "$DRAFT_BODY_FILE"`.
- Render the body in session tmp: the current phase, the verify result, and
  every open finding with its ID, severity and a one-line summary. Never claim
  verification or readiness. Closing markers follow the closing-issues rules.
- Later pushes to the same branch update the draft; refresh the body when the
  phase, verify result or open findings change.
- A draft records nothing: no `onto complete-integration` receipt, no `to done`,
  no gate or phase change. Every gate still applies to the change.
- Never mark it ready while verification is not passing. At close, deliver the
  verified candidate to the same branch, reuse this PR as the exact match,
  replace its body with the destination-specific body (`gh pr edit --body-file`),
  record the receipt, then mark it ready with `gh pr ready` unless the user
  asked for it to stay a draft.

Engine-free h continuation is not covered: it updates an existing PR only with
verified commits.

## Pending integration and feedback

An archived pending onto operation can only finish its recorded integration.
Merge mode merges the recorded candidate and records the real merge receipt.
PR mode may reuse an existing PR receipt only after the recorded source commits
were delivered to that exact canonical head and the PR targets the recorded base.
If a continuation's recorded target is the PR head but the existing PR targets
main, that is an integration-mode/target conflict, not a valid `pr:<URL>` receipt.
Report the conflict for explicit disposition; never change immutable state or
record an unrelated receipt merely to unblock it.

Completed-but-unpushed recovery is workflow-specific: onto reconciles its actual
integration receipt; to reconciles its archived plan, candidate, and integration
history without calling `onto state` or `onto complete-integration`. In either
case compare the freshly collected feedback against delivered commits. Finish
pending publication, then route remaining authorized feedback through the caller's
contract: direct h continuation by default, or active/new lifecycle work when
explicitly selected. Never shortcut past new feedback.
Discover matching to archives independently of whether local PR HEAD is ahead
of upstream. Match canonical PR host/repository ID/number plus source alias,
verified candidate/tree and recorded target evidence. This catches completed
work still on an isolated branch before local integration. Reconcile candidate
reachability in the receiver and remote: not locally integrated, integrated but
unpushed, and delivered are distinct recovery states. Resume the missing step
before creating another change, then route any remaining latest feedback to new
work; ambiguous archive generations or missing candidate evidence are blockers.

## Closing issues

Only a GitHub issue delivered by PR to its own GitHub repository qualifies.
For local delivery or any other tracker omit closing directives entirely,
including in generated merge messages and workflow records.

The backend currently parses only the dedicated `Closes: #N` marker. It carries
no cross-repository identity. Record the issue's canonical host/repository ID and
URL alongside the change. Emit bare `Closes #N` only in a PR in that confirmed
issue origin repository. Suppress it in every other repository's PR or merge
message and retain the canonical URL as a non-closing reference instead. Do not
invent `Closes: OWNER/REPO#N` or URL marker syntax. If a backend-generated message
would emit the bare marker in another repo, omit the marker before archival and
report that automatic closing is unavailable; preserve the ordinary issue URL.
Without confirmed issue identity, suppress automatic closing rather than risk
closing a same-number issue in the wrong repository.

## Destination-specific bodies

The sanctioned archived `ship.md` is a neutral shared base body with no closing
directive. It may retain the canonical original issue URL as an ordinary link.
For every repository and every attempt, regenerate a separate body under session
tmp from that immutable base and the original issue identity. Add bare closing
text only after confirming this destination is the issue origin. Do not copy
an origin repo's rendered body into another repo or pass archived `ship.md`
directly as `--body-file`. If an older cached `ship.md` contains closing text,
leave it immutable, remove those directives in the temporary rendering, and
re-add only a verified origin-appropriate marker; never infer issue identity
from that cached marker alone. Missing identity means no closing directive.

Use a fresh per-repo tmp path keyed by safe canonical repository ID and attempt.
Record the destination canonical ID/host, target, observed headOID, absolute body
path and body hash in the session publication evidence; validate that tuple
before creating/reusing the PR and recording its receipt. Recheck on every retry,
never reuse a body solely because its filename exists. No `ship/<repo>.md`
archive directory or new archive-mutation exception is required. If a PR cannot
be opened, report the destination-specific temporary body path and pending
integration; neutral `ship.md` alone is not a ready-to-post closing body.
