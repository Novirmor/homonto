#!/bin/sh
# Run the evals lane (ADR 0098): homonto's agents on real models, in the same
# image as the compat lane. By hand: after changing catalog/ and before a
# release. Only OpenCode runs online. Extra arguments go to
# go test (for example -run 'TestEvals/opencode/implementer_leaves').
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
IMAGE="${HOMONTO_COMPAT_IMAGE:-homonto-compat}"

cd "$ROOT"
docker build -f test/compat/Dockerfile --build-arg HARNESS_REFRESH="$(date +%F)" -t "$IMAGE" .
set -- --entrypoint go "$IMAGE" test -tags evals -count=1 -v -timeout 60m ./test/evals "$@"
if [ -n "${EVAL_REPORT:-}" ]; then
  report_dir=$(mktemp -d)
  trap 'rm -rf "$report_dir"' EXIT
  set -- -e EVAL_REPORT=/report/result.md -v "$report_dir:/report" "$@"
fi
status=0
docker run --rm -e EVAL_RUNS -e EVAL_OPENCODE_MODEL -e EVAL_API_KEY "$@" || status=$?
if [ -n "${EVAL_REPORT:-}" ]; then
  # A failed run is when the rates matter most; export them either way.
  if [ -f "$report_dir/result.md" ]; then
    cat "$report_dir/result.md" > "$EVAL_REPORT"
  else
    echo "evals: the run wrote no report" >&2
  fi
fi
exit "$status"
