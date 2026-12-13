# Recover workflow commands from a crash at any write

- **Status:** Partially superseded by 0103 (identifying interrupted writes)
- **Date:** 2026-12-12

## Context

The engine lane (ADR 0098) stops `onto` and `to` commands at each of their
writes in turn, as a crash would, and requires the next commands to carry
the change on to the same records as an uninterrupted run. Its first runs
found four ways a crash left a change stuck or wrong:

- `onto new` and `to new` created the change directory before its state
  file. A crash in between left a directory every later command refused,
  and a retried `new` reported the change as existing.
- An atomic write killed before its rename leaves a `.homonto-<n>` temp file.
  In a change directory it blocked onto's dirty-tree gate, which told the
  user to commit it, and `to` archived it with the change.
- A temp file in conversion staging travelled into the promoted change, so a
  later `onto demote` no longer recognized it as unchanged and lost the
  original `to` phase.
- A conversion stopped after installing its target kept its staging
  directory forever: the retry succeeded from the receipt but left it.

## Decision

- Every durable write of a workflow command goes through
  `internal/writepoint` (files, directories, renames, git commits and
  worktree changes). It has `os`'s signatures; only the engine lane arms it.
- `new` writes its scaffold first and the state file last. A directory with
  no state file and only empty scaffold and temp files is an interrupted
  `new`, and a retried `new` finishes it.
- Holding its workspace lock, an engine removes the temp files of
  interrupted atomic writes under its own tree. Conversion does the same in
  its staging under the change-name lock.
- When a retried conversion finds its receipt, it removes that operation's
  own staging if what is left is exactly what the run deletes next.

## Consequences

A crash at any write of the scripted `onto` and `to` lifecycles, including
promotion and demotion, is recovered by retrying the command; the engine lane
checks every write point on every PR. New writes in workflow code must use
`writepoint`, or the lane cannot stop at them. `fsutil.IsTemp` is the one
definition of a leftover temp file, and nothing outside a held lock deletes
one.
