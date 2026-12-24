#!/usr/bin/env bash
set -eu

# Build the scanner with the same Go that supplies the standard library it
# parses. Pin the scanner, but keep querying the current vulnerability DB.
toolchain="$(sed -n 's/^toolchain //p' go.mod)"
: "${toolchain:?go.mod has no toolchain pin}"
if [ "$#" -eq 0 ]; then
  set -- ./...
fi
GOTOOLCHAIN="$toolchain" go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 "$@"
