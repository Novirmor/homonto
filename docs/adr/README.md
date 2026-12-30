# Architecture Decision Records

`docs/adr/` holds accepted and superseded decisions, one per file:
`NNNN-<slug>.md`. It is decision history: what was decided and why, kept
after a decision is superseded.

Workflow artifacts are not committed
([ADR 0017](0017-stop-committing-workflow-artifacts.md)), so an ADR is the
durable record a decision leaves behind. When one is owed, the format, and
numbering: [`../agents/adr.md`](../agents/adr.md).

- The next number is the highest in this directory plus one, assigned when
  the ADR is written. Numbers are never reused.
- A superseded ADR keeps its file and its text. Only its Status changes, to
  `Superseded by NNNN` or `Partially superseded by NNNN (what)`.
- ADRs 0001–0016 carry a `**Change:**` field naming the OpenSpec change that
  produced them. It is kept as history and not used for new ADRs.

## Index

| ADR | Decision | Status |
|---|---|---|
| [0089](0089-configure-to-final-skeptic.md) | Configure final skeptic review for to | Partially superseded by 0090 |
| [0090](0090-apply-final-skeptic-policy-to-onto-and-no.md) | Apply final skeptic policy to onto and no | Partially superseded by 0092, 0111 and 0123 |
| [0092](0092-override-final-skeptic-per-engine.md) | Override final skeptic policy per engine | Accepted |
| [0001](0001-plan-confirm-apply-pipeline.md) | Adopt a terraform-style plan/confirm/apply pipeline with tool adapters | Accepted |
| [0002](0002-secrets-referenced-never-stored.md) | Reference secrets by token; never store or print plaintext | Accepted |
| [0003](0003-owned-content-symlinked-surgical-merge.md) | Symlink owned content; merge unowned keys surgically; never clobber | Accepted |
| [0004](0004-atomic-writes-state-last.md) | Write files atomically and persist state after successful adapter writes | Accepted |
| [0005](0005-adopt-onto-workflow.md) | Adopt onto: a self-contained markdown development workflow | Superseded by 0012 |
| [0006](0006-reference-file-skill-architecture.md) | Use bundled reference files for skill payloads (progressive disclosure) | Accepted |
| [0007](0007-adversarial-multi-agent-verification.md) | Verify with adversarial fresh-context skeptic agents | Accepted |
| [0008](0008-preflight-warns-not-halts.md) | Make the tooling preflight warn and proceed, never halt | Accepted |
| [0009](0009-adopt-preexisting-resources-into-state.md) | Adopt pre-existing matching resources into state via a silent apply-time action | Accepted |
| [0010](0010-drift-from-disk-vs-state.md) | Compute drift from disk-vs-state, not from the desired plan | Accepted |
| [0011](0011-adopt-skill-install-scope.md) | Adopt a configurable skill install scope (user vs project) | Superseded |
| [0012](0012-readopt-comet-openspec-workflow.md) | Re-adopt Comet + OpenSpec + Superpowers as the development workflow | Superseded by 0023 |
| [0013](0013-remote-source-trust-boundary.md) | Establish a pinned, fail-closed remote-source trust boundary | Accepted |
| [0014](0014-adapter-contract.md) | Adopt a format-agnostic adapter contract for tool projection | Accepted |
| [0015](0015-ship-only-onto-frameworks.md) | Ship only homonto-native frameworks (onto, and later `to`) | Accepted |
| [0016](0016-remove-model-tiers.md) | Declare subagent models explicitly; drop model tiers | Partially superseded by 0128 |
| [0017](0017-stop-committing-workflow-artifacts.md) | Stop committing workflow artifacts; the ADR is the record | Accepted |
| [0018](0018-tasks-md-is-the-single-checkoff.md) | Make tasks.md onto's single checkoff; plan.md carries detail only | Accepted |
| [0019](0019-parallelism-follows-write-scope.md) | Gate subagent parallelism on write-scope, not on framework | Superseded by 0035 |
| [0020](0020-onto-parallel-implementers-are-supported.md) | Apply write-scope parallelism across onto's phases; support parallel implementers | Accepted |
| [0021](0021-onto-is-for-handoff-and-audit.md) | onto's axis is handoff and audit, not "enterprise" | Accepted |
| [0022](0022-tooling-providers-are-declared-not-shipped.md) | Tooling providers are declared in config, not named in shipped prose | Accepted |
| [0023](0023-develop-directly-without-comet.md) | Develop directly, without Comet | Accepted |
| [0024](0024-multi-repo-designated-state-cross-repo-effect.md) | Multi-repo support — designated state, cross-repo effect | Partially superseded by 0085 |
| [0025](0025-state-provenance-and-history.md) | Record resource provenance and last-change in state | Accepted |
| [0026](0026-relative-project-links.md) | Use relative targets for same-move project links | Accepted |
| [0027](0027-versioned-workflow-sidecars.md) | Keep workflow records in versioned sidecars; JSON handoffs are metadata-only | Accepted |
| [0028](0028-to-promote-into-onto.md) | Promote a `to` change into onto | Accepted |
| [0029](0029-ephemeral-permission-suggestions.md) | Permission suggestions are ephemeral; nothing learned is persisted | Accepted |
| [0030](0030-opt-in-transactional-snapshots.md) | Opt-in transactional snapshots with semantic checkpoints | Accepted |
| [0031](0031-parallel-primary-workflow-agents.md) | Give each workflow its own primary agent | Accepted |
| [0032](0032-audit-explicit-workflow-bypasses.md) | Audit explicit workflow bypasses | Superseded by 0034 |
| [0033](0033-run-workflows-to-completion-by-default.md) | Run workflows to completion by default | Accepted |
| [0034](0034-keep-bypasses-command-only.md) | Keep workflow bypasses command-only | Accepted |
| [0035](0035-deny-shell-access-to-concurrent-specialists.md) | Deny shell access to concurrent specialists | Accepted |
| [0036](0036-separate-the-diff-base-from-the-integration-branch.md) | Separate the diff base from the integration branch | Accepted |
| [0037](0037-receipt-close-boundaries.md) | Receipt destructive close boundaries | Accepted |
| [0038](0038-bind-close-to-the-verified-tree.md) | Bind close to the verified tree | Accepted |
| [0039](0039-grant-workflow-access-only-to-declared-repositories.md) | Grant workflow access only to declared repositories | Accepted |
| [0040](0040-configure-one-workflow-root.md) | Configure one workflow root | Accepted |
| [0041](0041-ship-an-interactive-release-installer.md) | Ship an interactive release installer | Accepted |
| [0042](0042-onto-and-to-are-complementary.md) | Make onto and to complementary | Accepted |
| [0043](0043-the-installer-offers-initialization.md) | The installer offers initialization | Accepted |
| [0044](0044-the-installer-configures-new-projects.md) | The installer configures new projects | Accepted |
| [0045](0045-one-homonto-coordinator-for-both-workflows.md) | One homonto coordinator for both workflows | Accepted |
| [0046](0046-integrate-onto-pr-continuations-into-the-pr-head.md) | Integrate onto PR continuations into the PR head | Accepted |
| [0047](0047-deny-open-web-and-compound-shell-around-github-intake.md) | Deny open-web and compound-shell capability around GitHub intake | Partially superseded by 0049, 0051, 0054, 0055 |
| [0048](0048-one-declared-workspace-tmp-directory.md) | One declared workspace tmp directory | Partially superseded by 0086 |
| [0049](0049-permit-routine-workflow-evidence-recording.md) | Permit routine workflow evidence recording | Partially superseded by 0055 |
| [0050](0050-observe-workflow-state-through-opencode.md) | Observe workflow state through OpenCode | Accepted |
| [0051](0051-trust-workspace-execution-and-automate-h-routing.md) | Trust workspace execution and automate h routing | Partially superseded by 0054, 0059, 0062 |
| [0052](0052-separate-workflow-history-from-source-worktrees.md) | Separate workflow history from source worktrees | Accepted |
| [0053](0053-keep-history-without-blocking-fresh-verification.md) | Keep history without blocking fresh verification | Accepted |
| [0054](0054-default-to-trusted-workspace-shell.md) | Default to trusted workspace shell | Partially superseded by 0055, 0056, 0057, 0059, 0070 |
| [0055](0055-require-confirmation-for-explicit-workflow-bypasses.md) | Require confirmation for explicit workflow bypasses | Accepted |
| [0056](0056-allow-coordinator-local-git-operations.md) | Allow coordinator local Git operations | Partially superseded by 0070 |
| [0057](0057-allow-coordinator-rtk-commands.md) | Allow coordinator RTK commands | Partially superseded by 0070 |
| [0058](0058-bind-migration-recovery-to-durable-payloads.md) | Bind migration recovery to durable payloads | Accepted |
| [0059](0059-authorize-github-drafts-by-session-and-approval.md) | Authorize GitHub drafts by session and approval | Superseded by 0099 |
| [0060](0060-raise-github-draft-runtime-capacities.md) | Raise GitHub draft runtime capacities | Accepted |
| [0061](0061-return-skeptic-findings-to-implementation.md) | Return skeptic findings to implementation | Accepted |
| [0062](0062-ask-once-before-unselected-workflow-creation.md) | Ask once before creating an unselected workflow change | Partially superseded by 0123 |
| [0063](0063-centralize-workflow-policy-and-preserve-preset-repairs.md) | Centralize workflow policy and preserve preset repairs | Partially superseded by 0123 |
| [0064](0064-deliver-continuation-policy-through-model-context.md) | Deliver continuation policy through model context | Accepted |
| [0065](0065-resolve-no-delta-scenarios-for-every-workflow.md) | Resolve no-delta scenarios for every workflow | Accepted |
| [0066](0066-ground-development-in-codegraph.md) | Ground development in CodeGraph | Accepted |
| [0067](0067-separate-workflows-from-engines.md) | Separate workflows from engines | Accepted |
| [0068](0068-coordinate-parallel-work-by-repository.md) | Coordinate parallel work by repository | Accepted |
| [0069](0069-drive-onto-to-the-requested-delivery-endpoint.md) | Drive onto to the requested delivery endpoint | Accepted |
| [0070](0070-trust-authorized-coordinator-delivery.md) | Trust authorized coordinator delivery | Accepted |
| [0071](0071-align-entrypoints-and-delivery-recovery.md) | Align entrypoints and delivery recovery | Accepted |
| [0072](0072-release-integrated-task-branches.md) | Release integrated workspace task branches | Accepted |
| [0073](0073-require-approval-for-disproportionate-repairs.md) | Require approval for disproportionate repairs | Accepted |
| [0074](0074-use-explorers-before-guessing.md) | Use explorers before guessing | Accepted |
| [0075](0075-own-terminal-cleanup-in-the-binaries.md) | Own terminal cleanup in the binaries | Partially superseded by 0086 |
| [0076](0076-separate-conflict-only-pr-resolution.md) | Separate conflict-only PR resolution | Accepted |
| [0077](0077-hand-worker-permission-blocks-to-the-coordinator.md) | Hand worker permission blocks to the coordinator | Accepted |
| [0078](0078-merge-onto-presets-into-light.md) | Merge onto fix and tweak into onto light | Superseded by 0123 |
| [0079](0079-drop-the-opencode-1-workflow-plugin.md) | Drop the OpenCode 1 workflow plugin | Partially superseded by 0104 |
| [0080](0080-freeze-workspace-migration.md) | Freeze workspace migration | Superseded by 0081 |
| [0081](0081-support-only-the-live-version.md) | Support only the live version | Accepted |
| [0082](0082-support-harnesses-natively-in-tiers.md) | Support harnesses natively, in tiers | Accepted |
| [0083](0083-pull-the-chosen-base-before-every-change.md) | Pull the chosen base before every change | Accepted |
| [0084](0084-allow-draft-prs-at-any-phase.md) | Allow draft PRs at any phase | Accepted |
| [0085](0085-bring-your-own-mcp-servers-and-skills.md) | Bring your own MCP servers and skills | Accepted |
| [0086](0086-clean-up-at-close.md) | Clean up at close | Accepted |
| [0087](0087-provision-dev-tools-with-mise.md) | Provision dev tools with mise | Accepted |
| [0088](0088-module-path-matches-canonical-repository.md) | Name the Go module after the canonical repository | Accepted |
| [0089](0089-configure-to-final-skeptic.md) | Configure final skeptic review for to | Partially superseded by 0090 |
| [0090](0090-apply-final-skeptic-policy-to-onto-and-no.md) | Apply final skeptic policy to onto and no | Partially superseded by 0092, 0111 and 0123 |
| [0091](0091-verify-squash-pr-recovery-with-github.md) | Verify squash PR recovery with GitHub | Accepted |
| [0092](0092-override-final-skeptic-per-engine.md) | Override final skeptic policy per engine | Accepted |
| [0093](0093-separate-core-projection-from-development-engines.md) | Separate core projection from development engines | Partially superseded by 0109 |
| [0094](0094-read-project-context-instead-of-owning-tracker-providers.md) | Read project context instead of owning tracker providers | Partially superseded by 0109 |
| [0095](0095-support-claude-code-as-an-experimental-harness.md) | Support Claude Code as an experimental harness | Accepted |
| [0096](0096-declare-homontos-runtime-and-hud-as-plugins.md) | Declare homonto's runtime and HUD as plugins on every harness | Accepted |
| [0097](0097-run-opencodes-workflow-plugin-on-the-go-runtime.md) | Run OpenCode's workflow plugin on the Go runtime | Accepted |
| [0098](0098-test-by-promise-in-separate-lanes.md) | Test by promise, in separate lanes | Accepted |
| [0099](0099-keep-github-draft-tools-with-the-coordinator.md) | Keep the GitHub draft tools with the coordinator | Accepted |
| [0100](0100-recover-workflow-commands-from-a-crash-at-any-write.md) | Recover workflow commands from a crash at any write | Partially superseded by 0103 |
| [0101](0101-merge-homontos-claude-code-project-settings-with-yours.md) | Merge homonto's Claude Code project settings with yours | Partially superseded by 0102 |
| [0102](0102-track-claude-project-settings-by-value.md) | Track Claude project settings by value | Accepted |
| [0103](0103-verify-interrupted-writes-before-removal.md) | Verify interrupted writes before removal | Accepted |
| [0104](0104-project-native-opencode-2-configuration.md) | Project native OpenCode 2 configuration | Accepted |
| [0105](0105-separate-project-context-from-domain-expertise.md) | Separate project context from domain expertise | Accepted |
| [0106](0106-keep-domain-experts-advisory.md) | Keep domain experts advisory | Accepted |
| [0107](0107-scope-expert-dispatch-to-each-harness.md) | Scope expert dispatch to each harness | Accepted |
| [0108](0108-support-antigravity-harness.md) | Support Antigravity as a native harness | Accepted |
| [0109](0109-separate-ticket-intake-from-delivery.md) | Separate ticket intake from delivery in h | Accepted |
| [0110](0110-connect-planning-to-ticket-delivery.md) | Connect independent planning commands to ticket delivery | Accepted |
| [0111](0111-make-no-final-skeptics-opt-in.md) | Make final skepticism opt-in for no | Accepted |
| [0112](0112-review-each-task-outcome.md) | Review each task outcome before acceptance | Accepted |
| [0113](0113-reassess-large-light-changes.md) | Reassess large light changes against risk | Superseded by 0123 |
| [0114](0114-share-onto-phase-readiness.md) | Share onto phase readiness across inspection and advancement | Accepted |
| [0115](0115-require-a-minimal-to-completion-record.md) | Require a minimal to completion record | Accepted |
| [0116](0116-separate-to-archival-from-delivery.md) | Separate to archival from delivery | Accepted |
| [0117](0117-carry-requirements-into-engine-tasks.md) | Carry requirements into engine tasks | Accepted |
| [0118](0118-bind-review-results-to-the-assigned-candidate.md) | Bind review results to the assigned candidate | Accepted |
| [0119](0119-suggest-the-next-onto-step.md) | Suggest the next onto step | Accepted |
| [0120](0120-recommend-to-for-end-to-end-development.md) | Recommend to for end-to-end development | Partially superseded by 0123 |
| [0121](0121-preserve-the-writer-on-resume.md) | Preserve the writer on resume | Accepted |
| [0122](0122-compare-before-repeating-verification.md) | Compare before repeating verification | Accepted |
| [0123](0123-retire-onto-light.md) | Retire onto light | Accepted |
| [0124](0124-test-the-promised-domain.md) | Test the promised domain | Accepted |
| [0125](0125-share-onto-verification-evidence.md) | Share onto verification evidence | Accepted |
| [0126](0126-assemble-pending-evidence-in-onto.md) | Assemble pending evidence in onto | Accepted |
| [0127](0127-preflight-the-shared-skeptic-draft.md) | Preflight the shared skeptic draft | Accepted |
| [0128](0128-share-engine-role-models.md) | Share engine role models | Accepted |
| [0129](0129-verify-h-review-findings-before-drafting.md) | Verify h review findings before drafting | Accepted |
| [0130](0130-delegate-context-analysis-in-h.md) | Delegate context analysis in h | Accepted |
| [0131](0131-run-online-evals-on-opencode-with-a-selectable-provider.md) | Run online evals on OpenCode with a selectable provider | Accepted |
| [0132](0132-select-antigravity-worker-models-at-dispatch.md) | Select Antigravity worker models at dispatch | Accepted |
| [0133](0133-reserve-integrated-review-for-final-skeptics.md) | Reserve integrated review for final skeptics | Accepted |
| [0134](0134-separate-advisory-scans-from-the-release-gate.md) | Separate advisory scans from the release gate | Accepted |
| [0135](0135-checkpoint-partitions-before-replacement.md) | Checkpoint partitions before replacement | Accepted |
| [0136](0136-reassess-worker-safeguard-blocks-once.md) | Reassess worker safeguard blocks once | Accepted |
| [0137](0137-reserve-safeguard-retries-in-the-workflow-runtime.md) | Reserve safeguard retries in the workflow runtime | Accepted |
| [0138](0138-distinguish-explicit-policy-stops-from-generic-filters.md) | Distinguish explicit policy stops from generic filters | Partially superseded by 0139 |
| [0139](0139-reassess-every-safeguard-the-same-way.md) | Reassess every safeguard the same way | Accepted |
| [0140](0140-batch-active-light-upgrades.md) | Batch active light upgrades | Accepted |
| [0141](0141-challenge-root-causes-in-h.md) | Challenge root causes in h before reporting | Accepted |
| [0142](0142-build-versioned-docs-from-guide-sources.md) | Build versioned documentation from the guide sources | Accepted |
| [0143](0143-define-a-generic-harness-contract.md) | Define a generic harness contract for host extensions | Partially superseded by 0144 |
| [0144](0144-keep-generic-hosts-declarative.md) | Keep generic hosts declarative | Accepted |
| [0145](0145-scope-workflow-tools-to-active-tasks.md) | Scope workflow tools to active tasks | Accepted |
| [0146](0146-describe-snapshot-effects.md) | Describe snapshot effects at the adapter boundary | Accepted |
| [0147](0147-classify-adapter-plan-errors.md) | Classify adapter plan errors | Accepted |
| [0148](0148-key-retry-state-by-harness.md) | Key retry records by harness identity | Accepted |
| [0149](0149-pin-an-explicit-base-for-no-worktrees.md) | Pin an explicit base for `no` worktrees | Accepted |
| [0150](0150-share-engine-stage-names.md) | Share engine stage names | Accepted |
| [0151](0151-scope-antigravity-tool-grants-to-project-hooks.md) | Scope Antigravity tool grants to project hooks | Accepted |
