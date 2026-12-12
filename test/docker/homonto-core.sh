#!/bin/sh
# End-to-end smoke test for the compiled homonto binary. Runs a real
# `apply` against a throwaway $HOME and workspace, so it exercises the actual
# os.UserHomeDir() code path (not the test-only HOME override) without touching
# any real system. Meant to run inside the Docker image (test/docker/Dockerfile).
# What apply writes is pinned by the projection lane (test/projection).
set -eu

fail() { printf '\nSMOKE FAIL: %s\n' "$1" >&2; exit 1; }
log()  { printf '\n=== %s ===\n' "$1"; }

# Disposable HOME and workspace — everything homonto writes lands here.
HOME="$(mktemp -d)"
export HOME
WORK="$(mktemp -d)"
cd "$WORK"

# A minimal owned skill for homonto to link.
mkdir -p homonto/skills/demo
cat > homonto/skills/demo/SKILL.md <<'EOF'
---
name: demo
description: smoke-test skill
---
demo skill body
EOF

OPEN_USER="$HOME/.config/opencode/skills/demo"
SRC="$WORK/.homonto/catalog/skills/handoff"

# ---------------------------------------------------------------- user scope
log "user scope: apply"
printf '[skills.demo]\nsource = "builtin:handoff"\nscope = "user"\n' > homonto.toml
homonto apply --yes

[ -L "$OPEN_USER" ]   || fail "opencode user link not created"
[ "$(readlink "$OPEN_USER")" = "$SRC" ] || fail "user link points at $(readlink "$OPEN_USER"), want $SRC"

log "user scope: status + doctor"
homonto status
homonto doctor 2>&1 | tee /tmp/doctor.out
grep -q 'ok: skill "demo" linked (opencode)' /tmp/doctor.out || fail "doctor did not confirm opencode link"

# ------------------------------------------------------------- init command
log "init: scaffolds a fresh repo"
IWORK="$(mktemp -d)"
homonto init "$IWORK"
[ -f "$IWORK/homonto.toml" ]                 || fail "init did not create homonto.toml"
[ -f "$IWORK/.gitignore" ]                   || fail "init did not create .gitignore"
[ -f "$IWORK/.env.example" ]                || fail "init did not create .env.example"
[ ! -e "$IWORK/homonto" ]                   || fail "init created unused local content directory"

printf '\nSMOKE PASS\n'
