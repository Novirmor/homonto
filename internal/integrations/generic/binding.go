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
	ConfigPath     string
	AgentDirs      []string
	PolicyHook     bool
	Runtime        bool
	Coordinator    string
	Hosts          []string
	HUD            bool
	hooksFormat    string
	coordinatorDir string
	commandDirs    []string
	skillDirs      []string
}

var runtimePackages = []string{"builtin:onto", "builtin:to", "builtin:h"}

// BindingFor derives the binding from the config.
func BindingFor(c *config.Config) Binding {
	b := Binding{hooksFormat: c.GenericLayout().HooksFormat}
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

// desiredFiles returns whole-file projections. MCP is a shared document.
func (b Binding) desiredFiles() map[string]string {
	out := map[string]string{}
	if !b.PolicyHook && !b.Runtime {
		return out
	}

	cmd := b.HookCommand()
	hooksDoc := map[string]any{}
	// A compatible host can discover a flat event registry directly. The
	// grouped default keeps the original extension manifest unchanged.
	events := func(group string) map[string]any {
		if b.hooksFormat == config.GenericHooksEvents {
			return hooksDoc
		}
		groupEvents := map[string]any{}
		hooksDoc[group] = groupEvents
		return groupEvents
	}
	handler := map[string]any{"type": "command", "command": cmd, "timeout": 10}
	if b.PolicyHook {
		policy := events("homonto-policy")
		for _, event := range []string{"PreToolUse", "PostToolUse", "PostToolUseFailure"} {
			if b.hooksFormat == config.GenericHooksEvents {
				policy[event] = []any{handler}
				continue
			}
			policy[event] = []any{map[string]any{
				"matcher": "*",
				"hooks":   []any{handler},
			}}
		}
	}
	if b.Runtime {
		lifecycle := events("homonto-runtime")
		for _, event := range []string{"SessionStart", "PreInvocation", "Stop", "SessionEnd"} {
			lifecycle[event] = []any{handler}
		}
	}
	out["genfile.hooks"] = mustJSONPretty(hooksDoc)

	if b.Coordinator != "" {
		out["genfile.rules"] = coordinatorRules(b)
	}
	return out
}

func (b Binding) server(format string) string {
	if !b.Runtime {
		return ""
	}
	args := []string{"runtime", "mcp", "--harness", Tool, "--config", b.ConfigPath}
	for _, h := range b.Hosts {
		args = append(args, "--host", h)
	}
	server := map[string]any{"command": "homonto", "args": args}
	if format == config.GenericMCPStdio {
		server["type"] = "stdio"
	}
	data, _ := json.Marshal(server)
	return string(data)
}

func coordinatorRules(b Binding) string {
	coord := b.Coordinator
	if coord == "" {
		coord = "homonto"
	}
	dirs := func(paths []string) string { return "`" + strings.Join(paths, "` and `") + "`" }
	return strings.TrimSpace(`# Homonto on Generic Harness

You are the `+coord+` coordinator. Follow the homonto workflow rules:
- Use your harness's native question tool for all user decisions and publication approvals.
- Read the installed coordinator instructions and expert inventory in `+"`"+filepath.ToSlash(filepath.Join(b.coordinatorDir, coord+".md"))+"`"+`.
- Dispatch installed workers by their configured agent name. Never redefine a worker.
- Only the coordinator may call `+"`homonto_*`"+` MCP tools, commit, or publish.
- Commands live under `+dirs(b.commandDirs)+` and skills under `+dirs(b.skillDirs)+`.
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
