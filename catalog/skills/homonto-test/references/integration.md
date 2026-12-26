# Integration Suite (`integration`)

Run `INT-01` through `INT-06` in read-only mode to verify a projected homonto
installation in the current project.

| ID | Check | How to verify | Pass / Skip / Fail |
|---|---|---|---|
| `INT-01` | Binaries & versions | Run `homonto version`. If `onto` or `to` engines are configured, run `onto version` / `to version`. | `PASS` if `homonto version` succeeds (and configured companion binaries match); `FAIL` if missing or mismatched. |
| `INT-02` | Config & projection state | Run `homonto status --json`, `homonto doctor --json`, and `homonto plan --json`. | `PASS` if status/doctor report healthy and `plan --json` shows zero pending changes; `WARN` or `FAIL` on pending drift or doctor errors. |
| `INT-03` | Harness runtime / MCP / plugin | Call `homonto_status` (or `mcp__homonto__homonto_status`) if a runtime-enabled package (`onto`, `to`, `h`) is installed. | `PASS` if the runtime responds cleanly; `FAIL` if expected runtime fails; `SKIP` if no runtime-enabled package is installed. |
| `INT-04` | Workflow context & projected paths | Inspect projected harness directories (`.opencode/` links, `.claude/`, or `.agents/` as configured) and `references/workspace.md` when present. | `PASS` if projected paths exist and `workspace.md` matches the active root; `FAIL` on broken links or mismatched root. |
| `INT-05` | Read-only worker dispatch & boundary | Dispatch one installed read-only worker (for example an explorer or analyst) to read a single safe file (such as `README.md` or `homonto.toml`). Confirm it returns grounded content and has no coordinator runtime tools. | `PASS` if grounded and bounded; `FAIL` if dispatch fails or exposes runtime tools; `SKIP` if no read-only worker is installed. |
| `INT-06` | Native question & permission boundary | Confirm the harness's native question channel (OpenCode's built-in `question` tool, Claude Code's `AskUserQuestion`, or Antigravity's `ask_question`) is available, or mark `SKIP` if not exercised interactively. | `PASS` only if directly observed; `SKIP` if unexercised (never assume consent). |
