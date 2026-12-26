# Agent models and permissions

An agent is a Markdown file with YAML frontmatter that homonto installs in your
assistant's agent directory. The config calls it a **subagent**. This page covers
declaring them, the file format, how homonto renders permissions, and what the
shipped agents are allowed to do. What each shipped agent is *for* is in the
[catalog](catalog.md#subagents).

## Declaring

```toml
# A catalog agent under its own name (also installable via a package)
[subagents.onto-reviewer]
source = "builtin:onto-reviewer"
scope  = "project"
[subagents.onto-reviewer.opencode]
model = "anthropic/claude-opus-5-5"

# Your own agent: homonto/subagents/security-review.md, projected verbatim
[subagents.security-review]
source = "local:security-review"
mode   = "copy"                     # editable managed file instead of a link

# A pinned remote agent: the archive must contain reviewer.md at its root
[subagents.reviewer]
source = "remote:https://example.com/agents/reviewer.tar.gz"
digest = "sha256:<64 hex>"
```

| Field | Default | Notes |
|---|---|---|
| `source` | — | `builtin:<catalog-name>`, `local:<name>`, or `remote:<url>`. |
| `scope` | `project` | `project` → `.opencode/agent/<name>.md`; `user` → `~/.config/opencode/agent/<name>.md`. |
| `mode` | `link` | `link`: symlink to the source. `copy`: a real managed file. |
| `repo` | — | A `[repos]` alias (project scope only). |
| `digest` | — | Required for `remote:`. |
| `targets` | `harnesses` or `["opencode"]` | `"opencode"`, `"claude"` or both. Claude Code uses `.claude/agents/` or `~/.claude/agents/`. |

Packages install their own agents; never redeclare a package agent in a
`[subagents.<name>]` table with a `source`; the names collide. Tune it
instead (below).

### Link vs. copy

- **`link`:** The agent file is a symlink. Edits to the source are live.
  Apply never replaces a real file or a foreign symlink at the target; it
  reports a conflict.
- **`copy`:** The agent is written as a real file you may edit in place.
  Apply keeps it in sync, detects drift by content hash, and **backs your edit
  up to `<path>.bak`** before overwriting. Removing the declaration deletes
  the file.

## Models

Set [engine role defaults](configuration.md#engine-role-defaults) once per
assistant, then override only the fields that differ. A block without a
`source` tunes an installed agent.

For **Antigravity**, use the worker model's display name and a separate
`effort`. For example, to give `to` a different reviewer:

```toml
[subagents.engine.reviewer.antigravity]
model = "Gemini Carbon"
effort = "medium"

[subagents.engine.to.reviewer.antigravity]
model = "Gemini Neon"

[subagents.to-reviewer.antigravity]
effort = "high"
```

The `no` and `onto` reviewers use Gemini Carbon at medium effort. The `to`
reviewer inherits medium effort until the last block raises it to high.
With no skeptic overrides, `to-skeptic` also uses Gemini Neon at high effort.
See [Antigravity models](antigravity.md#models) for worker availability and
how `agy` selects the model at dispatch.

For **Claude Code**, agents inherit the session model unless you select a
model by role or [override it for an agent](claude-code.md#turn-it-on).

For **OpenCode 2**, every builtin agent needs a model, either inherited or
set explicitly:

```toml
[subagents.onto-skeptic.opencode]
model = "anthropic/claude-opus-5-5"
variant = "high"
steps = 120
```

Keep `model` and `variant` separate in TOML. OpenCode receives a single
`model: "anthropic/claude-opus-5-5#high"` in the generated file.
`steps` overrides the iteration budget and must be positive. OpenCode has
no effort setting; declaring one is an error.

`local:` and `remote:` agents are projected **verbatim** and may not carry
this block; put `model:` in the agent file's own frontmatter.

Agents bundled in managed [expert packages](experts.md), including local/remote
packages, are catalog-rendered. They require model routes on OpenCode and
inherit the session model by default on Claude Code. `external:` expert
references keep the native agent's own model and permissions.

## The agent file

```markdown
---
name: security-review
description: Use to audit a diff for injection, authz, and secret handling; returns ranked findings.
mode: subagent
model: anthropic/claude-opus-5-5
---

You are a security reviewer. Read the supplied diff …
```

When a frontmatter `name` is present it must match the installed name.

## The neutral `homonto:` block

Catalog agents describe their capabilities once, tool-neutrally, in a
`homonto:` frontmatter block. Apply replaces it with OpenCode's ordered
`permissions` list or [Claude Code's tool lists and hook policy](claude-code.md).
The link points to `<name>.opencode.md` or `<name>.claude.md` next to the
catalog source. Files without a `homonto:` block are projected unchanged.

```yaml
---
name: my-agent
description: …
mode: subagent
homonto:
  read_only: false     # true denies edits
  bash: true           # false denies shell and forbids shell rules
  bash_default: ask    # allow | ask — the shell baseline
  bash_allow: ["git status", "git diff *"]
  bash_ask:   ["git push *"]
  bash_deny:  ["onto bypass*"]
  network: true        # webfetch/websearch allow (false → deny)
  dialogs: false       # false denies questions
  spawn: []            # [] denies delegation; [a, b] allows only those
  primary: false       # true → mode: primary
  steps: 60
---
```

| Neutral field | Rendered OpenCode permission |
|---|---|
| `read_only: true` | Deny `edit` on `*` |
| `bash: false` | Deny `shell` on `*` |
| `bash_default: allow` | Allow `shell` by default without generic composition prompts |
| `bash_default: ask` (or omitted with rules present) | Ask for `shell` by default and guard compound commands |
| `bash_allow` | Command-pattern allows |
| `bash_allow_add` (config) | Exact allows appended after `bash_allow` |
| `bash_ask` | Protected asks, after all allows |
| `bash_deny` | Final denies |
| `network` | `webfetch` / `websearch` allow or deny (omitted → host default) |
| `dialogs` | Allow or deny `question` |
| `spawn` | Deny `subagent` on `*`, then allow the named agents |
| `primary` | `mode: primary` |
| `steps` | `steps:` |

The last matching rule wins. For example, `spawn: [audit]` adds these rules:

```yaml
permissions:
  - {action: subagent, resource: "*", effect: deny}
  - {action: subagent, resource: "audit", effect: allow}
```

Protected asks and final denies come **after** the allows
(including `bash_allow_add`), so nothing you add can override them. These are
command-pattern checks; they do not inspect what a script does.

## What the shipped agents may do

| Agent | Edit | Shell | Web | Asks user | Delegates | Steps |
|---|---|---|---|---|---|---|
| `homonto` (coordinator) | yes | allow, with protected asks | yes | yes | installed specialists and configured external experts | 1200 |
| `onto-implementer`, `to-implementer`, `no-implementer` | yes | allow, with asks and denies | yes | no | no | 300 |
| `safeguard_fallback` (optional) | yes | denied | yes | no | no | 300 |
| explorers, reviewers, skeptics, `h-analyst`, `h-review` | no | denied | yes | no | no | 120 |
| `no-reviewer` | no | denied | yes | no | no | 160 |
| `expert-*` analysts / reviewers | no | denied | yes | no | no | 180 / 160 |

### Coordinator

Trusted workspace shell: inspection, setup, cloning, builds, tests, scripts
(Python, Node, …), pipes, and chains run without prompts, including on
checked-out PR code. Local Git operations, ordinary pushes, raw `gh api`,
routine PR/issue publication, and CI reruns are allowed within the task's
authority and after required verification and draft approval.

These still **ask**: forced or deleting pushes, `--mirror`; `gh pr merge`,
issue delete/transfer/lock; release create/edit/delete/upload; workflow
run/enable/disable, run cancel/delete; repository create/delete/edit/archive/
rename; `rm -r`/`-f`, `sudo`, `doas`, `dd`, `mkfs`; `onto bypass`, `to bypass`,
and flag-first `onto -…` / `to -…` forms; `homonto snapshot undo|recover`,
`workspace recover`, `cache gc`, `worktree remove`. Closing a change
authorizes its cleanup, so `onto cleanup apply`, `to cleanup apply` and
`homonto workflow cleanup apply` are allowed. With
`[tooling] shell_proxy = "rtk"` it also gets an `rtk *` allow, with the
protected asks still applied after it.

### Implementers

Same trusted baseline for building and testing within their assigned
repository. **Asked:** destructive commands (`rm -r/-f`, `sudo`, `dd`, …) and
history-rewriting or work-discarding Git (`reset`, `clean`, `rebase`,
`commit --amend`, `checkout -- …`/`-f`/`.`, `restore`, `branch -d/-D`,
`worktree remove/prune`). **Denied:** `onto`, `to`, `homonto` (engine state
is the coordinator's), any `git push`, `gh api`, and every `gh` command that
publishes or administers (PR/issue comment, create, review, edit, close, merge;
releases; workflow runs; repository admin).

### Model safeguard retry

To give `homonto` a second opinion when a worker hits a model safeguard,
add one fallback to `homonto.toml` alongside your existing coordinator.
For OpenCode, choose the model that should reassess the work:

```toml
[subagents.safeguard_fallback]
source = "builtin:safeguard_fallback"
targets = ["opencode"]

[subagents.safeguard_fallback.opencode]
model = "provider/model"
variant = "high" # optional; choose a variant the model supports
```

Run `homonto apply`. Only the selected assistant gets the retry instructions.
Every model safeguard takes the same route, in three attempts:

1. The original worker.
2. An automatic reassessment. The coordinator sends the original request,
   the refusal, project context and partial results to a fresh worker, which
   checks whether the block was a false positive and may finish the same
   assignment.
3. After your clarification, if the second attempt still needs context. The
   coordinator opens a dialog explaining what stopped and which detail
   matters. Clarify the request or narrow its scope. The same configured
   model and variant apply. The worker checks your answer against the code,
   tests and actual inputs.

The coordinator runs the checks after each attempt and resumes the
interrupted flow at the blocked step. Dismissing the dialog or just saying
“try again” does not start a third attempt.

With the homonto runtime enabled, `homonto_safeguard` records each attempt
before dispatch. The dialog's `[SF-…]` prefix links the answer to that task.
Check `homonto_status` or the OpenCode status panel for pending attempts.
The same session can recover its reservations after restart. A reserved
attempt may already have changed files: inspect them before continuing.

OpenCode 2 reports a worker's `content-filter` finish even if the worker
returns no text, and a structured `cyber_policy` code is reported in its
place when the provider sends one. The code only labels the case. For a
policy block the second attempt also states who authorized the work, who
owns the repository and its purpose. On Claude Code and Antigravity the
coordinator needs an explicit block report from the worker. All three
runtimes correlate the native dialog. Without the homonto runtime, only the
conversation tracks retries. `/no` uses the current agent, so run it in
`homonto` to use this route. User refusals, denied tools, failed checks and
engine checks follow their usual handling.

#### Provider errors and retries

The homonto runtime sees assistant events, not every provider response. It
does not retry HTTP requests. Let the client handle transient errors with a
bounded delay and attempt count. After an interrupted stream, check what the
worker already changed before continuing.

| Provider | Transient examples for the client | Cases requiring a different decision |
|---|---|---|
| [OpenAI](https://developers.openai.com/api/docs/guides/error-codes) | Rate-limit `429`, `500`, overload `503`; respect `Retry-After` and `x-should-retry` | Check `error.code`: billing and quota `429`s need account action. [Cybersecurity checks](https://developers.openai.com/api/docs/guides/safety-checks/cybersecurity) can restrict a request or access. |
| [Anthropic](https://platform.claude.com/docs/en/api/errors) | Rate limits, `500`, timeout `504`, overload `529` | A spend cap is not temporary throttling. A [refusal](https://platform.claude.com/docs/en/build-with-claude/handling-stop-reasons) is a model stop, not an HTTP timeout. |
| [Gemini](https://ai.google.dev/gemini-api/docs/troubleshooting) | Temporary `429`, `408` or `5xx` | Check quota and distinguish [safety stops](https://ai.google.dev/api/generate-content) from service errors. |
| [Amazon Bedrock](https://docs.aws.amazon.com/bedrock/latest/APIReference/API_runtime_InvokeModel.html) | Throttling, model not ready, service unavailable | The AWS SDK already retries `ModelNotReadyException`. Do not multiply attempts by restarting a worker. |

### Read-only specialists

OpenCode denies `edit`, `shell`, `question` and `subagent`. They can read
files and the web. They return findings, `Questions:`, and
`Evidence requests:`; the coordinator runs any probe they need. Because they
cannot change anything, the coordinator runs many at once.

### This is trust, not a sandbox

An allowed script or build can run arbitrary code with your files,
credentials, and network. Pattern rules cannot see inside scripts or
wrappers, and OpenCode may evaluate parsed commands separately. Saved OpenCode
approvals can satisfy an `ask` but never override a `deny`; homonto neither
imports nor deletes them. Shell permission is not publication authority: the
skills still require verification and explicit approval of shown review
drafts. For stricter execution in a local agent, use the assistant's native
permissions, for example a `shell` rule that asks by default followed by
specific exceptions.

## Repository and records access

When `[repos]` is declared, apply gives each builtin coordinator and
implementer an OpenCode `external_directory` rule: deny every external path
first, then allow the declared repositories, their namespaces under
`worktrees.dir`, and the selected skill roots. The coordinator and read-only
specialists can read engine records. Implementers are **denied** edits there,
even when records sit inside an allowed repository. Read-only specialists may
read declared paths. Custom agents receive no rules.

Records-edit denies are written relative to the projection's launch directory
for paths inside it (OpenCode V2 reports in-instance edits relative to it) and
absolute for paths outside. They cover paths the host reports for `edit`.
Implementers must never move files into records, even if a tool omits a
destination from its permission request.

OpenCode matches paths lexically, not through `realpath`, so a symlink in a
declared repository can lead outside it. Declare only trusted repositories.

## Lifecycle

- `plan` / `apply` create, update, and delete the projected agent.
- `status` reports drift (projected file changed) and pending (declaration
  changed).
- Removing the declaration prunes the projected file or link.
- `doctor` checks each agent's content and link.
- `explain subagent <name>` shows its origin and last change.

Remote agents follow the [remote source](remote-sources.md) pipeline: fetch,
validate, digest match, revocation check, cache. All of it happens before any write.
