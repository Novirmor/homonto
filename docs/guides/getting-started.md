# Install your first command

Add `/handoff` to a new Git repository, check what homonto wrote, then
remove it. In OpenCode, `/handoff` summarizes a conversation so another
agent can continue the work.

You need **Git** and the **[homonto CLI](installation.md#just-homonto)**.
Use a terminal in a directory where you can create a test repository.
You can check every step without installing OpenCode or choosing a model.

## 1. Create a test repository

```sh
mkdir homonto-demo
cd homonto-demo
git init
homonto init
```

Look for `homonto.toml`, `.gitignore` and `.env.example`. The template in
`homonto.toml` contains comments. You haven't installed any commands yet.

## 2. Declare one command

Open `homonto.toml` in your editor. Add this block at the end and save:

```toml
[commands.handoff]
source = "builtin:handoff"
scope = "project"
```

`builtin:handoff` selects the command that ships with `homonto`.
`project` keeps the command in this repository. OpenCode is the default
destination.

## 3. Preview the change

```sh
homonto plan
```

Look for a `+` next to `command.handoff`. Your path will differ:

```text
opencode:
  + command.handoff = …/.opencode/command/handoff.md -> ../../.homonto/catalog/commands/handoff.md
```

The command file doesn't exist yet. If you see `No changes` instead,
check that you saved the file in `homonto-demo` and that the three lines
you added don't start with `#`.

## 4. Install and verify

```sh
homonto apply
```

Check the destination, then type `y` at `Apply these changes? [y/N]`.
After `Applied.`, run:

```sh
homonto status
homonto plan
```

Expect `No drift.` and `No changes. Everything up to date.` The first
message means the installed command matches the last apply. The second
means the config has no pending changes.

To find the installed file, run:

```sh
homonto explain command handoff
```

Look for `source=builtin:handoff` and a `dst:` path ending in
`.opencode/command/handoff.md`.

**Optional:** Start OpenCode in `homonto-demo`. Ask it to describe the
files you created, then type `/handoff` in the session. Look for a
summary of what you did and what to do next. In this example you get the
handoff in the conversation.

## 5. Remove the command

Delete the three lines you added to `homonto.toml`, save, and preview:

```sh
homonto plan
```

This time you should see `- command.handoff`. Confirm the removal:

```sh
homonto apply
```

Type `y`, then run `homonto plan` again. Expect `No changes. Everything up
to date.` You can now delete the test repository.

## Next steps

- Learn [how homonto fits together](concepts.md): engines, `h` and experts.
- [Choose an engine](workflows.md) for your own repository.
- [Try `to` and `onto` in a terminal](compare-engines.md), without a model.
- [Fix install or apply problems](troubleshooting.md).
