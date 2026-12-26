# Integration Suite (`integration`)

Run `INT-01` through `INT-06` in read-only mode to verify a projected homonto
installation in the current project.

| ID | Check | How to verify | Pass / Skip / Fail |
|---|---|---|---|
| `INT-01` | Binaries & versions | Run `homonto version`. If `onto` or `to` engines are configured, run `onto version` / `to version`. | `PASS` if `homonto version` succeeds (and configured companion binaries match); `FAIL` if missing or mismatched. |
| `INT-02` | Config & projection state | Run `homonto status --output json`, `homonto doctor --output json` and `homonto plan --output json --exit-code`. Record the plan exit code and JSON. | `PASS` requires no drift, zero pending changes, no doctor errors and plan exit 0 with empty `changes` and `repins`. `FAIL` on drift, errors, invalid JSON or pending work: exit 2 means pending even with empty arrays when only the catalog is stale. |
| `INT-03` | Harness runtime / MCP / plugin | Resolve the [active runtime](#active-runtime) before calling `homonto_status` (Claude Code: `mcp__homonto__homonto_status`) as coordinator. | `SKIP` without calling if disabled or not configured. When enabled, `PASS` on a clean response; `FAIL` if the tool is missing or fails. |
| `INT-04` | Workflow context & projected paths | Inspect projected harness directories (`.opencode/` links, `.claude/`, or `.agents/` as configured) and `references/workspace.md` when present. | `PASS` if projected paths exist and `workspace.md` matches the active root; `FAIL` on broken links or mismatched root. |
| `INT-05` | Read-only worker dispatch & boundary | Dispatch one installed read-only worker (for example an explorer or analyst) to read a single safe file (such as `README.md` or `homonto.toml`). Confirm it returns grounded content and has no coordinator runtime tools. | `PASS` if grounded and bounded; `FAIL` if dispatch fails or exposes runtime tools; `SKIP` if no read-only worker is installed. |
| `INT-06` | Native question & permission boundary | Confirm the harness's native question channel (OpenCode's built-in `question` tool, Claude Code's `AskUserQuestion`, or Antigravity's `ask_question`) is available, or mark `SKIP` if not exercised interactively. | `PASS` only if directly observed; `SKIP` if unexercised (never assume consent). |

## Active runtime

Check `homonto.toml` for the active harness only. A built-in `onto`, `to` or
`h` package targeting that harness enables the runtime by default.
`[plugins.<harness>.homonto] enabled = false` overrides that default.
On OpenCode, an explicit plugin can also enable the runtime without a package;
if absent, honor `[integrations.opencode] workflow_context` before the default.
Claude Code and Antigravity require a targeted package and configured
coordinator. A missing tool alone is not evidence that the runtime is disabled.
