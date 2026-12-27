# Define a generic harness contract for host extensions

- **Status:** Partially superseded by [0144](0144-keep-generic-hosts-declarative.md) (preset scope and shared MCP files)
- **Date:** 2026-12-26

## Context

An extension can load project prompts and relay tool events without homonto
shipping a native adapter for its host. A directory layout alone tells us
nothing about whether that host can enforce a decision or correlate a reply.

## Decision

Offer `generic` as an explicit integration contract. Presets such as `pi`
select paths. The extension implements the [hook protocol](../guides/generic.md)
and starts the shared Go runtime. The generic server has its own socket per
config so it can run alongside Antigravity without sharing session state.

## Consequences

Extension authors can reuse policy evaluation and draft handling. They must
identify workers, honor hook decisions and preserve call IDs and arguments.
Testing projection and the protocol does not qualify a host for native
workflow support under [ADR 0082](0082-support-harnesses-natively-in-tiers.md).
