# homonto

homonto sets up AI coding agents in **OpenCode 2**, **Claude Code** and
**Antigravity** (experimental). For **Kilo, Crush, Pi** and other hosts, use
a [generic preset](docs/guides/generic.md). List what you want in `homonto.toml`, preview
it with `homonto plan` and install it with `homonto apply`. Your team gets the
same setup in each checkout.

It ships with things to install:

- **Engines** change code: [`no`](docs/guides/no-workflow.md),
  [`to`](docs/guides/to-workflow.md) and [`onto`](docs/guides/onto-workflow.md)
  implement, test and review a change. They differ in how much they write down.
- **`h`** adds [commands for planning, tickets and GitHub PRs](docs/guides/h-workflow.md).
- **Experts** give [architecture, UI, database and security advice](docs/guides/experts.md).

For example, with the `to` engine installed, type this in your assistant:

```text
/to Add a --json flag to the list command. Keep the default output unchanged.
```

You get a plan in `docs/tasks/`, implementation, a separate review and a
record of the checks. If you switch sessions, use `to status` in a terminal
to find the task and pick up the plan.

**[Install](#install)** · **[Try one command](docs/guides/getting-started.md)** ·
**[Choose an engine](#choose-an-engine)** · **[Browse the docs](https://novirmor.github.io/homonto/)** · **[Glossary](docs/guides/glossary.md)**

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
| [OpenCode 2](docs/guides/opencode.md#quick-start) | Copy the [`to` config](docs/guides/examples.md#solo-developer-on-to) into `homonto.toml`. Use model IDs from your provider. |
| [Claude Code](docs/guides/claude-code.md#turn-it-on) | Select `claude` and enable `to`. Workers can inherit the session model. |
| [Antigravity](docs/guides/antigravity.md#quick-start) | Select `antigravity` and enable `to`. Validate the plugin after applying. |
| [Kilo, Crush, Pi and custom hosts](docs/guides/generic.md#quick-start) | Select `generic` and one preset. Run `homonto doctor` to check the installed files. |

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

## Choose an engine

| You want… | Engine | Example |
|---|---|---|
| A reviewed edit, finished in this session | [`no`](docs/guides/no-workflow.md) | `/no Fix the typo in the help text` |
| A plan you can resume | [`to`](docs/guides/to-workflow.md) | `/to Add JSON output to the CLI` |
| A record others can audit | [`onto`](docs/guides/onto-workflow.md) | `/onto Change the public pagination contract` |

If you're unsure, start with `to`. The `to` and `onto` engines each need the
binary of the same name; `no` needs only `homonto`.
[Compare the engines](docs/guides/workflows.md)

Not changing code? You don't need an engine to discuss a design with `/h-grill`,
[find a root cause](docs/guides/h-workflow.md#root-cause-analysis) with `/h-rca`
or review a PR with `/h-review-pr`. To implement a ticket with
`/h-resolve-ticket`, install `h` and an engine.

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

- [Documentation home](docs/guides/README.md) and [how homonto fits together](docs/guides/concepts.md)
- [Example configurations](docs/guides/examples.md)
- [Configuration reference](docs/guides/configuration.md) and [built-in catalog](docs/guides/catalog.md)
- [CLI reference: homonto](docs/guides/cli-reference.md) · [onto](docs/guides/onto-reference.md) · [to](docs/guides/to-reference.md)
- [Team setup and CI](docs/guides/examples.md#check-a-fresh-clone-in-ci) · [Multiple repositories](docs/guides/workspaces.md)

## Scope and limits

- Keep your own skills and MCP servers in your assistant's native config.
  [How homonto tracks files](docs/guides/projection-and-state.md) explains
  what happens when you remove a declaration.
- homonto's OpenCode 2 tools require the [background service](docs/guides/opencode.md#opencode-version).
  Rewriting `opencode.jsonc` drops comments. `[settings.opencode]` changes
  your global settings.
- Claude Code needs [project trust](docs/guides/claude-code.md#trust-the-config-root)
  to load hooks and start the project MCP server.
- Generic presets install files on a best-effort basis. Running a workflow
  requires a [hook integration](docs/guides/generic.md#runtime-and-safety-enforcement)
  that identifies the acting agent and forwards the tool arguments.
- Agent permissions trust the workspace; they are not a sandbox.
  See [agent permissions](docs/guides/subagents.md) and [secrets](docs/guides/secrets.md).
- For scripts, [check which output stream to read](docs/guides/troubleshooting.md#scripting).

## Contributing

Start with [`AGENTS.md`](AGENTS.md). Run `task` to list developer tasks and
`task check` before pushing. We develop homonto on branches
([ADR 0023](docs/adr/0023-develop-directly-without-comet.md)) and verify
`onto` and `to` with conformance and end-to-end tests.

[Architecture decisions](docs/adr/) · [Release checklist](docs/release-checklist.md) ·
[Changelog](CHANGELOG.md) · [Preview the documentation site](docs/site/README.md)

## Acknowledgments

Thank you to [Matt Pocock](https://github.com/mattpocock) for sharing
[his skills](https://github.com/mattpocock/skills). His approach to asking
design questions and turning decisions into tickets inspired the
[`h` planning commands](docs/guides/h-workflow.md#planning). The standalone
`grilling` and `handoff` skills are adapted from his MIT-licensed work.

## License

[MIT](LICENSE)
