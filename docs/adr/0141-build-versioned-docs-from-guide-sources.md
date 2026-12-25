# Build versioned documentation from the guide sources

- **Status:** Accepted
- **Date:** 2026-12-25

## Context

Readers need search and a way to check instructions against their installed
CLI. The guides must still work in a checkout and on GitHub. Copying them
into a separate publishing tree would give maintainers two versions to edit.

## Decision

Build static HTML from `docs/guides/` with a Node tool confined to
`docs/site/`. Read the working tree and the three most recent stable Git
tags. Give each edition its own links and local search index. Publish the
generated files with GitHub Pages; keep the generated tree out of Git.

## Consequences

Users can search without sending queries to an external service. Publication
needs a clone with release tags, a separate npm lockfile and an explicit
navigation entry for each new guide. Historical guides retain their original
text, including omissions. If a guide is absent in another edition, the
version menu links to its earlier location or that edition's overview.
