#!/bin/sh
# Run the compat lane (ADR 0098): homonto with the latest OpenCode and Claude
# Code, in Docker, against a scripted fake model. By hand: before a release and
# after touching internal/integrations, internal/hostruntime or the OpenCode
# plugins. Extra arguments go to go test (for example -run OpenCode).
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
IMAGE="${HOMONTO_COMPAT_IMAGE:-homonto-compat}"

cd "$ROOT"
docker build -f test/compat/Dockerfile --build-arg HARNESS_REFRESH="$(date +%F)" -t "$IMAGE" .
docker run --rm --network none "$IMAGE" "$@"
