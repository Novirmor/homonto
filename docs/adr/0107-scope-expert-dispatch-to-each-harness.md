# Scope expert dispatch to each harness

- **Status:** Accepted
- **Date:** 2026-12-13

## Context

One project may use different specialists in OpenCode and Claude Code. The
coordinator's static list names workers from absent engines and cannot name
local or native experts. Generating one inventory in a shared skill would
advertise agents in a harness where the user did not select them.

## Decision

Resolve `[experts.*]` for each harness. Render the inventory into its
`homonto` coordinator and derive dispatch permissions from installed builtin
workers, validated expert roles and explicit native agent IDs. Recompute both
when names, targets or metadata change.

Managed packages (`builtin:`, `local:` and digest-pinned `remote:`) declare
a skill, analyst and reviewer. Validate their advisory roles before granting
workspace read access. `external:` references grant dispatch by exact ID;
homonto neither installs nor tunes those agents or their native skills.

An expert-only workspace needs the coordinator, not a workflow server. On
Claude Code select the coordinator and install the policy hook independently
of the workflow runtime. Keep the existing project settings conflict rules.

## Consequences

The two harnesses can share skill content while enforcing different agent
lists. A new worker needs an installation or explicit reference to be
dispatchable. A native reference can be missing at invocation; the caller
must check availability and report any missing review. The advisory boundary
in [ADR 0106](0106-keep-domain-experts-advisory.md) does not constrain the
native permissions a user gave an external agent.
