# Separate advisory scans from the release gate

- **Status:** Accepted
- **Date:** 2026-12-24

## Context

Semgrep registry rules and Trivy data change independently of the checkout.
Trivy flags root users in test images, and Go reachability depends on the
platform, build tags and test entry points.

## Decision

Keep gofumpt in the pinned linter and govulncheck in the release gate.
Run `task audit` separately. It checks workflows with actionlint and offline
zizmor, runs the same govulncheck as the gate and reports deadcode, Semgrep
Community Edition and Trivy findings for review.

## Consequences

An audit can exit zero with advisory findings. Read the reports and parsing
warnings before acting on them. Scanner execution failures still fail the task.
The default PR checks need no registry download for these extra scans.
