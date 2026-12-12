#!/bin/sh
# Suite: h-surface — an applied standalone h workflow is rejected by the
# engine binaries' gates. What h projects is pinned by test/projection.
set -eu
SUITE=h-surface
. "$(dirname "$0")/lib.sh"

HOME="$(mktemp -d)"; export HOME
W="$(mktemp -d)"; cd "$W"
git init -q
git config user.email e2e@example.com
git config user.name e2e

cat > homonto.toml <<'EOF'
# h alone installs only its own shared coordinator and read-only workers.
[workflows.h]
source = "builtin:h"
scope = "project"

[subagents.homonto.opencode]
model = "anthropic/claude-opus-4-8"
[subagents.h-spike.opencode]
model = "openai/gpt-5-mini"
[subagents.h-review.opencode]
model = "anthropic/claude-opus-4-8"
EOF

log "homonto apply installs standalone h"
"$HOMONTO" apply --yes >/dev/null
log "an applied h does not satisfy engine binary gates"
if "$ONTO" init >/dev/null 2>&1; then fail "onto accepted h without [engines.onto]"; fi
if "$TO" init >/dev/null 2>&1; then fail "to accepted h without [engines.to]"; fi
ok "onto and to require their own engine declarations"

printf '\nSUITE PASS: %s\n' "$SUITE"
