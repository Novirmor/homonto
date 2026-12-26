package config

import (
	"strings"
	"testing"
)

func TestGenericLayoutDefaultsAndPiPreset(t *testing.T) {
	t.Parallel()
	c := &Config{}
	got := c.GenericLayout()
	if got.SkillsDir != ".agents/skills" || got.CommandsDir != ".agents/commands" || got.AgentsDir != ".agents/agents" ||
		got.MCPFile != ".agents/mcp.json" || got.HooksFile != ".agents/hooks.json" || got.RulesFile != ".agents/AGENTS.md" {
		t.Fatalf("unexpected default layout: %+v", got)
	}

	piCfg, err := Load(writeConfig(t, `
harnesses = ["generic"]

[settings.generic]
preset = "pi"
mcp_file = ".pi/custom-mcp.json"
`))
	if err != nil {
		t.Fatal(err)
	}
	pi := piCfg.GenericLayout()
	if pi.SkillsDir != ".pi/skills" || pi.CommandsDir != ".pi/prompts" || pi.AgentsDir != ".pi/agents" ||
		pi.MCPFile != ".pi/custom-mcp.json" || pi.HooksFile != ".pi/hooks.json" || pi.RulesFile != ".pi/AGENTS.md" {
		t.Fatalf("unexpected pi layout: %+v", pi)
	}
}

func TestValidateGenericSettingsRejectsInvalidValues(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		toml string
		want string
	}{
		{"unknown key", "[settings.generic]\nfoo = \"bar\"\n", "settings.generic.foo is unknown"},
		{"non-string", "[settings.generic]\npreset = 42\n", "must be a string"},
		{"unknown preset", "[settings.generic]\npreset = \"unknown\"\n", "preset \"unknown\" is unknown"},
		{"empty path", "[settings.generic]\nskills_dir = \"\"\n", "must not be empty"},
		{"abs path", "[settings.generic]\nmcp_file = \"/tmp/mcp.json\"\n", "must be a relative path"},
		{"escape path", "[settings.generic]\nhooks_file = \"../hooks.json\"\n", "must stay inside the project root"},
		{"git path", "[settings.generic]\nagents_dir = \".git/agents\"\n", "must not target .git"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(writeConfig(t, "harnesses = [\"generic\"]\n\n"+tc.toml))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}
