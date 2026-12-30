# Pin an explicit base for `no` worktrees

- **Status:** Accepted
- **Date:** 2026-12-30

## Context

A `no` task allocated from the source's current HEAD even when the caller had
already updated a different local branch. Switching the source checkout to the
intended base can disturb unrelated work.

## Decision

Accept an optional `--base alias=branch` for each selected `no` repository with
worktree isolation. Resolve a literal local branch and save its name and commit
before allocating, as separate integration target and diff anchor. An existing
checkout keeps its current branch, and onto/to still use their native anchors.

## Consequences

Allocation and retries use the saved commit even if the branch moves. With no
explicit base, new allocations still start from the source's current HEAD.
Creation stays local; callers can pull explicitly when they need a fresh tip.
