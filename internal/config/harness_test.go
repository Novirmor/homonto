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

func TestOwnPluginsOnBothHarnesses(t *testing.T) {
	c, err := loadDocCfg(t, `
harnesses = ["opencode", "claude"]

[plugins.opencode.hud]

[plugins.claude.homonto]
config = { status_line = true }

[plugins.claude.hud]
enabled = false
`)
	if err != nil {
		t.Fatal(err)
	}
	if !c.HUDEnabled("opencode") || c.HUDEnabled("claude") {
		t.Fatalf("hud: opencode %v, claude %v", c.HUDEnabled("opencode"), c.HUDEnabled("claude"))
	}
	p, ok := c.OwnPlugin("claude", "homonto")
	if !ok || !p.Option("status_line") || p.Option("permission_suggestions") {
		t.Fatalf("claude homonto plugin = %+v, %v", p, ok)
	}
}

func TestOwnPluginRejections(t *testing.T) {
	for doc, want := range map[string]string{
		"[plugins.claude.homonto]\nconfig = { colour = true }\n":                                          `config key "colour" is unknown`,
		"[plugins.claude.homonto]\nconfig = { status_line = \"yes\" }\n":                                  "must be true or false",
		"[plugins.claude.hud]\nconfig = { status_line = true }\n":                                         "plugins.claude.hud takes no config",
		"[plugins.claude.a]\nsource = \"hud\"\n[plugins.claude.b]\nsource = \"hud\"\n":                    `both declare "hud"`,
		"[plugins.opencode.homonto]\nenabled = false\n[integrations.opencode]\nworkflow_context = true\n": "disagree",
	} {
		_, err := loadDocCfg(t, doc)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err = %v, want %q", doc, err, want)
		}
	}
}

func TestOwnOpenCodeHomontoPluginControlsWorkflowContext(t *testing.T) {
	c, err := loadDocCfg(t, "[plugins.opencode.homonto]\n")
	if err != nil {
		t.Fatal(err)
	}
	if !c.WorkflowContextEnabled() {
		t.Fatal("declaring [plugins.opencode.homonto] must turn workflow context on without a package")
	}
}

func TestAntigravityConfigAndValidation(t *testing.T) {
	c, err := loadDocCfg(t, `
harnesses = ["antigravity"]

[engines.no]
source = "builtin:no"
scope = "project"

[subagents.no-reviewer.antigravity]
model = "flash"

[plugins.antigravity.homonto]

[settings.antigravity.permissions]
allow = ["mcp(homonto_homonto/homonto_status)"]
ask = ["command(git push)"]
`)
	if err != nil {
		t.Fatal(err)
	}
	if !c.TargetsHarness(HarnessAntigravity) || c.TargetsHarness(HarnessOpenCode) {
		t.Fatalf("expected only antigravity targeted")
	}
	if got := c.Subagents["no-reviewer"].ModelOverrideFor(HarnessAntigravity).Model; got != "flash" {
		t.Fatalf("model = %q, want flash", got)
	}

	for doc, want := range map[string]string{
		"harnesses = [\"antigravity\"]\n[subagents.no-reviewer.antigravity]\nvariant = \"high\"\n": "does not use variants",
		"harnesses = [\"antigravity\"]\n[subagents.no-reviewer.antigravity]\neffort = \"turbo\"\n": "effort",
		"harnesses = [\"antigravity\"]\n[subagents.no-reviewer.antigravity]\nmodel = \"p/opus\"\n": "model",
		"[plugins.antigravity.other]\nsource = \"other\"\n":                                        "homonto manages only its own Antigravity plugins",
		"[settings.antigravity]\npermissions = true\n":                                             "must be a table",
		"[settings.antigravity]\n\"permissions.allow\" = []\n":                                     "literal",
		"[settings.antigravity.permissions]\nprompt = []\n":                                        "unknown settings.antigravity.permissions group",
		"[settings.antigravity.permissions]\nallow = '*'\n":                                        "must be a list",
		"[settings.antigravity.permissions]\nask = [42]\n":                                         "literal strings",
	} {
		if _, err := loadDocCfg(t, doc); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err = %v, want %q", doc, err, want)
		}
	}
}
