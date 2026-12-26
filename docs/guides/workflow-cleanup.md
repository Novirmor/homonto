# Clean up finished changes

When a `to` or `onto` change is over, its worktrees and scratch files are left
behind. An abandoned `onto` change also keeps its name reserved. Cleanup removes
those leftovers. It never touches active work, and it keeps archives and
branches.

The coordinator cleans up when it closes a change, without asking
([ADR 0086](../adr/0086-clean-up-at-close.md)). Follow this guide when you work
without an agent or when a safety check blocked the cleanup.

## Clean up a change

Run these from the directory containing `homonto.toml`. This example cleans up
an `onto` change; for `to`, use `to cleanup` with the same arguments.

1. Find the change and its identity:

   ```sh
   onto cleanup list
   ```

2. Preview the cleanup:

   ```sh
   onto cleanup preview old-change
   ```

   If several changes used that name, the preview asks you to choose. Add
   `--identity <identity>` from the list.

3. Apply it. The preview prints the exact command:

   ```sh
   onto cleanup apply old-change --identity <identity> --yes
   ```

`--yes` confirms the command. It doesn't override any safety check.

To see both engines in one list, run `homonto workflow cleanup list --json`.
From another directory, add `--dir <path>` to `onto` and `to`, or
`--config <path>/homonto.toml` to `homonto`.

## Read the status

| Status | Meaning | What to do |
|---|---|---|
| `ineligible` | The change is active, or its integration isn't recorded. | Finish it, or abandon it with its engine. |
| `blocked` | A safety check failed. | Fix the blocker shown, then preview again. |
| `cleanup-pending` | There is something to clean up. | Apply it. |
| `cleanup-complete` | Nothing is left. | Nothing. |

Common blockers:

- The change's record has uncommitted files. Commit them.
- A worktree has uncommitted or ignored files.
- A worktree's latest commit is neither integrated nor on its kept branch.
- Two changes share the name. Pass `--identity`.

## If cleanup was interrupted

Run the same `apply` command again with the same identity. homonto keeps a
receipt in `<workflow-root>/.workflow/cleanup/` and continues from there. If it
reports a pending checkpoint, run `homonto workspace recover` first.

If homonto [commits your records for you](workspaces.md#records-history-managed-mode),
it commits the cleanup too. Otherwise, commit the moved files yourself.

A cleaned-up change isn't necessarily merged. If you delivered it as a PR, its
branch stays until you delete it.

## Clean up after `no`

`no` keeps no task folder. If the task has
[registered checkouts](workspaces.md#workspace-tasks), run:

```sh
homonto workspace task cleanup <task> --yes
```

This removes its clean worktrees and the branches that are already integrated.

## Scratch

Cleanup deletes the change's own scratch folder, `<tmp>/<engine>/<change>/`, if
you declared [`[tmp]`](configuration.md#scratch-directory--tmp). If several
changes used the same name, it keeps the folder. To empty the
rest of the scratch directory:

```sh
homonto tmp clean          # preview
homonto tmp clean --yes    # remove
```

This keeps the folders of active and interrupted changes, and of any change
whose record can't be read. It removes everything else, including loose files.
If homonto can't list all changes, it removes nothing.
