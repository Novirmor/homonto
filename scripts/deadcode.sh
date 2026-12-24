#!/usr/bin/env bash
set -euo pipefail

# deadcode exits zero even with findings. Count callers from all test lanes.
export GOTOOLCHAIN
GOTOOLCHAIN="$(sed -n 's/^toolchain //p' go.mod)"
report="$(go run golang.org/x/tools/cmd/deadcode@v0.54.0 -test -tags=compat,evals,agylab ./...)"
if [[ -n "$report" ]]; then
  echo "$report" >&2
  exit 1
fi
