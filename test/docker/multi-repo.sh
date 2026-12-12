#!/bin/sh
# Suite: multi-repo — status attributes drift to the declared repository it is
# in (ADR 0024 stage 2) through the real binary. Where apply writes across
# repositories, and that an undeclared sibling is untouched, is pinned by
# test/projection.
set -eu

SUITE=multi-repo
. "$(dirname "$0")/lib.sh"

log "disposable home + config repo with two sibling git worktrees"
HOME="$(mktemp -d)"
export HOME
BASE="$(mktemp -d)"
CFG="$BASE/cfg"
SVC="$BASE/svc"
OTHER="$BASE/other"
mkdir -p "$CFG/homonto/skills/cfg-skill" "$CFG/homonto/skills/svc-skill" "$SVC" "$OTHER"
for r in "$SVC" "$OTHER"; do
  mkdir -p "$r/.git"
done

printf -- '---\nname: cfg-skill\ndescription: config repo skill\n---\nbody\n' > "$CFG/homonto/skills/cfg-skill/SKILL.md"
printf -- '---\nname: svc-skill\ndescription: svc repo skill\n---\nbody\n' > "$CFG/homonto/skills/svc-skill/SKILL.md"

cat > "$CFG/homonto.toml" <<EOF
[repos]
svc = "../svc"

[skills.cfg-skill]
source = "builtin:handoff"
scope = "project"

[skills.svc-skill]
source = "builtin:handoff"
scope = "project"
repo = "svc"
EOF

log "apply projects into the declared repo"
"$HOMONTO" apply --yes --config "$CFG/homonto.toml" > /dev/null 2>&1 || fail "apply failed"

is_link "$SVC/.opencode/skills/svc-skill"

log "status attributes drift per repository"
rm "$SVC/.opencode/skills/svc-skill" && ln -s "$(mktemp -d)" "$SVC/.opencode/skills/svc-skill"
OUT3="$("$HOMONTO" status --config "$CFG/homonto.toml" 2>&1)" || true
printf '%s' "$OUT3" | grep -q "opencode@svc" || fail "status must attribute svc drift to opencode@svc: $OUT3"
ok "drift finding names the repository"

printf '\nSUITE PASS: %s\n' "$SUITE"
