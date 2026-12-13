package antigravity

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Novirmor/homonto/internal/config"
)

// Binding describes what the config root's Antigravity plugin carries for
// homonto: the agent-policy hook whenever a rendered builtin subagent targets
// antigravity, and the workflow runtime (MCP server + lifecycle hooks + rules)
// whenever a builtin engine or workflow with a coordinator targets it.
type Binding struct {
	ConfigPath  string
	AgentDirs   []string
	PolicyHook  bool
	Runtime     bool
	Coordinator string
	Hosts       []string
	HUD         bool
}

var runtimePackages = []string{"builtin:onto", "builtin:to", "builtin:h"}

// BindingFor derives the binding from the config.
func BindingFor(c *config.Config) Binding {
	var b Binding
	for _, r := range c.Packages {
		if !slices.Contains(r.TargetsOrAll(), Tool) {
			continue
		}
		if slices.Contains(runtimePackages, r.Source) {
			b.Runtime = true
		}
		if r.Source == "builtin:h" {
			b.Hosts = []string{"github"}
		}
	}
	entries, err := c.ExpandedSubagentEntriesForTool(Tool)
	if err != nil {
		return Binding{}
	}
	for _, e := range entries {
		name, ok := config.SubagentCatalogName(e.Resource.Source)
		if !ok || e.Repo != "" {
			continue
		}
		b.PolicyHook = true
		if name == "homonto" {
			b.Coordinator = e.Name
		}
	}
	plugin, declared := c.OwnPlugin(Tool, config.PluginHomonto)
	if b.Coordinator == "" || (declared && !plugin.IsEnabled()) {
		b.Runtime, b.Hosts = false, nil
	}
	b.HUD = c.HUDEnabled(Tool)
	return b
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'" }

// HookCommand is the command every Antigravity homonto hook runs.
func (b Binding) HookCommand() string {
	parts := []string{"homonto", "runtime", "hook", "--harness", "antigravity", "--config", shellQuote(b.ConfigPath)}
	for _, dir := range b.AgentDirs {
		if dir != "" {
			parts = append(parts, "--agents-dir", shellQuote(dir))
		}
	}
	if b.Coordinator != "" {
		parts = append(parts, "--coordinator", shellQuote(b.Coordinator))
	}
	return strings.Join(parts, " ")
}

// desiredPluginFiles returns the plugin files under .agents/plugins/homonto/
// keyed by state key ("projplugin.<name>").
func (b Binding) desiredPluginFiles() map[string]string {
	out := map[string]string{}
	if !b.PolicyHook && !b.Runtime {
		return out
	}
	out["projplugin.plugin"] = mustJSONPretty(map[string]any{
		"name": "homonto",
	})

	cmd := b.HookCommand()
	hooksDoc := map[string]any{}
	if b.PolicyHook {
		hooksDoc["homonto-policy"] = map[string]any{
			"PreToolUse": []any{
				map[string]any{
					"matcher": "*",
					"hooks": []any{
						map[string]any{"type": "command", "command": cmd, "timeout": 10},
					},
				},
			},
			"PostToolUse": []any{
				map[string]any{
					"matcher": "ask_question|invoke_subagent|run_command|mcp__.*",
					"hooks": []any{
						map[string]any{"type": "command", "command": cmd, "timeout": 10},
					},
				},
			},
		}
	}
	if b.Runtime {
		hooksDoc["homonto-runtime"] = map[string]any{
			"SessionStart": []any{
				map[string]any{"type": "command", "command": cmd, "timeout": 10},
			},
			"PreInvocation": []any{
				map[string]any{"type": "command", "command": cmd, "timeout": 10},
			},
			"Stop": []any{
				map[string]any{"type": "command", "command": cmd, "timeout": 10},
			},
		}
	}
	out["projplugin.hooks"] = mustJSONPretty(hooksDoc)

	if b.Runtime {
		args := []string{"runtime", "mcp", "--harness", "antigravity", "--config", b.ConfigPath}
		for _, h := range b.Hosts {
			args = append(args, "--host", h)
		}
		out["projplugin.mcp"] = mustJSONPretty(map[string]any{
			"mcpServers": map[string]any{
				RuntimeServer: map[string]any{
					"command": "homonto",
					"args":    args,
				},
			},
		})
		out["projplugin.rules"] = coordinatorRules(b)
	}
	return out
}

func coordinatorRules(b Binding) string {
	coord := b.Coordinator
	if coord == "" {
		coord = "homonto"
	}
	return strings.TrimSpace(`# Homonto on Antigravity

You are the ` + coord + ` coordinator. Follow the homonto workflow rules:
- Use ` + "`ask_question`" + ` for all user decisions and publication approvals.
- Use ` + "`define_subagent`" + ` and ` + "`invoke_subagent`" + ` to dispatch workers defined under ` + "`.agents/plugins/homonto/agents/`" + `.
- Read-only workers (explorers, reviewers, skeptics) must be defined with ` + "`EnableWriteTools: false`" + ` and ` + "`EnableMCPTools: false`" + `.
- Only the coordinator may call ` + "`homonto_*`" + ` MCP tools, commit, or publish.
- Workflow commands live under ` + "`.agents/plugins/homonto/commands/`" + ` and skills under ` + "`.agents/skills/`" + `.
`) + "\n"
}

func pluginFilePath(projectRoot, key string) string {
	base := filepath.Join(projectRoot, ".agents", "plugins", "homonto")
	switch key {
	case "projplugin.plugin":
		return filepath.Join(base, "plugin.json")
	case "projplugin.hooks":
		return filepath.Join(base, "hooks.json")
	case "projplugin.mcp":
		return filepath.Join(base, "mcp_config.json")
	case "projplugin.rules":
		return filepath.Join(base, "rules", "AGENTS.md")
	default:
		return ""
	}
}

func mustJSONPretty(v any) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b) + "\n"
}
