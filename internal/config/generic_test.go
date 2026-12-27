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
		{"path as cli", "[settings.generic]\ncli = \"./runner\"\n", "executable name"},
		{"command as cli", "[settings.generic]\ncli = \"run --host\"\n", "executable name"},
		{"unsupported format", "[settings.generic]\nmcp_format = \"xyz\"\n", "mcp_format"},
		{"user escape", "[settings.generic]\nuser_skills_dir = \"../skills\"\n", "must stay inside"},
		{"user overlap", "[settings.generic]\npreset = \"pi\"\nuser_commands_dir = \".pi/agent/skills\"\n", "overlap"},
		{"empty path", "[settings.generic]\nskills_dir = \"\"\n", "must not be empty"},
		{"abs path", "[settings.generic]\nmcp_file = \"/tmp/mcp.json\"\n", "must be a relative path"},
		{"escape path", "[settings.generic]\nhooks_file = \"../hooks.json\"\n", "must stay inside the project root"},
		{"git path", "[settings.generic]\nagents_dir = \".git/agents\"\n", "must not target .git"},
		{"duplicate file", "[settings.generic]\nhooks_file = \".agents/./mcp.json\"\n", "overlap"},
		{"file as parent", "[settings.generic]\npreset = \"pi\"\nmcp_file = \".pi\"\n", "overlap"},
		{"crush inherited directory", "[settings.generic]\npreset = \"crush\"\nhooks_file = \".crush/commands/hooks.json\"\n", "overlap"},
		{"kilo inherited file", "[settings.generic]\npreset = \"kilo\"\nrules_file = \".kilo/mcp.json\"\n", "overlap"},
		{"missing agent", "[subagents.typo.generic]\nmodel = \"x\"\n", "not installed"},
		{"local override", "[subagents.mine]\nsource = \"local:mine\"\n[subagents.mine.generic]\nmodel = \"x\"\n", "never rendered"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(writeConfig(t, "harnesses = [\"generic\"]\n\n"+tc.toml))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}

func TestGenericModelRouteNormalized(t *testing.T) {
	t.Parallel()
	cfg, err := Load(writeConfig(t, `harnesses = ["generic"]
[engines.to]
source = "builtin:to"
scope = "project"
[subagents.to-implementer.generic]
model = "  custom  "
effort = " high "
`))
	if err != nil {
		t.Fatal(err)
	}
	if r := cfg.Subagents["to-implementer"].Generic; r.Model != "custom" || r.Effort != "high" {
		t.Fatalf("unexpected model route: %+v", r)
	}
}
