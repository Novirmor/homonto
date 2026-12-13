# Read project context instead of owning tracker providers

- **Status:** Partially superseded by 0109 (GitHub-only scope of h)
- **Date:** 2026-12-09

## Context

Generic skills need project terminology and ticket references, but concrete
hosting workflows and harness integrations have different responsibilities.
A configurable tracker-provider subsystem would duplicate capabilities the
harness or user already supplies.

## Decision

Use optional user-owned Markdown context referenced from project agent
instructions, with conventional domain, issue-tracker and triage files
described in the [project context guide](../guides/project-context.md).
Independent skills consume relevant context without requiring an engine or
tracker provider. Missing context is handled without guessing a provider or
installing tools. The native `h` workflow remains GitHub-only.

## Consequences

Homonto never projects, prunes or interprets these context documents as
configuration. Skills and future experts can use them with existing tools;
projects supply their own references and permissions. There is no promise of
native support for other trackers or harnesses.
