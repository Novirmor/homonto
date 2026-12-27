# Harness architecture — design document

Status: **partly implemented.** The decision is
[ADR 0082](adr/0082-support-harnesses-natively-in-tiers.md). Claude Code ships
as a second adapter
([ADR 0095](adr/0095-support-claude-code-as-an-experimental-harness.md)), and
both harnesses run the one workflow runtime in the binary
([ADR 0097](adr/0097-run-opencodes-workflow-plugin-on-the-go-runtime.md));
capability declarations, tiers and capability-named doctrine are not built
yet. Antigravity (`agy`) is experimental ([ADR 0108](adr/0108-support-antigravity-harness.md)).
[Generic presets](guides/generic.md) share a single adapter and a portable
hook contract ([ADR 0144](adr/0144-keep-generic-hosts-declarative.md)).
They provide best-effort installation without assigning a workflow tier.
Codex is a design candidate. Where this document says
"verify", the capability has not been checked against a pinned harness
version and must be before that harness is assigned a tier.

## Principles

1. **OpenCode first.** OpenCode is the primary harness: every feature is
   designed, shipped, and verified there first. Other harnesses follow at
   their tier, and their gaps are handled in their adapters. OpenCode never
   waits for them and never loses a feature to them.
2. **Native in, native out.** A harness is configured in its own vocabulary
   and rendered in its own formats. There is no neutral config schema and no
   translation of one harness's settings into another's.
3. **Capabilities, not names.** Engines declare what they need; adapters
   declare what a pinned harness version provides. Support follows from the
   match.
4. **Fail closed.** A declaration a harness cannot render, or an engine whose
   needs a harness cannot meet, is a plan or selection error that names the
   gap. Nothing is dropped or approximated silently.
5. **One runtime, thin shims.** Workflow runtime logic lives once in the Go
   binary. A harness integration carries only what that harness needs to reach
   it.
6. **Stale support is worse than none.** The v0.13.0 removal happened because
   Claude Code and Codex projections outlived the workflows they no longer ran.
   A harness keeps its tier only while its capability fixtures and end-to-end
   checks pass.

## Layers

```text
homonto.toml (per-harness native tables)
      │
      ▼
projector ──▶ registry ──▶ harness adapter ──────────────▶ native files
              │          ├─ capability declaration      (config, agents,
              │          ├─ renderers: agents, commands,  commands, hooks,
              │          │   permissions, hooks/plugins   plugins)
              │          └─ runtime shim
              ▼
       homonto runtime core (status, handoff, GitHub drafts,
       permission handback) ── exposed to every harness over MCP
```

### Configuration

Each harness owns its tables. Today's OpenCode keys (`[settings.opencode]`,
`[tui.opencode]`, `[plugins.opencode.*]`, `[integrations.opencode]`,
`[subagents.<agent>.opencode]`) are the pattern: a harness `<h>` gets
`[settings.<h>]`, `[subagents.<agent>.<h>]` for its model route, and so on,
holding values in that harness's own spelling. homonto validates them against
that harness's schema and never maps them across harnesses.

Content that is the same file on every harness is not configuration and is not
translated: a skill is a `SKILL.md` directory on all four harnesses, so the
adapter links or copies it to the harness's skill location as-is. How shared
declarations such as `[skills]` and `[commands]` select their
target harnesses is an open question below.

### Harness adapter

One package per harness under `internal/integrations/<harness>`, registered in `internal/adapter/registry`. It
implements the existing `Adapter` and `Describer` interfaces on the shared
projection control flow (ADR 0014), and adds:

- **A capability declaration** for a pinned harness version (next section).
- **Renderers** from homonto's catalog sources to native files. The catalog's
  agent sources keep their `homonto:` intent block (read-only, shell rules,
  network, dialogs, spawn list), and each adapter renders it to that harness's
  agent format, as `internal/agentfm` does for OpenCode today. Commands, hooks,
  and plugins render the same way. An intent a harness cannot express fails the
  render. It is not weakened.
- **A runtime shim** (see Runtime).
- **Conformance and fixtures.** The shared conformance suite, plus pinned
  real-format fixtures for each native file and event shape, in the same way the
  OpenCode permission events are pinned today.

### Capability declaration

Each adapter declares, per pinned version, what the harness provides:

| Capability | Meaning |
|---|---|
| `skills` | Loads `SKILL.md` directories |
| `commands` | User-invocable slash commands that route to an agent |
| `subagents` | Defined agents the coordinator can dispatch, with fresh context |
| `agent-tool-limits` | Per-agent tool/permission limits the harness enforces (not just instructions) |
| `shell-rules` | Per-command shell allow/ask/deny the harness enforces |
| `question-dialog` | A structured native tool for asking the user |
| `context-hooks` | Inject context at session start and at compaction |
| `permission-events` | Observe asked/answered/rejected permission prompts, per session |
| `mcp` | Runs configured MCP servers |
| `status-ui` | A surface for workflow status (optional everywhere) |

### Tiers

An engine lists the capabilities it requires; a harness's tier is the
highest tier whose requirements it meets.

| Tier | Runs | Requires |
|---|---|---|
| **Workflow** | onto, to, no, h | `skills`, `commands`, `subagents`, `agent-tool-limits`, `shell-rules`, `question-dialog`, `context-hooks`, `mcp` |
| **Lite** | to, no, and h review-only skills | `skills`, `subagents`, `question-dialog`, `mcp`; worker limits may be instruction-only and are reported as such |
| **Projection** | No workflows; config, skills, commands, and agents projected | The resources it renders |

