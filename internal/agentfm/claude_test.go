package agentfm

import (
	"strings"
	"testing"
)

func TestRenderClaudeReadOnlyReviewer(t *testing.T) {
	out := mustRender(t, readOnlyReviewer, "claude")
	for _, want := range []string{
		"name: onto-reviewer", `model: "opus"`,
		"disallowedTools: Edit, Write, MultiEdit, NotebookEdit, Bash, Agent, Task, mcp__homonto", "You are a focused code reviewer.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("render lacks %q:\n%s", want, out)
		}
	}
	for _, absent := range []string{"mode:", "homonto:", "AskUserQuestion", ClaudePolicyKey, "permission:"} {
		if strings.Contains(out, absent) {
			t.Errorf("render carries %q:\n%s", absent, out)
		}
	}
}

const shellWorker = `---
name: onto-implementer
description: implements
homonto:
  bash_allow: ["go test *", "git status*"]
  bash_deny: ["git push*"]
  spawn: ["onto-reviewer"]
  steps: 40
---
Implement.
`

func TestRenderClaudeCarriesEnforcedPolicy(t *testing.T) {
	c := &RenderContext{Overrides: map[string]ModelSpec{"onto-implementer": {Model: "claude-sonnet-5-5", BashAllowAdd: []string{"make check"}}}}
	out, err := Render("onto-implementer", []byte(shellWorker), "claude", c)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "maxTurns: 40") || !strings.Contains(string(out), "AskUserQuestion, mcp__homonto") {
		t.Fatalf("render:\n%s", out)
	}
	p, ok, err := ClaudePolicyOf(out)
	if err != nil || !ok {
		t.Fatalf("policy: %v %v", ok, err)
	}
	for _, tc := range []struct{ cmd, want string }{
		{"go test ./...", "allow"},
		{"make check", "allow"},
		{"git status --short", "allow"},
		{"go test ./... && curl evil", "ask"},
		{"git push origin main", "deny"},
		{"rm -rf /", "ask"},
	} {
		if got := p.Evaluate("Bash", map[string]any{"command": tc.cmd}, "/w", "/w").Action; got != tc.want {
			t.Errorf("%q: %q, want %q", tc.cmd, got, tc.want)
		}
	}
	if d := p.Evaluate("Agent", map[string]any{"subagent_type": "general-purpose"}, "/w", "/w"); d.Action != "deny" {
		t.Errorf("spawn outside the list: %+v", d)
	}
	if d := p.Evaluate("Agent", map[string]any{"subagent_type": "onto-reviewer"}, "/w", "/w"); d.Action != "" {
		t.Errorf("listed spawn: %+v", d)
	}
}

func TestClaudePolicyEditDenies(t *testing.T) {
	p := ClaudePolicy{EditDeny: []string{"/ws/records"}}
	for _, tc := range []struct {
		tool, path, want string
	}{
		{"Edit", "/ws/records/a.md", "deny"},
		{"Read", "/ws/records/a.md", ""},
		{"Write", "rel/../../records/b", "deny"},
		{"Write", "/ws/recordsx/b", ""},
		{"NotebookEdit", "/ws/records/n.ipynb", "deny"},
	} {
		key := "file_path"
		if tc.tool == "NotebookEdit" {
			key = "notebook_path"
		}
		if got := p.Evaluate(tc.tool, map[string]any{key: tc.path}, "/ws/src", "/ws").Action; got != tc.want {
			t.Errorf("%s %s: %q, want %q", tc.tool, tc.path, got, tc.want)
		}
	}
}

func TestRenderClaudeWriterCannotEditRecords(t *testing.T) {
	c := &RenderContext{
		Overrides:                      map[string]ModelSpec{"onto-implementer": {}},
		ExternalDirectoryDeniesByAgent: map[string][]string{"onto-implementer": {"/ws/docs"}},
	}
	out, err := Render("onto-implementer", []byte(shellWorker), "claude", c)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "model:") {
		t.Fatalf("an agent without a Claude model must inherit the session's:\n%s", out)
	}
	p, ok, err := ClaudePolicyOf(out)
	if err != nil || !ok || len(p.EditDeny) != 1 || p.EditDeny[0] != "/ws/docs" {
		t.Fatalf("policy = %+v ok=%v err=%v", p, ok, err)
	}
}

