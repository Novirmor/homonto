# Assemble pending evidence in onto

- **Status:** Accepted
- **Date:** 2026-12-18

## Context

Sharing a verification draft reduced duplicate prompts, but the coordinator
still transcribed Git identities, scenarios, patches and command results.
The hash-only evidence sidecar cannot reconstruct literal output.

## Decision

`onto evidence pack` prints a pending Markdown draft for the selected source
checkouts. The caller can include committed diffs and feed previously captured
observations on stdin. Require matching candidate OIDs. Keep execution and
judgment with the coordinator, and persistence with the existing report and
receipt commands.

## Consequences

The draft is read-only CLI output. The coordinator must verify provenance and
decide which material is safe to share. Missing or stale evidence cannot be
recovered from hashes. A draft grants no authority to advance.
