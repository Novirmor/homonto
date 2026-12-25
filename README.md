# homonto

Give your coding agents the same commands and review process in **OpenCode 2**,
**Claude Code** or **Antigravity** (experimental). Choose what to install in
`homonto.toml`, preview the file changes with `homonto plan`, then run
`homonto apply` in each checkout.

For example, type this in your coding assistant after installing `to`:

```text
/to Add a --json flag to the list command. Keep the default output unchanged.
```

You get a plan in `docs/tasks/`, implementation, a separate review and a
record of the checks. If you switch sessions, use `to status` in a terminal
to find the task and pick up the plan.

**[Install](#install)** · **[Try one command](docs/guides/getting-started.md)** ·
**[Choose a workflow](#choose-a-workflow)** · **[Browse the docs](https://novirmor.github.io/homonto/)** · **[Glossary](docs/guides/glossary.md)**

## Install

With [mise](https://mise.jdx.dev/) 2026.10.19 or newer, install the CLI:

```sh
mise use -g 'github:Novirmor/homonto[matching=homonto_]@latest'
homonto version
```

That gives you enough to [install `/handoff` in a test repository](docs/guides/getting-started.md).
You can follow the whole exercise without a model account.

For the `/to` example above, you also need the `to` executable. Use the
[two-binary mise config](docs/guides/installation.md#homonto-and-to)
or the [guided installer for Linux and macOS](docs/guides/installation.md#interactive-installer).
On Windows, use [PowerShell and the release ZIPs](docs/guides/installation.md#windows-powershell).

## Quick start

In a Git repository with `homonto` and `to` on `PATH`, run `homonto init`
to create the template. If the installer already configured `to`, skip to
the terminal commands below. Otherwise, choose one setup:

| Assistant | Setup |
|---|---|
| [OpenCode 2](docs/guides/opencode.md#quick-start) | Copy the [single-engine config](docs/guides/examples.md#5-solo-developer-on-to) into `homonto.toml`. Use model IDs from your provider. |
| [Claude Code](docs/guides/claude-code.md#turn-it-on) | Select `claude` and enable `to`. Workers can inherit the session model. |
| [Antigravity](docs/guides/antigravity.md#quick-start) | Select `antigravity` and enable `to`. Validate the plugin after applying. |

Review `homonto.toml`, then run these commands from its directory:

```sh
homonto plan
homonto apply
homonto status
```

Check the plan for the `to` command and agents. Confirm the changes at the
`apply` prompt. Expect `No drift.` from `status`. Start a new assistant
session in the repository and try the `/to` request above.

[Missing command or model error?](docs/guides/troubleshooting.md)

## Choose a workflow

| What do you need to keep? | Use | Example |
|---|---|---|
| A reviewed edit, with no task directory | [`no`](docs/guides/no-workflow.md) | `/no Fix the typo in the help text` |
| A plan you can resume and a verification record | [`to`](docs/guides/to-workflow.md) | `/to Add JSON output to the CLI` |
| A reviewed proposal, design, scenario evidence and integration record | [`onto`](docs/guides/onto-workflow.md) | `/onto Change the public pagination contract` |
| A design decision, a ticket or a GitHub PR review | [`h`](docs/guides/h-workflow.md) | `/h-grill How should pagination work?` |

`to` and `onto` each use a companion binary to track progress. `no` and
standalone `h` need just `homonto`. To implement a ticket with
`/h-resolve-ticket`, install an engine alongside `h`. To investigate a
failure before changing code, see [root cause analysis with `/h-rca`](docs/guides/h-workflow.md#root-cause-analysis)
(available since v0.42.0).

[Compare `to` and `onto` by hand](docs/guides/compare-engines.md) or
[see how the coordinator assigns work](docs/guides/workflows.md#who-does-what).

## Commands

| In a terminal | Use it to… |
|---|---|
| `homonto init` | Create the config template and ignore rules. |
| `homonto plan` | Preview additions, changes and removals. |
| `homonto apply --snapshot` | Save an [undo point](docs/guides/projection-and-state.md#snapshots-undoable-applies) before applying. |
| `homonto status` | Find pending configuration changes and edits made outside homonto. |
| `homonto explain command handoff` | Find the source and destination of a command. |
| `homonto doctor` | Check the environment and installed files. |
| `homonto update` | Refresh installed content after a binary upgrade. |

## Documentation

- [Documentation home](docs/guides/README.md) and [configurations by task](docs/guides/examples.md)
- [Configuration reference](docs/guides/configuration.md) and [built-in catalog](docs/guides/catalog.md)
- [CLI reference: homonto](docs/guides/cli-reference.md) · [onto](docs/guides/onto-reference.md) · [to](docs/guides/to-reference.md)
- [Team setup and CI](docs/guides/examples.md#20-ci-drift-check) · [Multiple repositories](docs/guides/workspaces.md)

## Scope and limits

- Keep your own skills and MCP servers in your assistant's native config.
  [How homonto tracks files](docs/guides/projection-and-state.md) explains
  what happens when you remove a declaration.
- OpenCode 2 workflow tools require the [background service](docs/guides/opencode.md#opencode-version).
  Rewriting `opencode.jsonc` drops comments. `[settings.opencode]` changes
  your global settings.
- Claude Code needs [project trust](docs/guides/claude-code.md#trust-the-config-root)
  to load hooks and start the project MCP server.
- Workflow permissions trust the workspace; they are not a sandbox.
  See [agent permissions](docs/guides/subagents.md) and [secrets](docs/guides/secrets.md).
- For scripts, [check which output stream to read](docs/guides/troubleshooting.md#scripting).

## Contributing

Start with [`AGENTS.md`](AGENTS.md). Run `task` to list developer tasks and
`task check` before pushing. We develop homonto directly on branches
([ADR 0023](docs/adr/0023-develop-directly-without-comet.md)) and verify
`onto` and `to` with conformance and end-to-end tests.

[Architecture decisions](docs/adr/) · [Release checklist](docs/release-checklist.md) ·
[Changelog](CHANGELOG.md) · [Preview the documentation site](docs/site/README.md)

## Acknowledgments

Thank you to [Matt Pocock](https://github.com/mattpocock) for sharing
[his skills](https://github.com/mattpocock/skills). His approach to asking
design questions and turning decisions into tickets inspired the
[`h` planning workflow](docs/guides/h-workflow.md#planning). The standalone
`grilling` and `handoff` skills are adapted from his MIT-licensed work.

## License

[MIT](LICENSE)
