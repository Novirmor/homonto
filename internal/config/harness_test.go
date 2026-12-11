package config

import (
	"slices"
	"strings"
	"testing"
)

func TestHarnessesDefaultOmittedTargets(t *testing.T) {
	c, err := loadDocCfg(t, `
harnesses = ["opencode", "claude"]

[engines.no]
source = "builtin:no"
scope = "project"

[skills.handoff]
source = "builtin:handoff"
scope = "project"
targets = ["opencode"]

[subagents.no-reviewer.opencode]
model = "anthropic/claude-opus-4-8"

[subagents.no-implementer.opencode]
model = "anthropic/claude-opus-4-8"
`)
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Engines["no"].Targets; !slices.Equal(got, []string{"opencode", "claude"}) {
		t.Fatalf("engine targets = %v, want the harness set", got)
	}
	if got := c.Packages["no"].Targets; !slices.Equal(got, []string{"opencode", "claude"}) {
		t.Fatalf("package targets = %v, want the harness set", got)
	}
	if got := c.Skills["handoff"].Targets; !slices.Equal(got, []string{"opencode"}) {
		t.Fatalf("explicit targets were replaced: %v", got)
	}
	if got := c.Subagents["no-reviewer"].Targets; len(got) != 0 {
		t.Fatalf("a tune-only entry projects nothing and must stay untargeted, got %v", got)
	}
	if !c.TargetsHarness(HarnessClaude) || !c.TargetsHarness(HarnessOpenCode) {
		t.Fatal("both harnesses are targeted")
	}
}

func TestNoHarnessesMeansOpenCodeAlone(t *testing.T) {
	c, err := loadDocCfg(t, "[skills.handoff]\nsource = \"builtin:handoff\"\nscope = \"project\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Skills["handoff"].Targets) != 0 || c.TargetsHarness(HarnessClaude) || !c.TargetsHarness(HarnessOpenCode) {
		t.Fatalf("an existing config must keep projecting to OpenCode alone: %#v", c.Skills["handoff"])
	}
}

func TestClaudeOnlyDoesNotEnableOpenCodeWorkflowContext(t *testing.T) {
	c, err := loadDocCfg(t, "harnesses = [\"claude\"]\n[engines.to]\nsource = \"builtin:to\"\nscope = \"project\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if c.WorkflowContextEnabled() {
		t.Fatal("the OpenCode workflow plugin must not install for a Claude-only engine")
	}
}

func TestClaudeAgentsMayOmitTheirModel(t *testing.T) {
	if _, err := loadDocCfg(t, "harnesses = [\"claude\"]\n[engines.no]\nsource = \"builtin:no\"\nscope = \"project\"\n"); err != nil {
		t.Fatalf("a Claude Code agent inherits the session model: %v", err)
	}
	_, err := loadDocCfg(t, "harnesses = [\"opencode\"]\n[engines.no]\nsource = \"builtin:no\"\nscope = \"project\"\n")
	if err == nil || !strings.Contains(err.Error(), "model is required") {
		t.Fatalf("OpenCode agents still require a model, got %v", err)
	}
}

func TestHarnessesRejectsUnknownAndRepeated(t *testing.T) {
	for doc, want := range map[string]string{
		`harnesses = ["codex"]`:            `unknown harness "codex"`,
		`harnesses = ["claude", "claude"]`: `lists "claude" twice`,
	} {
		err := loadDoc(t, doc+"\n")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: error %v, want %q", doc, err, want)
		}
	}
}

func TestClaudeAgentsTakeAnEffort(t *testing.T) {
	c, err := loadDocCfg(t, "harnesses = [\"claude\"]\n[engines.no]\nsource = \"builtin:no\"\nscope = \"project\"\n[subagents.no-reviewer.claude]\nmodel = \"opus\"\neffort = \"max\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Subagents["no-reviewer"].Claude.Effort; got != "max" {
		t.Fatalf("effort = %q", got)
	}
}

func TestClaudeModelRejectsEdgeControls(t *testing.T) {
	_, err := loadDocCfg(t, `
harnesses = ["claude"]

[subagents.no-reviewer.claude]
model = "opus\n"
`)
	if err == nil || !strings.Contains(err.Error(), "subagents.no-reviewer.claude model must not contain controls") {
		t.Fatalf("err = %v, want the control-character rejection", err)
	}
}
