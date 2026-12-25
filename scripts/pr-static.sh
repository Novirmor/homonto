#!/usr/bin/env bash
# The static half of the per-PR check (ADR 0098): formatting, module tidiness,
# vet, lint, doc references, tool pins and the test lane inventory. The test
# lanes run beside it; the full gate (scripts/gate.sh) runs on main and
# before a release.
set -euo pipefail
cd "$(dirname "$0")/.."

step() { printf '\n=== pr-static: %s\n' "$1"; }

step "gofmt -l"
unformatted="$(gofmt -l .)"
if [ -n "$unformatted" ]; then
  echo "these files are not gofmt-formatted:"
  echo "$unformatted"; exit 1
fi

step "go mod tidy -diff"
go mod tidy -diff

step "go vet ./..."
go vet ./...

# Type-check tests too: cross-building the release binaries skips _test.go.
host="$(go env GOOS)/$(go env GOARCH)"
for target in linux darwin windows; do
  if [[ "$host" != "$target/amd64" ]]; then
    step "go vet $target/amd64"
    GOOS="$target" GOARCH=amd64 CGO_ENABLED=0 go vet ./...
  fi
done

step "golangci-lint (.golangci.yml)"
# The version is pinned once, in scripts/gate.sh.
lint_pin="$(sed -n 's/^GOLANGCI_LINT_VERSION=//p' scripts/gate.sh)"
if command -v golangci-lint >/dev/null && golangci-lint version 2>/dev/null | grep -q "version $lint_pin "; then
  golangci-lint run ./...
else
  toolchain="$(sed -n 's/^toolchain //p' go.mod)"
  GOTOOLCHAIN="$toolchain" go run "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v$lint_pin" run ./...
fi

step "agent docs reference only things that exist"
./scripts/agents-doc-check.sh

step "tool pins agree (mise.toml, workflows)"
./scripts/tool-pins-check.sh

step "test lane inventory"
go run ./test/lanes check

step "offline checks for compatibility assertions and evaluation scoring"
go test -tags 'compat evals' ./test/compat ./test/evals -run '^(TestStatusResultCannotStandInForInjectedContext|TestChecksCatchViolations.*|TestEvalModel|TestAntigravityLabEvidence)$'
