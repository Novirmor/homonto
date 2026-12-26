# Report Schema (`report-schema`)

Every `/homonto-test` run must return the Markdown report followed by the
machine-readable JSON block below.

## Markdown template

```markdown
# Homonto Test Report

| Field | Value |
|---|---|
| Suite | `<suite>` |
| Verdict | `<PASS \| PASS_WITH_SKIPS \| FAIL>` |
| Timestamp | `<RFC3339>` |
| Harness | `<opencode \| claude \| antigravity \| unknown>` |
| Homonto Version | `<version or unknown>` |
| Catalog Version | `<version or unknown>` |
| Project Root | `<path>` |

**Summary:** `<pass> PASS, <fail> FAIL, <skip> SKIP, <warn> WARN (Total: <total>)`

## Suite: integration

| ID | Check | Status | Evidence / Reason |
|---|---|---|---|
| INT-01 | Binaries & versions | PASS | `homonto version` -> ... |

## Machine-Readable Report
```

Include one `## Suite: <name>` section for each suite that was selected. Omit
unselected suites from the Markdown tables and leave their arrays empty (`[]`) in
JSON.

## JSON schema (`schema_version: 1`)

Emit a fenced `json` code block right under `## Machine-Readable Report`:

```json
{
  "schema_version": 1,
  "suite": "integration",
  "verdict": "PASS | PASS_WITH_SKIPS | FAIL",
  "timestamp": "<RFC3339>",
  "environment": {
    "harness": "opencode | claude | antigravity | unknown",
    "harness_version": "<version or unknown>",
    "homonto_version": "<version or unknown>",
    "catalog_version": "<version or unknown>",
    "os_arch": "<os/arch or unknown>"
  },
  "summary": {
    "pass": 0,
    "fail": 0,
    "skip": 0,
    "warn": 0,
    "total": 0
  },
  "suites": {
    "integration": [
      {
        "id": "INT-01",
        "name": "Binaries & versions",
        "status": "PASS",
        "evidence": "..."
      }
    ],
    "release": [],
    "evals": []
  },
  "skips": ["<ID>: <reason>"]
}
```

## Verdict & redaction rules

- **Verdict calculation:**
  - `FAIL` if `summary.fail > 0`.
  - `PASS_WITH_SKIPS` if `summary.fail == 0` and (`summary.skip > 0` or `summary.warn > 0`).
  - `PASS` if `summary.fail == 0`, `summary.skip == 0`, and `summary.warn == 0`.
- **Unrun checks:** any check not executed MUST have status `SKIP` and an entry
  in `skips`; never mark an unrun check `PASS`.
- **Redaction:** strip or replace any API keys, tokens, passwords, or `.env`
  values with `[REDACTED]` before emitting the report.
