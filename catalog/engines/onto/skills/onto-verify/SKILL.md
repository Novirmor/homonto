---
name: onto-verify
description: onto phase 4 — verify. Use when an active change has phase verify (all tasks checked) — measures the committed diff, checks implementation against design and every spec scenario with fresh evidence, and writes verification.md.
---

# onto-verify — Phase 4: Verify

Prove — with fresh evidence, not recollection — that the implementation does
what the design and specs say. **Evidence before assertions, always.**
Apply the shared [autonomous workflow policy](../homonto/references/autonomy.md),
including workspace roots and dirty-work decisions, even on direct entry.
Follow the [delivery loop](../onto/references/delivery.md): check delivery
prerequisites before final verification and keep executing after skeptic returns.

## Entry check

- `onto state <name> --json` reports recorded phase or dispatcher-routed derived
  phase `verify`, and every `tasks.md` item is checked (items explicitly marked
  deferred-to-close are allowed).
- Read `notes.md` at entry when present — accepted decisions and recorded
  directives inform what to verify against.
- Unchecked tasks mean build isn't done — the dispatcher's derivation table
  will send this back to build; route through `/onto`.
- On a downward mismatch from close, replace the invalidated report with fresh
  evidence but leave the recorded close phase unchanged; return through `/onto`
  after recording the result.

## Steps

