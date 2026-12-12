#!/bin/sh
# Run the evals lane (ADR 0098): homonto's agents on real models, in the same
# image as the compat lane. By hand: after changing catalog/ and before a
# release. OpenCode uses a free model by default; Claude Code runs only with
# EVAL_CLAUDE_MODEL and ANTHROPIC_API_KEY set, and costs money. Extra
# arguments go to go test (for example -run 'TestEvals/opencode').
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
IMAGE="${HOMONTO_COMPAT_IMAGE:-homonto-compat}"

cd "$ROOT"
docker build -f test/compat/Dockerfile --build-arg HARNESS_REFRESH="$(date +%F)" -t "$IMAGE" .
docker run --rm \
  -e EVAL_RUNS -e EVAL_OPENCODE_MODEL -e EVAL_CLAUDE_MODEL -e ANTHROPIC_API_KEY \
  --entrypoint go "$IMAGE" test -tags evals -count=1 -v -timeout 60m ./test/evals "$@"
