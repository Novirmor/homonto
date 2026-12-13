# homonto factory

`homonto factory` is a local and server-ready orchestrator, worktree queue, and embedded web cockpit for running coding agents (`claude`, `opencode`, `antigravity`, and `mock`) in parallel.

## Quick start

```sh
homonto factory serve                # starts cockpit at http://127.0.0.1:4321
homonto factory serve --dry-run      # test with built-in mock runner
homonto factory run "add --json"     # headless single-task execution
```

## CLI commands

| Command | Does |
|---|---|
| `homonto factory serve` | Start the scheduler and web cockpit (`--addr`, `--token`, `--dry-run`, `--max-parallel`). |
| `homonto factory run "<task>"` | Run a single task headlessly (`--workflow`, `--runner`, `--variants`, `--dry-run`). |
| `homonto factory ls` | List runs for the current project (`--json`). |
| `homonto factory status <id>` | Show run status and step attempts (`--json`). |
| `homonto factory cancel <id>` | Cancel a queued or running task. |
| `homonto factory projects ls\|add\|remove` | Manage `~/.config/homonto/factory.json`. |

## Workflows

Built-in workflows (`quick`, `to`, `onto-light`, `onto`, `no`) work with zero setup. Custom YAML workflows live in `.homonto/factory/workflows/*.yaml`:

```yaml
name: fix-and-verify
description: Implement then run tests
steps:
  - id: implement
    prompt: "{{task}}"
  - id: verify
    command: "go test ./..."
    onFail:
      retry: implement
      max: 2
```

## Security

- `homonto factory serve` binds to `127.0.0.1:4321` by default and refuses non-loopback addresses without `--token` (or `HOMONTO_FACTORY_TOKEN`).
- Runs with diffs stop at `review` and only open a draft PR when you click **Create Draft PR**; nothing auto-merges.
