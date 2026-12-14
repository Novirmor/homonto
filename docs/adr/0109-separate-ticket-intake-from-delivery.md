# Separate ticket intake from delivery in h

- **Status:** Accepted
- **Date:** 2026-12-13

## Context

A team can keep tickets in Jira, code on GitHub and some work entirely
local. Requiring a GitHub issue for research or a PR for every fix couples
three decisions: where to read, where to work and where to deliver.

## Decision

`h-spike-issue` and `h-resolve-issue` use the project's Markdown conventions
and existing tools for ticket intake. Resolve matches the ticket to eligible
source aliases and follows the requested or recorded delivery policy:
verified local integration or a verified PR/MR. Without a policy, retain
GitHub PR delivery for native GitHub issues and ask once otherwise.
Engine selection, review, verification and receipt requirements still apply.

This supersedes only the GitHub-only scope of `h` in ADRs 0093 and 0094.
Keep one set of skills rather than a workflow per tracker or a registry of
tracker clients in Go.

## Consequences

Project instructions and tool access determine which tickets the coordinator
can read. Non-GitHub intake is read-only. Remote delivery needs authoritative
host evidence; an unsupported operation can block completion. Only GitHub has
native draft tools, PR review and continuation. No new tracker permissions,
credentials or configuration tables are installed.