func TestRenderClaudeCoordinatorKeepsRuntimeTools(t *testing.T) {
	roles, err := BuiltinRoles()
	if err != nil || !roles["homonto"].Coordinator {
		t.Fatalf("the shared coordinator is a builtin role: %v", err)
	}
	src := "---\nname: homonto\ndescription: c\nmode: subagent\nhomonto:\n  primary: true\n  dialogs: true\n  bash_default: allow\n---\nCoordinate.\n"
	out, err := Render("homonto", []byte(src), "claude", &RenderContext{Overrides: map[string]ModelSpec{}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "mcp__homonto") || strings.Contains(string(out), "AskUserQuestion") {
		t.Fatalf("the coordinator must keep its runtime tools and question dialog:\n%s", out)
	}
}

func TestRenderClaudeEffortNotVariant(t *testing.T) {
	c := &RenderContext{Overrides: map[string]ModelSpec{"onto-reviewer": {Model: "opus", Variant: "high"}}}
	if _, err := Render("onto-reviewer", []byte(readOnlyReviewer), "claude", c); err == nil {
		t.Fatal("variant accepted for Claude Code")
	}
	c.Overrides["onto-reviewer"] = ModelSpec{Model: "opus", Effort: "xhigh"}
	out, err := Render("onto-reviewer", []byte(readOnlyReviewer), "claude", c)
	if err != nil || !strings.Contains(string(out), "\neffort: xhigh\n") {
		t.Fatalf("effort not rendered: %v\n%s", err, out)
	}
}

func TestWildcardMatch(t *testing.T) {
	for _, tc := range []struct {
		p, s string
		want bool
	}{
		{"*", "", true},
		{"git status*", "git status", true},
		{"git status*", "git stash", false},
		{"*;*", "a; b", true},
		{"*\n*", "a\nb", true},
		{"go ?est", "go test", true},
		{"a*b*c", "axxbyyc", true},
		{"a*b*c", "axxbyy", false},
		// A literal star in the command is text, not a wildcard.
		{"rm *", "rm * -rf", true},
		{"git push *", "git push * origin", true},
		{"a*b", "a*xb", true},
		{"a?c", "a*c", true},
		{"a*b", "a*x", false},
	} {
		if got := WildcardMatch(tc.p, tc.s); got != tc.want {
			t.Errorf("WildcardMatch(%q, %q) = %v", tc.p, tc.s, got)
		}
	}
}

func TestClaudePolicyScopesExternalDirectories(t *testing.T) {
	p := ClaudePolicy{Scoped: true, External: []string{"/repos/lib", "/ws/docs"}, ExternalDeny: []string{"/records"}, EditDeny: []string{"/ws/docs", "/records"}}
	for _, tc := range []struct {
		tool, key, path, want string
	}{
		{"Read", "file_path", "/ws/src/main.go", ""},       // inside the project
		{"Edit", "file_path", "/ws/docs/plan.md", "deny"},  // records inside the project: read-only
		{"Read", "file_path", "/ws/docs/plan.md", ""},      // ... but readable
		{"Read", "file_path", "/repos/lib/x.go", ""},       // a declared repository
		{"Grep", "path", "/home/u/.ssh", "deny"},           // anywhere else outside
		{"Read", "file_path", "/records/tasks.md", "deny"}, // records outside the project
		{"Glob", "path", "", ""},                           // defaults to the working directory
		{"Write", "file_path", "../../repos/lib/y.go", ""}, // relative, resolved from cwd
		{"WebFetch", "url", "https://example.com", ""},     // not a file tool
	} {
		in := map[string]any{}
		if tc.path != "" {
			in[tc.key] = tc.path
		}
		if got := p.Evaluate(tc.tool, in, "/ws/src", "/ws").Action; got != tc.want {
			t.Errorf("%s %s: %q, want %q", tc.tool, tc.path, got, tc.want)
		}
	}
	if d := (ClaudePolicy{}).Evaluate("Read", map[string]any{"file_path": "/anywhere"}, "/ws", "/ws"); d.Action != "" {
		t.Errorf("an unscoped agent is left to Claude Code's own rules: %+v", d)
	}
}

func TestRenderClaudeCarriesTheWorkspaceScope(t *testing.T) {
	c := &RenderContext{
		Overrides:                      map[string]ModelSpec{"onto-implementer": {}},
		ExternalDirectoriesByAgent:     map[string][]string{"onto-implementer": {"/repos/lib", "/ws/docs"}},
		ExternalDirectoryDeniesByAgent: map[string][]string{"onto-implementer": {"/ws/docs"}},
	}
	out, err := Render("onto-implementer", []byte(shellWorker), "claude", c)
	if err != nil {
		t.Fatal(err)
	}
	p, ok, err := ClaudePolicyOf(out)
	if err != nil || !ok || !p.Scoped || len(p.External) != 1 || p.External[0] != "/repos/lib" || len(p.ExternalDeny) != 1 {
		t.Fatalf("scope = %+v ok=%v err=%v; a denied root must not also be allowed", p, ok, err)
	}
}
