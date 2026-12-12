# Keep the GitHub draft tools with the coordinator

- **Status:** Accepted
- **Date:** 2026-12-12
- **Supersedes:** [0059](0059-authorize-github-drafts-by-session-and-approval.md)
  (any agent OpenCode permits may use the GitHub draft tools)

## Context

ADR 0059 let any agent that OpenCode permits stage, inspect and publish GitHub
drafts, so custom agents and skills could finish an approved publication
without switching to the coordinator. Claude Code (ADR 0095) gave the same
tools to the coordinator alone: its hook denies them to every worker and to a
session running as another agent. With one runtime for both harnesses
(ADR 0097), the safety guarantees (ADR 0098) had to state the difference as an
exception.

## Decision

On every harness, only the configured coordinator may call homonto's runtime
tools, the GitHub draft tools included. OpenCode's plugin checks the
coordinator for every tool it registers, as Claude Code's hook already does.
Shipped worker agents stay denied in their rendered permissions.

## Consequences

Safety guarantee S7 holds the same way on both harnesses. A custom OpenCode
agent or skill can no longer publish a draft; it hands the publication to the
coordinator, which asks and publishes. Session identity, the correlated
question, expiry and the destination checks from ADR 0059 still apply.
