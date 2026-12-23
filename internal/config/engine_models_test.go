package config

import (
	"strings"
	"testing"
)

func TestEngineModelValidationAndLegacyNoExplorer(t *testing.T) {
	for _, tc := range []struct{ doc, want string }{
		{"[subagents.engine.explorr.opencode]\nmodel = 'x'", "unknown configuration fields"},
		{"[subagents.engine.explorer.missing]\nmodel = 'x'", "unknown configuration fields"},
		{"[subagents.engine.explorer.opencode]\nmodel = 'x#high'", "#variant"},
		{"[subagents.engine.to.explorer.claude]\nvariant = 'high'", "Claude Code"},
		{"[subagents.engine.explorer.opencode]\nmodel = \"abc\\nxyz\"", "controls or line breaks"},
		{"[subagents.foo.explorer.opencode]\nmodel = 'x'", "nested engine roles"},
	} {
		if _, err := loadDocCfg(t, tc.doc); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: error = %v, want %q", tc.doc, err, tc.want)
		}
	}
	c, err := loadDocCfg(t, `[engines.no]
source = "builtin:no"
scope = "project"
[subagents.no-implementer.opencode]
model = "provider/implementer"
variant = "high"
[subagents.no-reviewer.opencode]
model = "provider/reviewer"
`)
	if err != nil {
		t.Fatal(err)
	}
	r := c.SubagentOverridesFor("opencode", map[string]bool{"no-explorer": true})["no-explorer"]
	if r.Model != "provider/implementer" || r.Variant != "high" {
		t.Fatalf("legacy explorer route = %+v", r)
	}
}

func TestNestedEngineRolePrecedenceAndEffort(t *testing.T) {
	c, err := loadDocCfg(t, `harnesses = ["claude"]
[engines.to]
source = "builtin:to"
scope = "project"
[subagents.engine.explorer.claude]
model = "sonnet"
effort = "low"
[subagents.engine.to.explorer.claude]
effort = "high"
[subagents.to-explorer.claude]
model = "opus"
`)
	if err != nil {
		t.Fatal(err)
	}
	r := c.SubagentOverridesFor("claude", map[string]bool{"to-explorer": true})["to-explorer"]
	if r.Model != "opus" || r.Effort != "high" {
		t.Fatalf("merged route = %+v", r)
	}
}

func TestEngineRoleFallbacksAreUniform(t *testing.T) {
	for _, engine := range []string{"no", "to", "onto"} {
		t.Run(engine, func(t *testing.T) {
			c := &Config{
				EngineRoleDefaults: EngineRoles{Implementer: &EngineRole{OpenCode: EngineModelRoute{Model: "shared/writer"}}, Reviewer: &EngineRole{OpenCode: EngineModelRoute{Model: "shared/reviewer"}}},
				Subagents: map[string]Subagent{
					engine + "-implementer": {OpenCode: ModelRoute{Model: "specific/writer", Variant: "high"}},
					engine + "-skeptic":     {OpenCode: ModelRoute{Variant: "low"}},
				},
			}
			installed := map[string]bool{engine + "-explorer": true, engine + "-skeptic": true}
			routes := c.SubagentOverridesFor("opencode", installed)
			if got := routes[engine+"-explorer"]; got.Model != "specific/writer" || got.Variant != "high" {
				t.Errorf("explorer = %+v", got)
			}
			if got := routes[engine+"-skeptic"]; got.Model != "shared/reviewer" || got.Variant != "low" {
				t.Errorf("skeptic = %+v", got)
			}
			c.EngineRoleDefaults.Explorer = &EngineRole{OpenCode: EngineModelRoute{Model: "shared/explorer"}}
			c.EngineRoleDefaults.Skeptic = &EngineRole{OpenCode: EngineModelRoute{Model: "shared/skeptic"}}
			routes = c.SubagentOverridesFor("opencode", installed)
			if got := routes[engine+"-explorer"]; got.Model != "shared/explorer" || got.Variant != "" {
				t.Errorf("explicit explorer default = %+v", got)
			}
			if got := routes[engine+"-skeptic"]; got.Model != "shared/skeptic" || got.Variant != "low" {
				t.Errorf("explicit skeptic default = %+v", got)
			}
		})
	}
}
