# Release Checklist Suite (`release`)

Run `REL-01` through `REL-05` to gather structured release-verification
evidence suitable for `docs/release-notes.md`. Keep the run strictly read-only.

| ID | Check | How to verify | Pass / Skip / Fail |
|---|---|---|---|
| `REL-01` | Environment & version fingerprint | Collect OS/arch (`uname -sm`), active harness and version (if observable), stamped binary versions (`homonto version`, and `onto`/`to` if installed), and embedded/projected catalog version. | `PASS` when environment and version fields are recorded from observed output. |
| `REL-02` | Reapply idempotency & foreign-settings preservation | Run `homonto plan --json` on the already-applied project and confirm zero pending changes and no unexpected diffs in user settings. | `PASS` if clean; `FAIL` if `plan` reports drift or unexpected mutations. |
| `REL-03` | Harness surface verification | Check only the active harness(es): OpenCode (`.opencode/` plugin, panel/observer config), Claude Code (trusted root, hooks, MCP config, status line if configured), Antigravity (`.agents/plugins/homonto/` hooks, MCP config, worker routing). | `PASS` if active harness surface is intact; `FAIL` on missing/broken projection; `SKIP` for inactive harnesses. |
| `REL-04` | GitHub draft safety surface | When GitHub hosting is enabled, verify draft tools are coordinator-only and read-only inspection works. **NEVER** publish or send to a real repository. | `PASS` for read-only surface checks; `SKIP` for live sandbox send unless explicitly authorized in a throwaway sandbox. |
| `REL-05` | Explicit waiver/skip inventory | Audit all checks in this run. Every unexecuted or non-interactive check must appear in `skips` with its ID and reason. | `PASS` when every unrun check is explicitly listed as `SKIP` (never reported as `PASS`). |
