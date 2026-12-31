# Installation

For the [first tutorial](getting-started.md), install
[just `homonto` with mise](#just-homonto). If your repository already
contains `homonto.toml`, [join the existing project](#join-an-existing-project).

## Choose what to install

| What you'll use | Binaries to put on `PATH` |
|---|---|
| Standalone commands, planning or PR review with `h` | `homonto` |
| `/no` for a session-only task | `homonto`, optionally `no` for the step-by-step loop |
| `/to` for resumable tasks | [`homonto`, `to`](#homonto-and-to) |
| `/onto` for changes others can audit | `homonto`, `onto` |
| Both `to` and `onto`, or [the tutorial that uses them](compare-engines.md) | `homonto`, `to`, `onto` |

For `/h-resolve-ticket`, include the binary your chosen engine needs.
Install the same release of each binary.

## Choose one installation method

| If you want to… | Use |
|---|---|
| Manage versions on your machine or pin them for a team | [mise](#mise-recommended) |
| Answer setup questions and generate `homonto.toml` | [Interactive Bash installer](#interactive-installer) on Linux or macOS |
| Download and verify the binaries yourself | [Linux and macOS](#linux-and-macos) or [Windows PowerShell](#windows-powershell) |
| Build from source | [Go toolchain](#go-install) |

After installing, [check the versions](#verify). To change an existing
installation, see [upgrade](#upgrade) or [uninstall](#uninstall).

## Join an existing project

1. Open a terminal in the directory containing the team's `homonto.toml`.
   If the team pins homonto in `mise.toml`, review that file and run
   `mise install`. Otherwise [choose the binaries](#choose-what-to-install)
   for the engines in the config.
2. Check `homonto version` and run `homonto plan`. Review any global settings,
   especially `[settings.opencode]`, before continuing.
3. Run `homonto apply` and confirm. Git may have restored links without
   their targets. This step builds the local catalog in `.homonto/`.
4. Run `homonto status`. Expect `No drift.` Start a new assistant session
   in the project so it can load the commands.

If you see missing commands or broken links, [check the installation and
the last apply](troubleshooting.md#applying).

## mise (recommended)

[mise](https://mise.jdx.dev/) installs prebuilt GitHub releases through its
[GitHub backend](https://mise.jdx.dev/dev-tools/backends/github.html): it picks
the archive for your platform, verifies its checksum, and puts the executable
on PATH.

> **Use a current mise.** The examples below were verified with mise
> 2026.10.19. Older releases (for example 2026.3.13) ignore `matching_regex`
> and install the `homonto` archive under every alias, so `onto` and `to`
> would be missing. Run `mise self-update` first if in doubt.

### Just homonto

```sh
mise use -g 'github:Novirmor/homonto[matching=homonto_]@latest'
homonto version            # or: mise exec -- homonto version
```

If you see a release number, you're ready to
[install a command](getting-started.md).

The `matching=homonto_` filter picks the `homonto_…` archive out of the
four archives for your platform. `-g` writes your global config
(`~/.config/mise/config.toml`). For example, with release v0.45.0:

```toml
[tools]
"github:Novirmor/homonto" = { version = "0.45.0", matching = "homonto_" }
```

Without `-g`, the same entry goes into the current directory's `mise.toml`,
so the version travels with the project:

```sh
cd ~/work/my-project
mise use 'github:Novirmor/homonto[matching=homonto_]@latest'
```

### homonto, onto, and to together

Since v0.45.0 the fourth binary, `no`, is available for the session-only
loop. Omit both `no` entries if you don't use it.

Each binary is its own archive, so each needs its own mise alias and an
**anchored** asset filter. Put this in a project `mise.toml`, or merge it into
`~/.config/mise/config.toml` for a global install:

```toml
[tool_alias]
homonto = "github:Novirmor/homonto"
onto    = "github:Novirmor/homonto"
to      = "github:Novirmor/homonto"
no      = "github:Novirmor/homonto"

[tools]
homonto = { version = "latest", matching_regex = "^homonto_" }
onto    = { version = "latest", matching_regex = "^onto_" }
to      = { version = "latest", matching_regex = "^to_" }
no      = { version = "latest", matching_regex = "^no_" }
```

```sh
mise install
homonto version     # check that all installed binaries report the same release
onto version
to version
no version
```

Why the anchors matter: `onto_` and `to_` are substrings of `homonto_`, so an
unanchored filter could select the wrong archive. Why the aliases matter: they
give each binary its own install directory; multiple options on one
`github:Novirmor/homonto` key would not.

### homonto and to

For a project that uses `/to`, put this in `mise.toml` instead of the
four-binary example:

```toml
[tool_alias]
homonto = "github:Novirmor/homonto"
to      = "github:Novirmor/homonto"

[tools]
homonto = { version = "latest", matching_regex = "^homonto_" }
to      = { version = "latest", matching_regex = "^to_" }
```

If you previously used the single-binary entry, delete its
`"github:Novirmor/homonto"` line when you switch to the aliases.

```sh
mise install
homonto version
to version
```

Check that both report the same release, then [configure `to`](../../README.md#quick-start).

### Pin a version

mise versions drop the tag's leading `v`. Pin all binaries to the same
release. The `to` or `onto` binary and the `homonto` that installed its skills should
match (`onto doctor` and `to doctor` report skew). For all four binaries,
keep the [four aliases](#homonto-onto-and-to-together) and replace `[tools]`:

```toml
[tools]
homonto = { version = "0.45.0", matching_regex = "^homonto_" }
onto    = { version = "0.45.0", matching_regex = "^onto_" }
to      = { version = "0.45.0", matching_regex = "^to_" }
no      = { version = "0.45.0", matching_regex = "^no_" }
```

Single-binary form:

```sh
mise use -g 'github:Novirmor/homonto[matching=homonto_]@0.45.0'
```

List published versions:

```sh
mise ls-remote github:Novirmor/homonto
```

mise installs **published releases** only. Changes on a branch become
installable after a release is tagged.

### Upgrade

```sh
# single-binary entry
mise use -g 'github:Novirmor/homonto[matching=homonto_]@latest'

# alias entries — upgrade the binaries you installed together
mise use -g homonto@latest onto@latest to@latest no@latest
```

Drop `-g` for a project-local `mise.toml`. Then, in **every** workspace that
homonto manages:

```sh
homonto update      # re-materialize the bundled catalog at the new version
```

A new binary does not change projected skills, commands, or agents until you
run `homonto update` (or `homonto apply`). Read the release's
`CHANGELOG.md` entry for any configuration migration before applying.

### Use it in CI

Commit the project `mise.toml` with pinned versions so CI and every developer
use the same binaries. On a fresh checkout, `.homonto/` is missing. Follow the
[CI drift check](examples.md#check-a-fresh-clone-in-ci) to rebuild the local catalog
and compare the resulting files with Git.

## Interactive installer

Linux and macOS (amd64, arm64). In the project directory, download the
script outside the repository, read it, then run it:

```sh
installer=$(mktemp)
curl -fsSL -o "$installer" https://raw.githubusercontent.com/Novirmor/homonto/main/scripts/install.sh
less "$installer"
bash "$installer"
```

It asks:

1. **Which release:** Latest by default.
2. **Which engine binaries**: `onto`, `to`, both (default), `no`, `all` (all
   three engines), or none. Select `no` or `all` for releases that include `no`.
3. **Where to install**: `~/.local/bin` by default.

It downloads the archives, verifies each against the release `SHA256SUMS`
(refusing on a mismatch), installs, and **prints** the `export PATH=…` line
for you to add. It never edits your shell profile.

Then it offers to run `homonto init` in the current directory. Only if you
confirm, and only for a newly created `homonto.toml`, it also asks:

- which of those engines to configure (`onto`, `to`, both or neither);
- whether to add `/no` for implementation and review without records, and
  `h` for project tickets and GitHub PRs;
- for the selected packages, which assistants to use: OpenCode (default),
  Claude Code, experimental Antigravity, or a combination;
- where engines keep their records (`[workflow] root`, default `docs`) and whether
  to declare a scratch directory (`[tmp]`);
- if you selected OpenCode, one `provider/model` for `[settings.opencode]`
  and every installed OpenCode agent. Claude Code and Antigravity inherit
  the session model;
- which sibling Git repositories to trust (`[repos]`).

> `[settings.opencode] model` projects into your **global** OpenCode config on
> apply, so it affects every project. Review the generated file before
> `homonto apply`.

For a minimal setup, select `none` for both the binaries and the engines,
then enable [only `/no`](examples.md#reviewed-edits-with-no) or
[only `h`](h-workflow.md#install). Review `homonto.toml`, run `homonto plan`,
then `homonto apply`. Configure your own MCP servers in the assistant.

An existing `homonto.toml` is never modified. Prompts use
[gum](https://github.com/charmbracelet/gum) when installed, then `dialog`,
then plain text. With no stdin every answer takes its default (latest
release, both engine binaries, `~/.local/bin`, no init):

```sh
bash "$installer" </dev/null
```

If you pipe answers to the guided setup, include the `/no` confirmation
before the `h` confirmation and the assistant selection before the records
directory when you enable any package.

## Release archives

Each [release](https://github.com/Novirmor/homonto/releases) includes one
archive per binary for Linux, macOS and Windows on amd64 and arm64, plus a
shared `SHA256SUMS`. Each archive contains the binary, `LICENSE`, and
`README.md`. Run the commands in an empty download directory. Set the OS
and architecture for your machine before you start.

### Linux and macOS

```sh
(
set -e
TAG=v0.45.0
OS=linux    # linux | darwin
ARCH=amd64  # amd64 | arm64
BASE=https://github.com/Novirmor/homonto/releases/download/$TAG

mkdir -p "$HOME/.local/bin"
curl -fsSLO "$BASE/SHA256SUMS"
for bin in homonto onto to no; do
  dir="${bin}_${TAG}_${OS}_${ARCH}"
  curl -fsSLO "$BASE/$dir.tar.gz"
  awk -v file="./$dir.tar.gz" '$2 == file' SHA256SUMS > checksum
  if [ "$OS" = darwin ]; then
    shasum -a 256 -c checksum
  else
    sha256sum -c checksum
  fi
  tar -xzf "$dir.tar.gz"
  install -m 0755 "$dir/$bin" "$HOME/.local/bin/"
done
)
export PATH="$HOME/.local/bin:$PATH"
```

### Windows (PowerShell)

```powershell
$ErrorActionPreference = 'Stop'
$tag = 'v0.45.0'
$arch = 'amd64'  # amd64 | arm64
$base = "https://github.com/Novirmor/homonto/releases/download/$tag"
$dest = "$HOME\.local\bin"
New-Item -ItemType Directory -Force -Path $dest | Out-Null
Invoke-WebRequest "$base/SHA256SUMS" -OutFile SHA256SUMS
foreach ($bin in 'homonto', 'onto', 'to', 'no') {
    $dir = "${bin}_${tag}_windows_${arch}"
    $zip = "$dir.zip"
    Invoke-WebRequest "$base/$zip" -OutFile $zip
    $hash = (Get-FileHash $zip -Algorithm SHA256).Hash
    if ((Get-Content SHA256SUMS) -notcontains "$hash  ./$zip") {
        throw "Missing or incorrect SHA256 checksum for $zip"
    }
    Expand-Archive -Path $zip -DestinationPath .
    Copy-Item "$dir\$bin.exe" $dest -Force
}
$env:Path = "$dest;$env:Path"
```

Both snippets set `PATH` for the current session. Add the same directory to
your user `PATH` for future sessions, then [verify](#verify).
For releases before v0.45.0, remove `no` from the list of binaries to download.

## go install

Requires the Go toolchain pinned in `go.mod` (or newer). A tagged install
reports the module version embedded by Go.

```sh
go install github.com/Novirmor/homonto@latest            # homonto
go install github.com/Novirmor/homonto/cmd/onto@latest   # onto
go install github.com/Novirmor/homonto/cmd/to@latest     # to
go install github.com/Novirmor/homonto/cmd/no@latest     # no
```

Releases up to v0.36.0 declare the old module path, so `go install` them as
`github.com/noviopenworks/homonto@<tag>`
([ADR 0088](../adr/0088-module-path-matches-canonical-repository.md)).

From a clone, `task install` installs all four with version stamps (see
`Taskfile.yml`). If you keep a local `homonto/` content directory at the
repository root, `go build .` collides with it; build to an explicit path
instead: `go build -o ./bin/homonto .`.

## Upgrading to v0.39.0

1. Install the same release of `homonto` and any engine binaries you use.
   [Verify the versions](#verify) in the project directory, where a local
   mise pin can override your global installation.
2. Before applying, check the changes that affect your setup:

   | If you use… | What to check |
   |---|---|
   | `h` | Keep `[workflows.h]`. Update the [four renamed commands](#renamed-h-commands) in shortcuts and project instructions. |
   | OpenCode plugins | [Convert entries with options](opencode.md#other-plugins) before moving to `plugins`. |
   | A custom agent that publishes GitHub drafts | Hand publication to the coordinator. Workers can prepare drafts for review. |
   | Claude Code | [Enable Claude Code](claude-code.md#turn-it-on) if desired. Existing configs still default to OpenCode. |

3. In each folder containing a managed `homonto.toml`, run:

   ```sh
   homonto plan
   homonto apply
   homonto plan
   homonto doctor
   ```

   Review the first plan before confirming. For `h`, removal of the old
   command names is expected. The second plan should report no changes.
   Reload the assistant. If it still shows old commands, see
   [Planning and tickets](troubleshooting.md#planning-and-tickets).

### Renamed `h` commands

The old names have no aliases.

| Before v0.39.0 | Now |
|---|---|
| `/h-spike-issue` | `/h-spike-ticket` |
| `/h-resolve-issue` | `/h-resolve-ticket` |
| `/h-continue-pr` | `/h-address-feedback` |
| `/h-continue-batch` | `/h-address-feedback-batch` |

Since v0.41.0 the `h-spike` agent is also called `h-analyst`. Rename each
`[subagents.h-spike.<tool>]` table to `[subagents.h-analyst.<tool>]` and keep
its settings.

## Verify

Run the version command for each binary you installed. The numbers should
match. For example, with all four binaries pinned to v0.45.0:

```console
$ homonto version
homonto v0.45.0
$ onto version
onto v0.45.0
$ to version
to v0.45.0
$ no version
no v0.45.0
```

`homonto --version`, `onto --version`, `to --version`, and `no --version` work too.

Capture both stdout and stderr with `2>&1` when checking versions.
For other commands, see [Scripting](troubleshooting.md#scripting).

## Shell completion

```sh
homonto completion zsh  > "${fpath[1]}/_homonto"
onto completion bash    > ~/.local/share/bash-completion/completions/onto
to completion fish      > ~/.config/fish/completions/to.fish
```

## Uninstall

1. Remove projected content from a workspace: delete the packages and
   resources from `homonto.toml` and run `homonto apply`. homonto prunes what
   it installed. Delete `.homonto/` afterwards if you no longer need state.
2. Remove the binaries: `mise uninstall homonto onto to no` (alias setup) and
   delete their entries from `mise.toml`, or delete the files from the
   install directory.

## Next

- [Install one command](getting-started.md) in a test repository.
- [Configure `to` in your project](../../README.md#quick-start).
- [Fix PATH, checksum and version problems](troubleshooting.md#installing).
