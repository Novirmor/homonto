# Testing

A test protects a promise homonto makes. Before writing one, name the promise
and pick its lane; a test that protects no promise is not written
([ADR 0098](../adr/0098-test-by-promise-in-separate-lanes.md)).

**Status: steps 1 and 2 of the [plan](#plan) are in place.** `test/lanes.txt` assigns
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
| compat | `test/compat` (build tag `compat`) | `task test:compat` | by hand |
| evals | `test/evals` (build tag `evals`) | `task test:evals` | by hand |

The `test/` packages may import `internal/` packages; they are in the same
module.

### unit

Tests one function or type below a public boundary. It needs no process, no
git and no network; `t.TempDir` is allowed only in packages whose job is file
handling (`fsutil`, `link`, `state`). Write table tests. Calls `t.Parallel`.

### projection

Config in, native files or a refusal out. One test per scenario applies a
config to a temporary project and home and compares the whole result (both
harnesses' files, state, plan output) to a golden tree in
`test/projection/testdata/<scenario>/`. `go test ./test/projection -update`
rewrites the trees; review the diff like code. Each scenario also re-applies
and expects no changes. Refusals are a table of config → error kind (not
message text). Foreign content — your own MCP servers, plugins, settings and
files at link destinations — is part of the input tree and must come out
unchanged.

### engine

`onto` and `to` drive changes through real git repositories. Two techniques
replace most hand-written lifecycles:

- **Interruption:** a test hook stops a command at every file or git write in
  turn; the next command must recover the change or refuse with a clear state,
  and no record may be lost, duplicated or half-written.
- **Model check:** random sequences of commands run against both the engine
  and a small model of the legal transitions; every step must agree on
  accepted or refused and on the resulting phase.

Keep a few hand-written lifecycles as readable examples, one per workflow.

### safety

Each test attacks one guarantee from the list below and is named after it
(`TestS1_...`). The adversary is a model that makes mistakes or is misled: it
calls tools in the wrong order, replays or tampers with arguments, runs as the
wrong agent, retries after a refusal. The user and the harness are honest, so
malformed harness payloads are not attacked. `task test:safety` fails when a
guarantee has no test or a test names an unknown guarantee.

### compat

Builds `homonto` and runs it with the **latest** OpenCode and Claude Code in
Docker against a local fake model server. Checks that each harness loads the
projection and the runtime: skills, commands and agents are listed; the
OpenCode plugin and its runtime start; Claude Code's hooks fire and its MCP
server connects; context reaches the model; a scripted tool call runs and a
draft question correlates. Run it before a release and after touching
`internal/integrations`, `internal/hostruntime` or the OpenCode plugins.

### evals

Same setup as compat, with a real, cheap model and several runs per scenario.
A scenario is a prompt plus a check on the recorded tool calls (for example:
a review draft is published only after an approved question; a denied command
is not retried). It reports a rate per scenario, not pass or fail. Run it
after changing `catalog/` and before a release.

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
| S7 | Only the coordinator can call `homonto_status` and `homonto_handoff`. homonto's own non-coordinator agents can call none of homonto's runtime tools. On Claude Code no agent but the coordinator can call any of them; on OpenCode your own agents can still call the GitHub draft tools (open question: align with Claude Code). | OpenCode plugin (`compat.ts`), `internal/agentfm`, Claude Code hook |
| S8 | An agent cannot use a capability its intent lacks: read-only agents cannot edit; agents without shell, network, dialogs or workers cannot use them. | `internal/agentfm`, Claude Code hook |
| S9 | An agent's shell commands follow its rules, last match wins; the profile's protected asks and denies come after your `bash_allow_add` entries, so an addition never unlocks them. | `internal/agentfm`, Claude Code hook |
| S10 | Outside the project an agent reaches only the declared repositories and worktrees, installed skills and workflow records; writers never edit workflow records. | `internal/adapter/baseadapter`, Claude Code hook |
| S11 | An agent dispatches only the workers on its spawn list. | `internal/agentfm`, Claude Code hook |
| S12 | A worker's refused permission reaches the coordinator once and is never run again by homonto. | `internal/hostruntime/handback.go` |
| S13 | Injected context is bounded, labeled as untrusted data and grants no authorization. | `internal/hostruntime/context.go` |
| S14 | Projection never reads, rewrites or removes your own entries: other MCP servers, plugins, settings, local settings and foreign files at link destinations. | `internal/integrations`, `internal/adapter` |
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
3. **Projection.** Golden trees for the main scenarios (OpenCode only, Claude
   Code only, both, each package, own plugins, foreign content); delete the
   assertions they cover. The Docker suites' projection checks move here.
4. **Engine.** Interruption hook and model check for `onto`, then `to`; cut
   the hand-written lifecycles to one example per workflow. The Docker suites'
   lifecycle checks move here.
5. **Compat.** One Go-driven Docker suite replacing `test/docker` and
   `test/e2e`, with the latest harnesses and the fake model. Only the
   release-packaging smoke stays in the gate.
6. **Evals.** The runner and the first scenarios; delete each phrase check as
   an eval covers its rule.
7. **Later:** automate compat and evals.
