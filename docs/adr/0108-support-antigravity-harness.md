# Support Antigravity as a native harness

- **Status:** Accepted
- **Date:** 2026-12-13
- **Design:** [`docs/harness-architecture.md`](../harness-architecture.md)

## Context

ADR 0082 proposed starting at the projection tier. `agy` loads project
plugins, but its MCP calls carry no conversation ID and several conversations
can share a server. Its [hooks](https://antigravity.google/docs/hooks/) expose
conversation identity and argument replacement. Child hooks need not name
the worker role.

## Decision

Antigravity ships as an experimental harness (`harnesses = ["antigravity"]`) running on the shared Go workflow runtime (`internal/hostruntime`):

- Project `.agents/plugins/homonto/` with static agents, commands as plugin
  skills, coordinator rules and hooks. Only workflow packages need MCP.
  Check whole-file ownership before changing or pruning plugin documents.
- A process lock protects the config socket. `PreToolUse` adds a short-lived,
  single-use token bound to the conversation, tool and arguments. Calls can
  arrive out of order or be abandoned without changing another call's owner.
- Match `ask_question` to the pending draft by conversation, exact questions
  and call ID. Use the structured post-tool result; only when the field is
  absent can one unambiguous transcript record with that exact ID supply it.
- Render native tool lists. Reject dynamic redefinitions, check every
  dispatch target against the installed inventory (ADR 0107), and restrict
  unidentified child roles to project reads and messaging.

## Consequences

Only one MCP server can bind each configuration. Missing hook correlation
blocks the call. A child without role metadata cannot act as a writer.
`agy plugin validate` and the projected hook-to-MCP test check the offline
contract; they do not establish workflow-tier compatibility with a live model.