Full onto's guarantees (read-only skeptics and reviewers, coordinator-only
publication and state) depend on `agent-tool-limits` and `shell-rules`, which
is why they gate the workflow tier. A harness that enforces those guarantees
only through instructions cannot honestly run full onto. `homonto doctor`
reports each harness's tier and which guarantees are enforced or
instruction-only.

## Known harness capabilities

Starting points from current documentation, to be verified against pinned
versions before any tier is assigned.

| Capability | OpenCode 2 | Claude Code | Codex | Antigravity |
|---|---|---|---|---|
| Native config | `opencode.jsonc`, `cli.json` | `settings.json`, `.mcp.json` | `config.toml` | `config.json`, `.agents/plugins/homonto/` |
| `skills` | yes | yes | yes (`SKILL.md`) | yes (`.agents/skills/`, `~/.gemini/config/skills/`) |
| `commands` | yes | yes | verify | plugin skills (`.agents/plugins/homonto/skills/`) |
| `subagents` | yes (Markdown) | yes (`.claude/agents/`) | yes (TOML in `.codex/agents/`) | static Markdown agents, `invoke_subagent` |
| `agent-tool-limits` | yes (per-agent `permission`) | yes (per-agent tools, settings permissions) | coarse (per-agent sandbox policy) — verify | native `tools` and `PreToolUse`; unidentified child roles are read-only |
| `shell-rules` | yes (allow/ask/deny patterns) | yes (allow/ask/deny rules) | verify (approval policy) | yes (`PreToolUse` `run_command` rules) |
| `question-dialog` | yes (`question`) | yes (`AskUserQuestion`) | verify | yes (`ask_question`) |
| `context-hooks` | yes (plugin hooks) | yes (`SessionStart`, `PreCompact`) | yes (`SessionStart`, `PreCompact`) | yes (`SessionStart`, `PreInvocation`, `Stop`) |
| `permission-events` | yes (plugin events) | yes (`PermissionRequest` hook) | yes (`PermissionRequest` hook) | no (not reported separately) |
| `mcp` | yes | yes | yes | yes (`mcp_config.json` in plugin) |
| Expected tier | Workflow (today) | Workflow | Lite, Workflow if limits hold | Experimental projection; verify live workflow |

## Runtime

The workflow runtime lives once, in Go (`internal/hostruntime`): the
coordinator-only `homonto_status` and `homonto_handoff` tools, the GitHub
draft/approve/publish lifecycle, the context text and continuation policy,
the worker permission handback (ADR 0077) and the idle notifications.

- **Claude Code** reaches it as an MCP server (`homonto runtime mcp`) plus
  hook commands (`homonto runtime hook`) that relay events over a per-session
  socket. Claude Code has no in-process plugins, so this is its only shape.
- **OpenCode** reaches it through its `homonto-workflow` plugin, which starts
  one `homonto runtime opencode` process and relays tool calls, events and
  permission requests over JSON-RPC on stdio. The plugin keeps what needs
  OpenCode's API: the binding and workspace checks, the coordinator-only
  rule, OpenCode's permission service and the panel. It does not use MCP
  because OpenCode's MCP calls carry no session, and drafts are per session.
- **Antigravity** runs the MCP server and hooks with `--harness antigravity`.
  One server owns the config socket. The hook binds each MCP call to its
  conversation using a single-use token in the argument overwrite.
- **Approval stays native.** Publication approval uses the harness's
  `question-dialog`; the core renders and correlates each harness's dialect
  and never invents its own approval channel.

## Doctrine

The catalog's skills and agents currently name OpenCode's tools directly. To
run on a second workflow-tier harness, they name capabilities instead ("ask
through the harness's native question dialog", "dispatch the worker"). Apply
generates a per-harness `references/harness.md`, like the generated
`workspace.md`, mapping each capability to that harness's actual tool and
saying which guarantees are enforced there. Engine selection reads the tier,
refuses an engine the harness cannot run, and says why.

## Lessons from v0.13.0

- Projection support is cheap; workflow support is the cost. A harness ships at
  the tier its runtime and doctrine actually reach, never at the tier its
  config projection suggests.
- Each tier needs a live check: capability fixtures in unit tests and, for the
  workflow tier, a real-tool run in the end-to-end matrix. A harness whose
  checks are not maintained drops a tier, not into silent staleness.

## Implementation order (when implementation starts)

Each step ships on OpenCode first; a later harness picks it up when its adapter
reaches that tier.

1. Extract the runtime core from the OpenCode plugin into the binary, keeping
   OpenCode behavior identical (done: ADR 0095 for Claude Code, ADR 0097 for
   OpenCode).
2. Make the catalog doctrine capability-named, with the generated
   `references/harness.md` for OpenCode, and capability requirements on engines.
3. Add the capability declaration and tier reporting to the adapter contract
   and `homonto doctor`.
4. Claude Code adapter, aimed at the workflow tier.
5. Codex adapter, at lite tier until its agent limits are verified.
6. Antigravity adapter at projection tier, after its file paths and
   capabilities are verified.

## Open questions

- **Targeting shared declarations.** Do `[skills]` and `[commands]`
  apply to every enabled harness, or does each name its harnesses? And how is a
  harness enabled: an explicit table, or the presence of its native tables?
- **Scope per harness.** Project versus user scope differs (`.claude/` versus
  `~/.claude/`, `.agents/` versus `~/.gemini/`). Does each adapter map homonto's
  `scope` values to its own locations, or are scopes declared natively?
- **Shared instruction files.** Several harnesses read `AGENTS.md`. If homonto
  ever manages it, which adapter owns it?
- **Version pinning.** How is the harness version detected, and what happens
  when it moves past the pinned fixtures: warn, or drop a tier?
