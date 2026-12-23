# Let local evals use any OpenCode provider

- **Status:** Accepted
- **Date:** 2026-12-23

## Context

Requiring OpenRouter blocks local runs for developers who already have a
different provider. The free OpenCode quota can also run out.

## Decision

For manual local evals, default to the free DeepSeek V4.1 Flash model on
OpenCode. Accept an explicit provider/model instead. A key requires an
explicit model so it never goes to a provider chosen by default. Keep the
isolated OpenCode home and offline compatibility checks of ADR 0129.

## Consequences

Developers can use their existing provider. There is no automatic paid
fallback on quota errors. Compare rates only for the same harness and model;
the report records both.
