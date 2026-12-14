# Separate core projection from development engines

- **Status:** Partially superseded by 0109 (GitHub-only scope of h)
- **Date:** 2026-12-08

## Context

ADR 0067 separates engines from workflows, but the plan/apply package was
also called engine and the normalized package collection was called
frameworks. Neither name expressed its responsibility.

## Decision

Homonto core owns package resolution, projection, coordination and common
workspace contracts. Engines (`onto`, `to`, `no`) own development methods,
including their general skills and subagents. Workflows own concrete
processes; `h` remains GitHub-only. Integrations are exclusively harness
adapters. Independent skills are reusable across those components; user
tools and issue trackers remain bring-your-own. Future experts will compose
specialized subagents and skills without owning a development lifecycle.

Name the core plan/apply package `projection` and its main type `Projector`.
Use `Packages` for the internal union of workflows and engines. Keep the
existing public manifest format, projection locations, state formats and
binary names. Do not add a service or expert contract speculatively.

## Consequences

The core no longer uses engine to mean configuration projection. This is an
internal rename, not a user configuration migration. The harness boundary
and package resource ownership can be refined independently; the existing
workflow and engine behavior remain unchanged.
