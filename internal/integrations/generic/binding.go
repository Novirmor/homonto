package generic

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Novirmor/homonto/internal/config"
)

// Tool is the adapter's state partition and target name.
const Tool = config.HarnessGeneric

// RuntimeServer is the mcpServers entry homonto owns for generic harnesses.
const RuntimeServer = "homonto"

// Binding describes what the config root's generic integration carries for
// homonto: the agent-policy hook whenever a rendered builtin subagent targets
// generic, and the workflow runtime (MCP server + lifecycle hooks + rules)
// whenever a builtin engine or workflow with a coordinator targets it.
type Binding struct {
	ConfigPath  string
	AgentDirs   []string
	PolicyHook  bool
	Runtime     bool
	Coordinator string
	Hosts       []string
	HUD         bool
	Layout      config.GenericLayout
}

var runtimePackages = []string{"builtin:onto", "builtin:to", "builtin:h"}

// BindingFor derives the binding from the config.
func BindingFor(c *config.Config) Binding {
	var b Binding
	b.Layout = c.GenericLayout()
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

// HookCommand is the command every generic homonto hook runs.
func (b Binding) HookCommand() string {
	parts := []string{"homonto", "runtime", "hook", "--harness", "generic", "--config", shellQuote(b.ConfigPath)}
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

// desiredFiles returns the generated config files (mcp, hooks, rules) keyed by
// state key ("genfile.<name>").
func (b Binding) desiredFiles() map[string]string {
	out := map[string]string{}
	if !b.PolicyHook && !b.Runtime {
		return out
	}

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
					"matcher": "*",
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
	out["genfile.hooks"] = mustJSONPretty(hooksDoc)

	if b.Runtime {
		args := []string{"runtime", "mcp", "--harness", "generic", "--config", b.ConfigPath}
		for _, h := range b.Hosts {
			args = append(args, "--host", h)
		}
		out["genfile.mcp"] = mustJSONPretty(map[string]any{
			"mcpServers": map[string]any{
				RuntimeServer: map[string]any{
					"command": "homonto",
					"args":    args,
				},
			},
		})
	}
	if b.Coordinator != "" {
		out["genfile.rules"] = coordinatorRules(b)
	}
	return out
}

func coordinatorRules(b Binding) string {
	coord := b.Coordinator
	if coord == "" {
		coord = "homonto"
	}
	return strings.TrimSpace(`# Homonto on Generic Harness

You are the `+coord+` coordinator. Follow the homonto workflow rules:
- Use your harness's native question tool for all user decisions and publication approvals.
- Read the installed coordinator instructions and expert inventory in `+"`"+filepath.ToSlash(filepath.Join(b.Layout.AgentsDir, coord+".md"))+"`"+`.
- Dispatch installed workers by their configured agent name. Never redefine a worker.
- Only the coordinator may call `+"`homonto_*`"+` MCP tools, commit, or publish.
- Commands live under `+"`"+b.Layout.CommandsDir+"`"+` and skills under `+"`"+b.Layout.SkillsDir+"`"+`.
`) + "\n"
}

func filePath(projectRoot string, layout config.GenericLayout, key string) string {
	if projectRoot == "" {
		return ""
	}
	switch key {
	case "genfile.mcp":
		return filepath.Join(projectRoot, filepath.FromSlash(layout.MCPFile))
	case "genfile.hooks":
		return filepath.Join(projectRoot, filepath.FromSlash(layout.HooksFile))
	case "genfile.rules":
		return filepath.Join(projectRoot, filepath.FromSlash(layout.RulesFile))
	default:
		return ""
	}
}

func mustJSONPretty(v any) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b) + "\n"
}
