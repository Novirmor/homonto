# Installation

homonto ships three binaries from one repository and one release:

| Binary | You need it when |
|---|---|
| `homonto` | Always. It installs the config and runs the workflow tools for OpenCode 2, Claude Code and experimental Antigravity. |
| `onto` | You declare `[engines.onto]` (the evidence-gated workflow). |
| `to` | You declare `[engines.to]` (the minimal workflow). |

The `no` engine and the `h` workflow have no binary of their own.

Every tagged release attaches one archive per binary per platform
(`<binary>_<tag>_<os>_<arch>.tar.gz`, `.zip` on Windows) for Linux, macOS, and
Windows on amd64 and arm64, plus one `SHA256SUMS` file covering all of them.

Pick one installation method:

- [mise](#mise-recommended) — recommended; manages versions and PATH for you.
- [Interactive installer](#interactive-installer) — Linux/macOS, no extra tools.
- [Release archives](#release-archives) — download and verify by hand.
- [Go toolchain](#go-install) — build from source.

After any of them, [verify the install](#verify) and run
[first steps](getting-started.md).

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

The `matching=homonto_` filter picks the `homonto_…` archive out of the
release's three archives. `-g` writes your global config
(`~/.config/mise/config.toml`). For example, with release v0.41.1:

```toml
[tools]
"github:Novirmor/homonto" = { version = "0.41.1", matching = "homonto_" }
```

Without `-g`, the same entry goes into the current directory's `mise.toml`,
so the version travels with the project:

```sh
cd ~/work/my-project
mise use 'github:Novirmor/homonto[matching=homonto_]@latest'
```

### homonto, onto, and to together

Each binary is its own archive, so each needs its own mise alias and an
**anchored** asset filter. Put this in a project `mise.toml`, or merge it into
`~/.config/mise/config.toml` for a global install:

```toml
[tool_alias]
homonto = "github:Novirmor/homonto"
onto    = "github:Novirmor/homonto"
to      = "github:Novirmor/homonto"

[tools]
homonto = { version = "latest", matching_regex = "^homonto_" }
onto    = { version = "latest", matching_regex = "^onto_" }
to      = { version = "latest", matching_regex = "^to_" }
```

```sh
mise install
homonto version     # check that all three report the same release
onto version
to version
```

Why the anchors matter: `onto_` and `to_` are substrings of `homonto_`, so an
unanchored filter could select the wrong archive. Why the aliases matter: they
give each binary its own install directory; three options on one
`github:Novirmor/homonto` key would not.

Keep only the binaries you use. A project that only uses the `to` engine:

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

### Pin a version

mise versions drop the tag's leading `v`. Pin all binaries to the same
release — a workflow binary and the homonto that installed its skills should
match (`onto doctor` and `to doctor` report skew). Keep the `[tool_alias]`
section above and replace `[tools]`:

```toml
[tools]
homonto = { version = "0.41.1", matching_regex = "^homonto_" }
onto    = { version = "0.41.1", matching_regex = "^onto_" }
to      = { version = "0.41.1", matching_regex = "^to_" }
```

Single-binary form:

```sh
mise use -g 'github:Novirmor/homonto[matching=homonto_]@0.41.1'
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

# alias entries — upgrade all three together
mise use -g homonto@latest onto@latest to@latest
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
[CI drift check](examples.md#20-ci-drift-check) to rebuild the local catalog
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

1. **Which release** — latest by default.
2. **Which workflow binaries** — `onto`, `to`, both (default), or none.
3. **Where to install** — `~/.local/bin` by default.

It downloads the archives, verifies each against the release `SHA256SUMS`
(refusing on a mismatch), installs, and **prints** the `export PATH=…` line
for you to add. It never edits your shell profile.

Then it offers to run `homonto init` in the current directory. Only if you
confirm, and only for a newly created `homonto.toml`, it also asks:

- which lifecycle engines to configure (`onto`, `to`, both or neither);
- whether to add `/no` for implementation and review without records, and
  `h` for project tickets and GitHub PRs;
- for the selected packages, which harnesses to use: OpenCode (default),
  Claude Code, experimental Antigravity, or a combination;
- where workflow records live (`[workflow] root`, default `docs`) and whether
  to declare a scratch directory (`[tmp]`);
- if you selected OpenCode, one `provider/model` for `[settings.opencode]`
  and every installed OpenCode agent. Claude Code and Antigravity inherit
  the session model;
- which sibling Git repositories to trust (`[repos]`).

> `[settings.opencode] model` projects into your **global** OpenCode config on
> apply, so it affects every project. Review the generated file before
> `homonto apply`.

For a minimal setup, select `none` for both binaries and lifecycle engines,
then enable [only `/no`](examples.md#8-just-no) or
[only `h`](h-workflow.md#install). Review `homonto.toml`, run `homonto plan`,
then `homonto apply`. Configure your own MCP servers in the harness.

An existing `homonto.toml` is never modified. Prompts use
[gum](https://github.com/charmbracelet/gum) when installed, then `dialog`,
then plain text. With no stdin every answer takes its default (latest
release, both workflow binaries, `~/.local/bin`, no init):

```sh
bash "$installer" </dev/null
```

If you pipe answers to the guided setup, include the `/no` confirmation
before the `h` confirmation and the harness selection before the records
directory when you enable any package.

## Release archives

Each archive contains the binary, `LICENSE`, and `README.md`. Run the
commands in an empty download directory. Choose the same tag for all three.

### Linux and macOS

```sh
(
set -e
TAG=v0.41.1
OS=linux    # linux | darwin
ARCH=amd64  # amd64 | arm64
BASE=https://github.com/Novirmor/homonto/releases/download/$TAG

mkdir -p "$HOME/.local/bin"
curl -fsSLO "$BASE/SHA256SUMS"
for bin in homonto onto to; do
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
$tag = 'v0.41.1'
$arch = 'amd64'  # amd64 | arm64
$base = "https://github.com/Novirmor/homonto/releases/download/$tag"
$dest = "$HOME\.local\bin"
New-Item -ItemType Directory -Force -Path $dest | Out-Null
Invoke-WebRequest "$base/SHA256SUMS" -OutFile SHA256SUMS
foreach ($bin in 'homonto', 'onto', 'to') {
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

## go install

Requires the Go toolchain pinned in `go.mod` (or newer). Release builds stamp
their version at link time; a plain `go install` reports a development
version.

```sh
go install github.com/Novirmor/homonto@latest            # homonto
go install github.com/Novirmor/homonto/cmd/onto@latest   # onto
go install github.com/Novirmor/homonto/cmd/to@latest     # to
```

Releases up to v0.36.0 declare the old module path, so `go install` them as
`github.com/noviopenworks/homonto@<tag>`
([ADR 0088](../adr/0088-module-path-matches-canonical-repository.md)).

From a clone, `task install` installs all three with version stamps (see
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
   | `h` | Keep `[workflows.h]`. Update [four renamed commands](h-workflow.md#upgrading-from-v038x) in shortcuts and project instructions. |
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
   Reload the harness. If it still shows old commands, see
   [Planning and tickets](troubleshooting.md#planning-and-tickets).

## Verify

```console
$ homonto version
homonto v0.41.1
$ onto version
onto v0.41.1
$ to version
to v0.41.1
```

`homonto --version`, `onto --version`, and `to --version` work too.

These version commands print to **stderr**. Capture them with `2>&1`.
For other commands, see [Scripting](troubleshooting.md#scripting).

## Shell completion

```sh
homonto completion zsh  > "${fpath[1]}/_homonto"
onto completion bash    > ~/.local/share/bash-completion/completions/onto
to completion fish      > ~/.config/fish/completions/to.fish
```

## Uninstall

1. Remove projected content from a workspace: delete the packages and
   resources from `homonto.toml` and run `homonto apply` — homonto prunes what
   it installed. Delete `.homonto/` afterwards if you no longer need state.
2. Remove the binaries: `mise uninstall homonto onto to` (alias setup) and
   delete their entries from `mise.toml`, or delete the files from the
   install directory.

## Next

- [Getting started](getting-started.md) — your first `homonto.toml`, plan,
  apply, and workflow.
- [Troubleshooting](troubleshooting.md#installing) — PATH, checksum, and
  version problems.
