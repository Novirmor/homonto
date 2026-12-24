# Verifying changes

The rule is evidence before assertion. Run the command, read the output, report
what it actually said. "Should pass" is not a result.

## Pick the narrowest command that proves the change

Routine work does not need the full gate. `task` lists every task.

| Scope | Command |
|---|---|
| One package | `go test ./internal/<pkg>/...` |
| One lane ([testing.md](testing.md)) | `task test:unit`, `task test:projection`, `task test:engine`, `task test:safety` |
| What a pull request runs | `./scripts/pr-static.sh` and the four lanes |
| Packages with Go changes vs `main` (committed, uncommitted, untracked) | `task test-changed` (`task test-changed BASE=<ref>` to compare elsewhere) |
| Tests CodeGraph links to your changes | `task affected` (lists them; [codegraph.md](codegraph.md)) |
| Concurrency-sensitive | add `-race`, or `task race` |
| Compile-wide effect | `task vet` and `task lint` |
| Tool pin bump | `task pins-check` |
| Formatting | `task lint` includes gofumpt; `task fmt` to fix |
| Security and reachability | `task audit` (network required; see ADR 0134) |
| Additional PR checks | `task quality`: deadcode, actionlint, zizmor, ShellCheck, shfmt and Gitleaks (full history requires a full clone) |
| Scheduled checks | `task vuln`, `task semgrep -- --error`, `task trivy -- --exit-code 1`, `task fuzz` |
| Optional investigations | `task nilaway` and `task review` (gosec and gocognit); both currently report findings |
| Local component inventory | `task sbom` builds the three binaries and writes `bin/sbom.cdx.json` |
| Before pushing | `task check`: gofmt, vet, lint, doc references, tool pins, lane inventory, all tests |
| Everything, pre-tag | `task gate` (`./scripts/gate.sh`) |

## The full gate

`./scripts/gate.sh` is the single gate shared by local rehearsal, CI on pushes
to `main` (`.github/workflows/ci.yml`), and release publication
(`.github/workflows/release.yml`). Pull requests run the faster static checks
and test lanes instead ([ADR 0098](../adr/0098-test-by-promise-in-separate-lanes.md)),
so a regression only the gate catches (race, Docker suites, govulncheck)
shows up on `main`. The gate needs a Go toolchain **and a running Docker
daemon**, and it takes a while — do not reach for it to check a one-package
edit.

In order: `gofmt -l`, `go mod tidy -diff`, `go vet`, `golangci-lint`,
`go build`, the lane inventory check, `go test`, `go test -race`, version-stamp smoke for all three
binaries, a CLI plan smoke, the agent-docs reference check, the tool-pin
check, the workflow-skills shell-out check, the OpenCode permission-telemetry contract (needs Node 24),
the installer's mocked-network tests, `govulncheck` on source and the three
stamped host binaries, and the triple-binary
the release-packaging smoke in Docker.

Because CI on `main` runs this exact script, a green local gate is real
evidence about it — one of the few places where that inference is sound.

## Traps

**The lint config is part of the gate.** `.golangci.yml` is checked by
`task lint`, the pre-commit hook, and the gate. The golangci-lint version is
pinned once, as `GOLANGCI_LINT_VERSION` in `scripts/gate.sh`; `Taskfile.yml`
reads it from there, and `task tools` installs that version. `mise.toml`
carries a copy for `mise install`. `task lint` and the pre-commit hook run
whatever `golangci-lint` is on `PATH`, so run `mise install` (or
`task tools`) after a bump. Prefer fixing a finding over excluding it. An
exclusion carries a comment saying why.

**The Go toolchain is pinned in four places.** `go.mod`'s `toolchain` line is
what builds, tests, the gate, and `task tools` use. `mise.toml`, and the
`setup-go` `go-version` in `.github/workflows/ci.yml` and `release.yml`, must
match it. `scripts/vuln.sh` also builds govulncheck with that toolchain.
Bump them together; `task pins-check` (also in
`task check` and the gate) fails on any copy that drifted.

**No base, no answer.** `task test-changed` and `task affected` diff against
`main`, falling back to `origin/main`. If neither resolves (a shallow CI
clone, a fork without `main`), they fail instead of reporting "no changed Go
packages". Fetch the base, or pass one: `task test-changed BASE=<ref>`.

**The eof-fixer aborts your commit.** `.pre-commit-config.yaml` runs
`end-of-file-fixer` and `trailing-whitespace`. When either modifies a staged
file, the commit **fails** and the fix lands in the working tree. Re-stage and
commit again. Never `--amend` to recover — the amend folds the new work into
the previous commit, which has silently merged unrelated commits before.

**A check that finds nothing may be finding nothing because its input is
gone.** A gate step that skips its work and exits 0 reports as coverage while
proving nothing. When a check's input moves or is deleted, retire the check
deliberately rather than leaving a permanently-green no-op. This is why the
old `spec-command-check.sh` was removed when specs stopped being tracked.

**Docker E2E failures are usually environmental first.** Confirm the daemon is
up and the image builds before reading a suite failure as a code defect.

## Reporting

State the command and its real outcome. If something was not run — the Docker
suites, the race detector, a platform you cannot reach — say which and why. A
verification gap that is named costs nothing; one that is discovered later
costs trust in every other claim.
