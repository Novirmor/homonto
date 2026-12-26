package agentfm

import (
	"strings"
	"testing"
)

func TestRenderGenericReadOnlyWorkerAndPolicy(t *testing.T) {
	t.Parallel()
	src := `---
description: Reviewer
homonto:
  read_only: true
  bash: false
  network: false
  dialogs: false
  spawn: []
---

Body.
`
	out, err := Render("no-reviewer", []byte(src), "generic", &RenderContext{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), GenericPolicyKey+":") {
		t.Fatalf("expected %s in frontmatter:\n%s", GenericPolicyKey, out)
	}
	p, ok, err := GenericPolicyOf(out)
	if err != nil || !ok {
		t.Fatalf("GenericPolicyOf = (%+v, %v, %v)", p, ok, err)
	}
	if d := p.Evaluate("write_file", map[string]any{"path": "a.go"}, "/tmp/proj", "/tmp/proj"); d.Action != "deny" {
		t.Fatalf("expected read-only write deny, got %+v", d)
	}
	if d := p.Evaluate("bash", map[string]any{"command": "ls"}, "/tmp/proj", "/tmp/proj"); d.Action != "deny" {
		t.Fatalf("expected bash deny, got %+v", d)
	}
	if d := p.Evaluate("homonto_status", nil, "/tmp/proj", "/tmp/proj"); d.Action != "deny" {
		t.Fatalf("expected runtime tool deny for non-coordinator, got %+v", d)
	}
}

func TestRenderGenericCoordinatorAllowsRuntimeAndSpawnList(t *testing.T) {
	t.Parallel()
	src := `---
description: Coordinator
homonto:
  bash_default: allow
  dialogs: true
  spawn:
    - no-reviewer
---

Body.
`
	out, err := Render("homonto", []byte(src), "generic", &RenderContext{})
	if err != nil {
		t.Fatal(err)
	}
	p, ok, err := GenericPolicyOf(out)
	if err != nil || !ok {
		t.Fatalf("GenericPolicyOf = (%+v, %v, %v)", p, ok, err)
	}
	if d := p.Evaluate("homonto_status", nil, "/tmp/proj", "/tmp/proj"); d.Action != "" {
		t.Fatalf("expected coordinator runtime tool allow, got %+v", d)
	}
	if d := p.Evaluate("task", map[string]any{"agent": "no-reviewer"}, "/tmp/proj", "/tmp/proj"); d.Action != "" {
		t.Fatalf("expected allowed spawn, got %+v", d)
	}
	if d := p.Evaluate("task", map[string]any{"agent": "rogue"}, "/tmp/proj", "/tmp/proj"); d.Action != "deny" {
		t.Fatalf("expected unallowed spawn deny, got %+v", d)
	}
}
