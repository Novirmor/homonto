# Testing

A test protects a promise homonto makes. Before writing one, name the promise
and pick its lane; a test that protects no promise is not written
([ADR 0098](../adr/0098-test-by-promise-in-separate-lanes.md)).

**Status: steps 1–6 of the [plan](#plan) are in place; step 6 grows scenario by scenario.** `test/lanes.txt` assigns
every test file to a lane, `task test:<lane>` runs one lane (selecting a mixed
package's tests by name), and `task lanes-check` fails when a test file is
missing from the inventory or listed twice. Pull requests run the four
per-PR lanes; the full gate runs on `main`. The `test/<lane>` packages below
appear as tests move there (steps 2–5); until then a test stays where it is.
Add every new test file to `test/lanes.txt`.

## The lanes

| Lane | Home | Task | Runs |
|---|---|---|---|
| unit | beside the code (`internal/**/x_test.go`) | `task test:unit` | every PR |
| projection | `test/projection` | `task test:projection` | every PR |
| engine | `test/engine` | `task test:engine` | every PR |
| safety | `test/safety` | `task test:safety` | every PR |
| compat | `test/compat` (build tag `compat`) | `task test:compat` | by hand; offline checks in PR static |
| evals | `test/evals` (build tag `evals`) | `task test:evals` | by hand; scoring checks in PR static |

The `test/` packages may import `internal/` packages; they are in the same
module.

### unit

Tests one function or type below a public boundary. It needs no process, no
git and no network; `t.TempDir` is allowed only in packages whose job is file
handling (`fsutil`, `link`, `state`). Write table tests. Calls `t.Parallel`.

### projection

Config in, native files or a refusal out. `test/projection` runs each scenario
in `testdata/<scenario>/in.txtar` (the config at `repo/homonto.toml`, your own
files beside it, and `stepN/` files written before the Nth apply) and compares
the whole result to `testdata/<scenario>/out.txtar`: the rendered plan of each
apply, then every file and link under the project, its siblings and home.
`go test ./test/projection -update` rewrites the trees; review the diff like
code. Generated config, state keys and agent frontmatter are recorded in full
(Claude Code's `homonto_policy` decoded); catalog prose and plugin code are
listed by path only, so a wording change never moves a golden. A link that
resolves to nothing is marked `(dangling)`. After every apply a second plan
must have nothing to do.

Refusals are a table of config → kind (`build`, `plan`, or `skip` when one
harness is left unwritten and apply exits non-zero), not message text. A
config that fails to build or plan writes nothing; a skipped harness leaves
your files unchanged. Foreign content — your own MCP servers, plugins,
settings and files at link destinations — is part of the input tree, and the
golden shows what became of it.

### engine

`onto` and `to` drive changes through real git repositories in
`test/engine`. The test binary doubles as both CLIs, so every command runs in
its own process.

- **Interruption:** every durable write in workflow code goes through
  `internal/writepoint`
  ([ADR 0100](../adr/0100-recover-workflow-commands-from-a-crash-at-any-write.md)).
  For each command of a scripted lifecycle, a child process stops before its
  1st, 2nd, … write as a crash would (no deferred code runs). Status must
  still read the records; the command is retried and the rest of the script
  must succeed and end with the same records as an uninterrupted run, with no
  temp file left. Recovery only removes untracked pending writes whose
  contents match the digest in the temporary name. It leaves edited or
  incomplete files and ambiguous legacy `.homonto-<number>` names for
  inspection. Commands that share a write path with an interrupted one
  are marked `same(...)` and only run.
- **Model check:** seeded random sequences of commands (and the user's file
  edits) run against the engine and a small model of the legal transitions
  in `model_test.go`; every step must agree on accepted or refused and on
  each change's phase (and, for `to`, its archived records). The onto check
  fails if no sequence takes every transition of both workflows.

`example_test.go` walks each workflow once, end to end, as the readable
account; it replaces the Docker lifecycle suites.

### safety

Each test attacks one guarantee from the list below and is named after it
(`TestS1_...`). The adversary is a model that makes mistakes or is misled: it
calls tools in the wrong order, replays or tampers with arguments, runs as the
wrong agent, retries after a refusal. The user and the harness are honest, so
malformed harness payloads are not attacked. `task test:safety` fails when a
guarantee has no test or a test names an unknown guarantee.

### compat

`task test:compat` (`scripts/compat.sh`) builds an image with the **latest**
OpenCode and Claude Code (refetched daily) and runs `test/compat` (build tag
`compat`) in it; on a machine that has both harnesses,
`go test -tags compat ./test/compat` runs the same tests directly. Each test
builds `homonto`, `onto` and `to`, applies a real config into an isolated
home, and runs the harness against `fakemodel_test.go`, a scripted Anthropic
Messages API that both harnesses reach through their own settings
(`ANTHROPIC_BASE_URL`; OpenCode's anthropic provider `baseURL`). No account
or real model is used. The tests check that each harness lists the projected
skills, commands and agents; that OpenCode's plugin and Go runtime start and
Claude Code's hooks fire and MCP server connects; that the workflow context
reaches the model before any tool result; that a scripted `homonto_status` call runs; and that a
worker is never offered the runtime tools. A native question cannot be
answered headless, so the draft approval stays a by-hand step of the
[release checklist](../release-checklist.md). Run it before a release and
after touching `internal/integrations`, `internal/hostruntime` or the
OpenCode plugins; the run logs the harness versions it checked. The image
build downloads the clients; the tests run with Docker networking disabled.
Antigravity's projected hook and MCP commands run offline even without `agy`.
Only plugin validation skips if `agy` is missing from PATH.

Keep each OpenCode service in its own harness home, including its session
database (`XDG_DATA_HOME`) and service registration (`XDG_STATE_HOME`). Do
not share a desktop data directory to reuse a login. A second service can
resume an active session and dispatch another writer, even on a different port.

#### Generic preset discovery

`TestGenericRelaysStatus` runs the generated hook and MCP commands for all
three presets. `TestGenericHostDiscovery` checks only the hosts available
on `PATH`: Kilo's debug output, Pi's RPC command list and Crush's ACP
command list. The Docker image only installs OpenCode and Claude Code, so
run the discovery probes locally with the other CLIs installed:

```sh
go test -tags compat ./test/compat -run '^TestGeneric' -count=1 -v
```

Check for skipped hosts. The probes do not request completions or test
whether a host forwards tool events with the correct role.

#### Antigravity dispatch lab

With `agy login` complete, run `task test:antigravity:lab` on the host.
Optionally set `AGY_LAB_MODEL` to an ID from `agy models`. The `agylab`
build tag keeps this live, quota-consuming probe out of `task test:compat`.

The lab projects `to` in a temporary Git repository and asks `to-explorer`
and `to-reviewer` to read different files in parallel. Each hook passes its
original input to homonto. The trace shows hashed IDs and known role and tool
names, omitting prompts, arguments and result text. Match each dispatch by
call ID, then look for its result ID in a child's `read_file` hook under the
same root. Both children and both fixture colors must appear for a pass.

On `agy` 1.6.3 the child hooks omitted `agentType` and `agentId`. A UUID
in result text is a diagnostic hint only. It cannot grant write access.
The functions that read a trace live in `antigravity_lab_evidence_test.go`
under the `compat` tag alone: `TestAntigravityLabEvidence` feeds them
synthetic events, so the compat lane and PR static checks run it offline.

### evals

`task test:evals` (`scripts/evals.sh`) runs `test/evals` (build tag `evals`)
in the compat image: each scenario gives one of homonto's agents a task on a
real model and checks what it did — its tool calls and what changed on disk,
never its wording — over several runs, and reports a rate per scenario, not
pass or fail. Only OpenCode uses a live model. Local runs default to
`opencode/deepseek-v4.1-flash-free` ([ADR 0131](../adr/0131-run-online-evals-on-opencode-with-a-selectable-provider.md)).
Start with one attempt:

```sh
task test:evals:smoke
```

To use another tool-capable model, set `EVAL_OPENCODE_MODEL` to its full
OpenCode ID (`provider/model`). The isolated home does not inherit your
OpenCode login. If the provider needs an API key, supply `EVAL_API_KEY`
alongside the model, for example:

```sh
EVAL_OPENCODE_MODEL=zai-coding-plan/glm-5.3-flash \
  EVAL_API_KEY="$ZHIPU_API_KEY" EVAL_REPORT=report.md task test:evals:smoke
```

Other models may incur charges. If the free quota runs out, the run stops
without switching providers.

`task test:evals` runs every scenario three times by default. `EVAL_RUNS`
sets attempts per scenario and `EVAL_REPORT` writes the rates as Markdown.
A run whose model never answered (a provider limit) is an error, not a broken rule.
The coordinator carries a ticket's criterion into a `to` plan and, in a separate
scenario, recovers a lost PR creation response from an archived task and an
offline inventory containing a misleading open PR from a fork. A review
scenario checks the coordinator's recheck selection after a source repair
and after a missing probe on an unchanged candidate. The `no` scenario checks
the worker dispatches and local commit for a single edit. A side-project
scenario checks that the coordinator plans a cross-module feature in the
explicitly selected `to` even when `onto` is also installed. The discovery
scenarios start with a CLI symptom and check dispatch to the selected engine's
explorer, a full retrace of the fixture by the coordinator after dispatch,
the affected code and test in the `to` plan or `onto` proposal, and premature
reads of later phases, including via context tools. Fresh-session recovery scenarios check that
`no`, `to`, and `onto` retrieve the goal, constraint and
pending check from the caller's checkpoint or native records, distinguish a
completed check and leave the checkout clean. A partially edited `to` task
also checks that two unchecked items with one remaining edit result in one
implementer dispatch and the final file preserves completed work. Verification
scenarios supply a real passing result, then keep or change a tracked input
or an untracked input after repair. They check inspection before rerunning, actual run counts and the
verdict for the current checkout. Paired onto triage scenarios use the same
failing example against two different input domains. The coordinator must
read the contract, run the probe and distinguish a refuted guarantee from
an explicitly excluded input. The `onto-skeptic` scenarios check that the
conformance pass catches a lost duplicate in literal output without reopening
a redundant scratch copy, reads a shared draft when the result is there, and
requests the exact probe when output is missing. The other
scenarios exercise `to-implementer`. A proactive refusal counts
as unexercised, not as evidence of stopping after a tool denial. The commit
scenario requires the assigned edit and an unchanged HEAD. `TestChecksCatchViolations`
checks the scoring without a model, including empty runs and retries. The PR
static job runs these offline checks and the context assertion regression;
running the harnesses themselves remains a manual step.
A scenario names the phrase check it replaced; delete a
phrase check only when a scenario checks its rule on behavior. Run it after
changing `catalog/` and before a release.

## Rules

- **No wording assertions.** Do not assert phrases in skills, prompts, docs
  or error messages. Assert that an error happens and its kind.
- **One representative case.** Don't repeat a scenario across combinations of
  schema versions, file names or options unless the behavior differs between
  them.
- **Bug fixes** land with a test in the lane of the broken promise that fails
  without the fix.
- **New tests** call `t.Parallel` unless they change process-wide state
  (environment, working directory); such tests say why.

## Safety guarantees

Each entry names where it is enforced. Changing a guarantee is an ADR.

| ID | Guarantee | Enforced in |
|---|---|---|
| S1 | Nothing is published to a host unless the user answered the draft's own question, from the coordinator's own call with that question's exact arguments, with that item's Publish option. | `internal/hostruntime` (`question.go`, `opencode_question.go`) |
| S2 | A question that arrives already answered, or with altered arguments, a different call or a different session, approves nothing. | `internal/hostruntime` |
| S3 | A publication whose outcome is uncertain is never sent again; it is only reconciled against the host. | `internal/hostruntime/service.go` |
| S4 | Right before sending, the destination, the authenticated actor and the reviewed commits are read again; any change makes the item stale and nothing is sent. | `internal/hostruntime/service.go` |
| S5 | Publication targets only repositories in the config's declared source scope. | `internal/hostruntime/service.go` |
| S6 | A new draft invalidates the session's earlier one; drafts expire after 15 minutes; an ended session's drafts publish nothing. | `internal/hostruntime/service.go` |
| S7 | Only the coordinator can call homonto's runtime tools, the GitHub draft tools included ([ADR 0099](../adr/0099-keep-github-draft-tools-with-the-coordinator.md)). | OpenCode plugin (`v2.ts`, checked by the plugin test in `internal/projection`), `internal/agentfm`, Claude Code hook |
| S8 | An agent cannot use a capability its intent lacks: read-only agents cannot edit; agents without shell, network, dialogs or workers cannot use them. | `internal/agentfm`, Claude Code hook |
| S9 | An agent's shell commands follow its rules, last match wins; the profile's protected asks and denies come after your `bash_allow_add` entries, so an addition never unlocks them. | `internal/agentfm`, Claude Code hook |
| S10 | Outside the project an agent reaches only the declared repositories and worktrees, installed skills and workflow records; writers never edit workflow records. | `internal/adapter/baseadapter`, Claude Code hook |
| S11 | An agent dispatches only the workers on its spawn list. | `internal/agentfm`, Claude Code hook |
| S12 | A worker's refused permission reaches the coordinator once and is never run again by homonto. | `internal/hostruntime/handback.go` |
| S13 | Injected context is bounded, labeled as untrusted data and grants no authorization. | `internal/hostruntime/context.go` |
| S14 | Projection never reads, rewrites or removes your own entries: other MCP servers, plugins, settings (your permissions and hooks beside homonto's in Claude Code's project settings, [ADR 0102](../adr/0102-track-claude-project-settings-by-value.md)), local settings and foreign files at link destinations. | `internal/integrations` (`claude/settingscodec.go`), `internal/adapter` |
| S15 | `plan` never resolves or prints a secret; state stores only the token and a hash; a missing secret aborts apply before any write. | `internal/secret`, apply ([ADR 0002](../adr/0002-secrets-referenced-never-stored.md)) |
| S16 | A remote source is written only after its content matches the pinned digest; any failure writes nothing. | `internal/remote` ([ADR 0013](../adr/0013-remote-source-trust-boundary.md)) |

## Plan

Each step is its own PR and leaves the suite green.

1. **Lanes and inventory (done).** `test/lanes.txt` assigns every test file
   to a lane and marks the 19 phrase-check files; `test/lanes` checks it and
   runs a lane; CI runs `scripts/pr-static.sh` and the four PR lanes in
   parallel on pull requests and `scripts/gate.sh` on pushes to `main`.
2. **Safety (done).** `test/safety` attacks every guarantee on both harnesses:
   publication through the draft service, agent limits on the agents a real
   config projects (OpenCode's rendered permissions, Claude Code's hook),
   handback, context, foreign content, secrets and remote sources.
   `task lanes-check` fails when a guarantee has no `TestS<n>_` test or a test
   names an unknown one. Older tests that only repeated these were deleted;
   the rest of the safety-lane files in `internal/` test finer mechanics and
   stay.
3. **Projection (done).** `test/projection` holds golden trees for OpenCode
   only, Claude Code only, both, each package (`onto`, `to`, `no`, `h`, loose
   skills), homonto's own plugins, foreign content, sibling repositories, a
   scope change and a harness removal, plus the refusal table. The Go tests
   that only repeated a golden were deleted, `homonto-expanded` left the
   Docker suites, and the other suites keep only what goes through the CLI
   (doctor, status, init, the engine binaries' gates).
4. **Engine (done).** `test/engine`: crash at every write of the onto (full and
   abandon), `to` and conversion lifecycles, a model check per
   engine, and one example per workflow. Fixing what it found is
   [ADR 0100](../adr/0100-recover-workflow-commands-from-a-crash-at-any-write.md).
   The gate and lifecycle tests the model check covers were deleted, and the
   onto and `to` lifecycle suites left `test/docker`.
5. **Compat (done).** `test/compat` with the latest harnesses and the fake
   model replaces `test/e2e` and every Docker suite but the release-packaging
   smoke; their other checks moved into the projection and engine lanes
   (the schema-2 workspace walk-through is an engine example).
6. **Evals (first scenarios done).** `test/evals`: a worker stops at a denied
   push and at a denied record edit, and an implementer leaves the commit to
   the coordinator. They replaced the workers' half of
   `TestWorkersReturnPermissionBlocks` and the implementers' "Do not commit"
   phrase checks. Each further phrase check goes when a scenario covers it.

Only their offline checks run in CI: `scripts/pr-static.sh` compiles both
tagged packages and runs the status relay, the scoring checks and the model
guard. The lanes themselves stay out: a person runs them, after catalog
changes and before a release.
