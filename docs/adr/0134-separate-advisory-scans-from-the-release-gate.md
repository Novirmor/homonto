# Separate advisory scans from the release gate

- **Status:** Accepted
- **Date:** 2026-12-24

## Context

Semgrep registry rules and Trivy data change independently of the checkout.
Go reachability depends on the platform, build tags and test entry points.
The first NilAway, gosec and complexity scans produced hundreds of reports
each, including warnings about guarded calls and deliberate test fixtures.

## Decision

Keep gofumpt in the pinned linter. The gate checks Go source and the three
stamped host binaries with govulncheck. On Linux PR runners, `task quality`
checks reachability including tagged tests, Git history, workflows and shell
scripts. Only the scheduled and manually triggered scans fail on Semgrep or
Trivy findings. They also run govulncheck and bounded fuzzing.

## Consequences

Local `task audit` includes `task quality` and source govulncheck, but can exit
zero with Semgrep or Trivy findings. Read the reports and parsing warnings.
Keep NilAway, gosec and complexity checks opt-in until their reports have
been triaged. A new registry rule cannot stop an unrelated release.
