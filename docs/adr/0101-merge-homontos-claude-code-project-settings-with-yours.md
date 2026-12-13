# Merge homonto's Claude Code project settings with yours

- **Status:** Partially superseded by 0102 (entry ownership and scalar conflicts)
- **Date:** 2026-12-12
- **Amends:** [0095](0095-support-claude-code-as-an-experimental-harness.md)
  (homonto owned its project-settings keys whole)

## Context

ADR 0095 made homonto the owner of whole keys in the config root's
`.claude/settings.json`: `permissions.allow`, `ask` and `deny`, each
`hooks.<event>`, `enabledMcpjsonServers`, `agent` and `statusLine`. Your own
rules were to go in `settings.local.json`. The projection lane's foreign-content
golden showed what that means for a project that already has a
`settings.json`: apply replaced your own permissions, a protective deny among
them, and your own hooks, and the plan showed the old values only as
`«secret»`. Safety guarantee S14 says projection never rewrites or removes your
own settings.

## Decision

In the lists homonto adds to — the three permission lists, each hook event and
`enabledMcpjsonServers` — homonto manages only its own entries and merges them
with yours. Its entries are recognized by what they are: hook groups whose
commands all run `homonto runtime …`, permissions naming `mcp__homonto__…` or
`Bash(homonto runtime…`, and the `homonto` server. Apply keeps your entries and
puts homonto's after them; a changed homonto entry replaces only homonto's old
one; removal takes out only homonto's and drops a list it leaves empty. Plan,
state and drift see only homonto's entries. `agent` and `statusLine` are single
values and stay homonto's; the status line already runs your user-level status
line first.

## Consequences

S14 holds in the project's Claude Code settings too, and the projection golden
and the S14 safety test pin it. An entry you write that looks like homonto's (a
`homonto runtime` hook, an `mcp__homonto__` permission) is treated as homonto's.
`settings.local.json` stays the place for rules you do not want in the shared
file, but it is no longer required.
