# Describe snapshot effects at the adapter boundary

- **Status:** Accepted
- **Date:** 2026-12-27

## Context

A new plugin namespace was invisible to undo. The journal restored state while leaving the plugin installed.

## Decision

Adapters classify changes by their reversible effect. Reject unknown effects before preparing even the first catalog. Keep historical state keys and journal decoding independent of the current layout.

## Consequences

A new kind must identify its checkpoint strategy and exercise it against disk. Shared entries need semantic checkpoints; copying the surrounding document would overwrite unrelated settings.
