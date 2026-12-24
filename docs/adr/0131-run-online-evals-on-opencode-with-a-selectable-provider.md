# Run online evals on OpenCode with a selectable provider

- **Status:** Accepted
- **Date:** 2026-12-23

## Context

Live Claude Code and Antigravity runs are unavailable in our test
environment, and an anonymous OpenCode model makes the provider and quota
implicit. Requiring OpenRouter, the first decision here, blocked local runs
for developers who already have a different provider, and the free OpenCode
quota can run out.

## Decision

Run the manual real-model lane of ADR 0098 on OpenCode only. Local runs
default to the free DeepSeek V4.1 Flash model on OpenCode; accept an explicit
provider/model instead. A key requires an explicit model so it never goes to a
provider chosen by default. Keep compatibility checks offline for all
harnesses, with a scripted model or projected local commands and with Docker
networking disabled.

## Consequences

Online runs may cost money. There is no automatic paid fallback on a quota
error: a run whose model never answered is an error, not a model score. Rates
describe only the chosen OpenCode and model combination, so compare them only
for the same harness and model; the report records both. Offline tests still
exercise Claude Code and Antigravity integrations but cannot establish their
real-model behavior.
