# Verify interrupted writes before removal

- **Status:** Accepted
- **Date:** 2026-12-13

## Context

Under ADR 0100, `to new` could delete a tracked `.homonto-123` from an
unrelated archive. Skipping archives would leave debris when `onto` updates
archived state.

## Decision

Give control-plane writes a distinct temporary name containing the intended
payload's SHA-256. Under the writer lock, remove only regular files matching
both the name and digest. In a Git worktree, check the index first and
preserve tracked files. Leave ordinary atomic writes out of this protocol.

## Consequences

Retry cleans up a complete write interrupted before rename. A partial write,
an edited file or a legacy temporary name may need manual inspection. We
accept that cost because we cannot tell those files from user content.
