package agentfm

import (
	"os"
	"path/filepath"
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

func TestGenericPolicyClassifiesToolAliasesAndDeniesUnknown(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	reviewer := GenericPolicy{ReadOnly: true, NoBash: true, NoNetwork: true, NoDialogs: true, NoSpawn: true}
	for _, tool := range []string{
		"MultiEdit", "NotebookEdit", "apply_patch", "WRITE", "Bash", "webfetch", "web_search",
		"Task", "Agent", "spawn_agent", "AskUserQuestion", "mcp__fs__write_file", "brand_new_tool",
	} {
		args := map[string]any{"path": "a", "agent": "no-reviewer", "command": "ls"}
		if d := reviewer.Evaluate(tool, args, root, root); d.Action != "deny" {
			t.Errorf("reviewer %s = %+v, want deny", tool, d)
		}
	}
	for _, tool := range []string{"Read", "Grep", "TodoWrite"} {
		if d := reviewer.Evaluate(tool, map[string]any{"path": "a"}, root, root); d.Action != "" {
			t.Errorf("reviewer %s = %+v, want allow", tool, d)
		}
	}
	if d := (GenericPolicy{Coordinator: true}).Evaluate("brand_new_tool", nil, root, root); d.Action != "" {
		t.Errorf("coordinator unknown tool = %+v, want allow", d)
	}
	spawn := []string{"no-reviewer"}
	batch := map[string]any{"agent": "no-reviewer", "tasks": []any{map[string]any{"agent": "rogue"}}}
	if d := (GenericPolicy{Coordinator: true, Spawn: &spawn}).Evaluate("subagent", batch, root, root); d.Action != "deny" {
		t.Errorf("batch with an unlisted worker = %+v, want deny", d)
	}
}

func TestGenericPolicyDirectoryLimits(t *testing.T) {
	t.Parallel()
	root, outside := t.TempDir(), t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	records := filepath.Join(root, "records")
	p := GenericPolicy{Scoped: true, EditDeny: []string{records}, ExternalDeny: []string{records}}
	for _, tc := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"write", map[string]any{"path": "a.go"}, ""},
		{"write", map[string]any{"path": "link/new.txt"}, "deny"},
		{"read", map[string]any{"path": "link/secret"}, "deny"},
		{"edit", map[string]any{"filePath": filepath.Join(outside, "x")}, "deny"},
		{"edit", map[string]any{"path": "a.go", "file_path": filepath.Join(outside, "x")}, "deny"},
		{"edit", map[string]any{"target": "a.go"}, "deny"},
		{"write", map[string]any{"path": "~/.bashrc"}, "deny"},
		{"write", map[string]any{"path": "records/plan.md"}, "deny"},
		{"read", map[string]any{"path": "records/plan.md"}, ""},
		{"grep", map[string]any{"pattern": "/etc"}, ""},
		{"glob", map[string]any{"pattern": "**/*.go"}, ""},
		{"glob", map[string]any{"pattern": outside + "/*"}, "deny"},
		{"glob", map[string]any{"pattern": "../*"}, "deny"},
		{"apply_patch", map[string]any{"patch": "*** Begin Patch\n*** Update File: a.go\n*** End Patch"}, ""},
		{"apply_patch", map[string]any{"patch": "*** Begin Patch\n*** Add File: link/x\n*** End Patch"}, "deny"},
	} {
		if d := p.Evaluate(tc.tool, tc.args, root, root); d.Action != tc.want {
			t.Errorf("%s %v = %+v, want %q", tc.tool, tc.args, d, tc.want)
		}
	}
}