For a multirepository task, finish per-repository candidate reviews, then review
the combined interfaces and integration results under the shared
[parallel execution policy](../homonto/references/execution.md#parallel-repository-assignments).
The parent commits candidates and pauses participating writers before running
all matching `homonto workspace task check` checks. Inspect for stale results
on resume. These results supplement onto's native evidence and receipt gates;
they do not replace them. A configured failure blocks combined verification;
model-selected fallback is allowed only when no check matches. Ask before
delivering a partial subset.

### 1. Measure the diff and verify the full change

Run `onto scale <name> --set --json` to measure the committed diff and record
full verification. Check every delta-spec scenario, the full design, and the
regression suite. Assess security-sensitive surfaces (secret resolution,
remote fetch/verify, deletion, permissions and ownership) regardless of size.

### 2. Check against design and specs

For **every scenario in every delta spec** (workspace `specs/*.md`): obtain
candidate-bound command evidence under the shared
[execution policy](../homonto/references/execution.md#candidate-bound-verification).
Reuse a matching observed run when its provenance and inputs are unchanged;
otherwise run the command(s) and capture the actual output.
Walk `design.md`'s key decisions and confirm the implementation matches —
deviations are findings, not footnotes. Re-run stated verifications from
`plan.md` where they are cheap.

Check coverage back to the original in-scope criteria, including any supplied
IDs and behavior spanning repositories. A passed task check covers only what
it exercised.

**Challenge universal claims before marking them pass.** Look for promises
such as “every”, “exact” or “arbitrarily large” in the contract, design and
accepted decisions. Trace each to the operation most likely to break it,
including conversions and library defaults. Run a small, safe probe across
that boundary on the unchanged candidate in the supported environment. Check
the promised result independently. Reuse matching evidence. Include the claim,
probe and observed outcome in the scenario evidence and skeptic pack.

For a full change with a reviewed no-spec justification, verify the proposal's
acceptance criteria, design decisions, and plan's Verify contracts without
inventing behavioral spec deltas. Full verification still applies.

**Fan out the analysis, centralize execution.** With more than a handful of
scenarios, dispatch `onto-explorer` agents concurrently, one per capability or
related group, to map each claim to implementation and propose exact evidence
commands. Explorers have no shell so they cannot race or mutate the candidate.
The orchestrator runs those commands, captures literal output, and drafts the
evidence table. Keep command execution serial when scenarios share fixtures, a
port, or a database.

Rules of evidence:

Use each selected source alias's execution root and immutable `repo_bases`
anchor, not configRoot or records HEAD. For scenario receipts, use the implemented
`onto evidence record <name> --repo <alias> --task <trace-id> --scenario <id> --exec <executable> --cmd-hash <sha256> --exit <status> --output <absolute-output-file> --dir "<configRoot>"`.
Run commands first and retain their actual results; do not record receipts yet.
Step 4 finalizes the report before hashing it into receipts. `onto set verify-result
<name> pass --dir "<configRoot>"` binds all selected source HEADs. Preserved dirt
is not a gate waiver; use validated registered bindings, not a clean arbitrary cwd.

- Every claim needs a candidate-bound command + its literal output. A bare
  "passed earlier" is not reusable evidence; validate provenance and coverage.
- A scenario that cannot be demonstrated is a **fail**, not a skip.

### 3. Regression

Obtain the project's full build and test suite results for the final candidate.
Run missing or invalidated checks; do not repeat an unchanged build-exit run
solely because the phase changed. Retain the output. If the
project has no build/test suite (e.g. a content-only repo), record that
fact as the regression result. It is a valid result, not a skipped check.

### 3b. Adversarial pass

After self-evidence and regression, apply the shared
[final skeptic policy](../homonto/references/final-skeptic.md), dispatching `onto-skeptic` as required. Follow
`references/adversarial.md` for evidence packs, lenses, triage and rechecks.
For multiple lenses, prepare one shared pack before dispatch. Use `onto evidence
pack <name> --dir "<configRoot>"` to assemble the draft from the frozen
sources and scenario index. Pipe captured checks with `--checks` and include
the source patch with `--diff` when appropriate. Scratch is coordinator-only.
Stage safe content in the change's `verification.md` with `Result: pending`.
Preserve any standalone scenario declarations in the draft when finalizing the report.
Before dispatch run `onto evidence preflight <name> --dir "<configRoot>"`.
Give every lens the returned shared path and read ranges. If a shared draft
is unsuitable, use the inline fallback in `references/adversarial.md`.
Record policy, counts, rationale and outcomes in Adversarial. Skeptics refute,
never approve, and do not replace build reviewers or other verification.

Triage findings per the protocol: a refuted claim fails its scenario; new
defects are CRITICAL-fix or gate-decided deviations. **Non-waivable classes:** a
security defect, data loss, or a failed core-acceptance scenario is CRITICAL
and must be fixed — it is never waived, skipped, or gate-accepted as a
deviation. Only lower-severity findings are eligible
for a recorded deviation.

For unavailable dispatch apply the shared execution policy: perform the claim/gap checks directly and record the missing independent
pass in Adversarial. An explicit independent-review requirement remains a blocker;
denial and blocked workers are not absence. Direct review never counts as an
independent skeptic, and surfaced non-waivable defects still block.

Apply those classes to confirmed defects in supported scenarios, not a reviewer's
label alone. The coordinator establishes requirement, evidence, scope and impact
under the adversarial protocol before deciding severity. An evidence request is
work to execute; an unsupported production-hardening demand does not expand a
local-development contract. Real data loss and credential exposure still block.

**Before recording pass**, reconcile every counterexample, including probes
you ran yourself. A supported input that breaks a required guarantee fails
the scenario and the round, even if regression passed and no skeptic found it.
Only an applicable contract exclusion can put that input out of scope. Test
sizes, implementation limits and runtime defaults cannot narrow the promise.
If the endpoint is verification only, record `Result: fail` and native `fail`
with the reproducer, then stop before repair.

### 4. Write the report

Finalize `<workflow-root>/changes/<name>/verification.md` from the canonical template
`references/verification.md` (header with machine-read `Result:` line,
scenario-evidence table, design conformance, adversarial pass, regression,
deviations). When deviations were accepted, the Result line carries their
count — `Result: pass (2 accepted deviations)` — so a pass with caveats is
visibly different from a clean one everywhere the line is read.

Record the result only after this ordering: finish scenario/adversarial/regression evidence
and the no-slop edit, finalize `verification.md`, checkpoint its manual edits in
managed mode, then record each current scenario receipt with `--artifact
<absolute-verification.md>`, then `onto set verify-result <name> pass|fail`.
Do not edit the report after receipts: their artifact hashes would be stale.
If a finding changes the candidate or report, run a fresh round and record every
current claim again using `onto evidence record`. The latest record for the same
repository/task/scenario supersedes earlier claims without deleting audit history;
there is no separate round-reset command. Re-record all claims bound to a changed
report, not only the previously failing scenario. Never hand-edit the sidecar.

For changes without delta files, including full documentation-only changes,
declare each stable `Scenario-ID: <id>` once on an unfenced standalone line in
either `tasks.md` or `verification.md` and use plain references elsewhere.
When delta files exist, only their declarations count. Unknown or duplicate IDs
are refused during evidence recording. Keep the explicit no-spec justification
in the workflow review; these declarations do not waive required spec changes.
Do not invent delta specs merely to satisfy evidence lookup. Inspect `onto doctor` / `onto trace`
after recording to confirm current claims and resolve stale or unknown-ID findings.

### 5. Failure handling

On any failure, record `onto set verify-result <name> fail` once per round, which increments
`observed.verify_rounds`, and note the date and failing items in `notes.md`.
If step 4 already recorded fail, do not increment it again here.
Apply shared [proportionality and scope approval](../homonto/references/review-triage.md#proportionality-before-repair)
before creating repair tasks; a verification failure does not authorize broader work.
Default to **fix** within that boundary: verify each finding against the candidate, then turn every
real in-scope source defect into an unchecked repair task before changing code.
Invalidate a previous passing report (`Result: superseded (repair <date>)`) and
record pending unless this round already recorded fail. Preserve the recorded
phase; unchecked tasks route back to build.

Append a matching `plan.md` detail block with Owner/Repo/Cwd/Files/Change/Verify;
load `onto-build` and continue in the same invocation. `onto-build` re-dispatches
`onto-implementer` when its recorded mode and actual capability permit it; records
tasks remain coordinator-owned. Return here for fresh verification of the changed
candidate. Do not stop at a skeptic finding or ask whether to continue a clear
in-scope repair.

For an authorized in-scope repair, ask the user only if accepting a known
lower-severity deviation is a real option
and fixing it would cross a user-owned constraint. Never recommend acceptance,
auto-accept it, or offer it for security defects, data loss, or failed core
acceptance scenarios. If authorized, record each deviation and rationale in
`verification.md`, keep `Result: pass (N accepted deviations)`, and set the
recorded result to pass. After three failed rounds, use fresh investigation and
replanning; the count is a warning, not a mandatory user interruption.

## Exit checklist

- [ ] `verification.md` exists with a `Result:` line and fresh evidence for
      every checked scenario, regression results included
- [ ] `verify.result: pass` recorded via `onto set verify-result <name> pass`
      and in the report (accepted deviations, if any, each recorded with
      rationale in the report)
- [ ] Adversarial pass run (or its skip recorded in the report's
      Adversarial section)
- [ ] Report prose edited for clarity before receipt hashing; preserve the
      machine-read `Result:` line and literal evidence; no style receipt required
- [ ] **Record the workspace**: managed Markdown uses
      `homonto workspace checkpoint --path changes/<name> --message "Record verification"`
      before state mutations; binary evidence/result writes checkpoint
      automatically. Existing mode retains named manual records commits.
- [ ] If recorded phase is verify, advanced verify → close via `onto advance
       <name>`; on a downward mismatch, skipped advance and returned to `/onto`
- [ ] The phase-state update is recorded before close: automatic checkpoint in
      managed mode, named manual commit in existing mode
- [ ] Load `onto-close` and continue in the same invocation unless the user
      named verify as the endpoint or asked to pause
