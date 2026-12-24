package agentfm

import (
	"strings"
	"testing"
)

func TestRenderAntigravityCapabilitiesAndPolicy(t *testing.T) {
	reviewerSrc := []byte(`---
description: Read-only reviewer
homonto:
  read_only: true
  bash: false
  network: false
  dialogs: false
  spawn: []
---
Body.
`)
	out, err := Render("no-reviewer", reviewerSrc, "antigravity", &RenderContext{
		Overrides: map[string]ModelSpec{"no-reviewer": {Model: "flash"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	for _, want := range []string{
		`model: "flash"`,
		"mainAgent: false",
		"subagent: true",
		"tools: [read_file, send_message]",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in:\n%s", want, text)
		}
	}
	p, ok, err := AntigravityPolicyOf(out)
	if err != nil || !ok {
		t.Fatalf("AntigravityPolicyOf: ok=%v err=%v", ok, err)
	}
	if !p.ReadOnly || !p.NoBash || !p.NoNetwork || !p.NoDialogs || p.Coordinator {
		t.Fatalf("unexpected policy flags: %+v", p)
	}
	if d := p.Evaluate("write_file", map[string]any{"Path": "/p/a.go"}, "/p", "/p"); d.Action != "deny" {
		t.Fatalf("write_file = %+v, want deny", d)
	}
	if d := p.Evaluate("run_command", map[string]any{"CommandLine": "ls"}, "/p", "/p"); d.Action != "deny" {
		t.Fatalf("run_command = %+v, want deny", d)
	}
	if d := p.Evaluate("search_web", map[string]any{"query": "x"}, "/p", "/p"); d.Action != "deny" {
		t.Fatalf("search_web = %+v, want deny", d)
	}
	if d := p.Evaluate("ask_question", map[string]any{}, "/p", "/p"); d.Action != "deny" {
		t.Fatalf("ask_question = %+v, want deny", d)
	}
	if d := p.Evaluate("invoke_subagent", map[string]any{"TypeName": "x"}, "/p", "/p"); d.Action != "deny" {
		t.Fatalf("invoke_subagent = %+v, want deny", d)
	}
}

func TestRenderAntigravityCoordinatorGetsMCP(t *testing.T) {
	coordSrc := []byte(`---
description: Coordinator
homonto:
  dialogs: true
  spawn:
    - no-implementer
---
Coord.
`)
	out, err := Render("homonto", coordSrc, "antigravity", nil)
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if !strings.Contains(text, "mainAgent: true\nsubagent: false") || strings.Contains(text, "\ntools:") {
		t.Fatalf("coordinator must retain native MCP access:\n%s", text)
	}
	p, ok, err := AntigravityPolicyOf(out)
	if err != nil || !ok {
		t.Fatalf("AntigravityPolicyOf: ok=%v err=%v", ok, err)
	}
	if !p.Coordinator {
		t.Fatalf("expected coordinator flag")
	}
	if d := p.Evaluate("invoke_subagent", map[string]any{"Subagents": []any{map[string]any{"TypeName": "no-implementer"}}}, "/p", "/p"); d.Action != "" {
		t.Fatalf("allowed spawn denied: %+v", d)
	}
	if d := p.Evaluate("invoke_subagent", map[string]any{"TypeName": "evil"}, "/p", "/p"); d.Action != "deny" {
		t.Fatalf("disallowed spawn allowed: %+v", d)
	}
}

func TestAntigravityModelPlacement(t *testing.T) {
	src := []byte("---\ndescription: Worker\nhomonto:\n  read_only: true\n---\nBody.\n")
	for _, tc := range []struct {
		spec             ModelSpec
		native, dispatch string
	}{
		{ModelSpec{Model: "flash_lite"}, "flash_lite", ""},
		{ModelSpec{Model: "Gemini Neon", Effort: "xhigh"}, "", "Gemini Neon (XHigh)"},
		{ModelSpec{Model: "Gemini Hydrogen (Low)"}, "", "Gemini Hydrogen (Low)"},
	} {
		out, err := Render("to-explorer", src, "antigravity", &RenderContext{
			Overrides: map[string]ModelSpec{"to-explorer": tc.spec},
		})
		if err != nil {
			t.Fatal(err)
		}
		p, ok, err := AntigravityPolicyOf(out)
		if err != nil || !ok || p.Model != tc.dispatch {
			t.Errorf("%+v: dispatch model = %q, policy=%v, err=%v", tc.spec, p.Model, ok, err)
		}
		text := string(out)
		if strings.Contains(text, "\neffort:") || strings.Contains(text, "\nmodel:") != (tc.native != "") ||
			tc.native != "" && !strings.Contains(text, `model: "`+tc.native+`"`) {
			t.Errorf("%+v: unexpected static fields in %s", tc.spec, text)
		}
	}
}
