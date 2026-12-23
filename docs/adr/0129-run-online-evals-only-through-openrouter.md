# Run online evals only through OpenRouter

- **Status:** Partially superseded by 0130 (local provider selection)
- **Date:** 2026-12-23

## Context

Live Claude Code and Antigravity runs are unavailable in our test environment.
An anonymous OpenCode model also makes the provider and quota implicit.

## Decision

Run the manual real-model lane of ADR 0098 on OpenCode only. Require an
explicit OpenRouter model and API key. Keep compatibility checks offline for
all harnesses, with a scripted model or projected local commands.

## Consequences

Online runs may cost money. Their rates describe only the chosen OpenCode
and model combination. Offline tests still exercise Claude Code and
Antigravity integrations but cannot establish their real-model behavior.
