#!/bin/sh
# Run the evals lane (ADR 0098): homonto's agents on real models, in the same
# image as the compat lane. By hand: after changing catalog/ and before a
# release. Only OpenCode via OpenRouter runs online. Extra arguments go to
# go test (for example -run 'TestEvals/opencode/implementer_leaves').
set -eu

: "${OPENROUTER_API_KEY:?set OPENROUTER_API_KEY for online evaluations}"
case "${EVAL_OPENCODE_MODEL:-}" in
  openrouter/?*) ;;
  *) echo 'set EVAL_OPENCODE_MODEL to openrouter/<model-id>' >&2; exit 1 ;;
esac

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
docker run --rm -e EVAL_RUNS -e EVAL_OPENCODE_MODEL -e OPENROUTER_API_KEY "$@"
if [ -n "${EVAL_REPORT:-}" ]; then
  cat "$report_dir/result.md" > "$EVAL_REPORT"
fi
