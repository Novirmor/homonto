# Add homonto factory orchestrator and embedded web cockpit

- **Status:** Accepted
- **Date:** 2026-12-13

## Context

`homonto` projects workflows into OpenCode, Claude Code, and Antigravity, while `internal/workspace` and `internal/worktask` provide checkout bookkeeping without a task queue or live web cockpit. Users wanting a 24/7 local or server orchestrator needed a way to queue parallel tasks in isolated git worktrees, run `homonto` engines or custom YAML chains across available agent CLIs, compare variants, and review diffs before creating draft PRs.

## Decision

Add `homonto factory` (`internal/factory/...`, `internal/cli/factory.go`) with:

- **File-backed persistence, no database.** Per-project state lives in `<project>/.homonto/factory/` (`runs.json`, append-only `runs/<id>.ndjson`, `config.json`) using atomic writes; registered projects live in `~/.config/homonto/factory.json`.
- **Isolated worktrees and bounded retention.** Each git run executes in `<project>/.homonto/factory/worktrees/<id>` on `factory/<id>`, with automatic pruning beyond `worktreeRetention` (default 10). Non-git directories run single-slot in place.
- **Pluggable CLI runners + mock.** `claude`, `opencode`, `antigravity`, and deterministic `mock` (`--dry-run`) stream normalized events and kill process groups on cancellation.
- **Built-in engines + YAML chains.** Built-ins (`quick`, `to`, `onto-light`, `onto`, `no`) and `.homonto/factory/workflows/*.yaml` support `agent` and `command` steps with bounded `onFail` retries, parallel variants (1–3) with `pick`, and explicit draft PR creation (never auto-merge).
- **Embedded web cockpit.** A Tailwind CSS + shadcn/ui + Alpine.js + TypeScript UI is built into `internal/factory/web/dist/` and embedded in the Go binary via `//go:embed all:dist`, served over `net/http` + SSE. Non-loopback binds fail closed without `--token`.

## Consequences

`homonto` ships a self-contained orchestrator and web UI in a single Go binary with no runtime Node dependency; UI edits are rebuilt with `task factory-ui` and committed under `internal/factory/web/dist/`.
