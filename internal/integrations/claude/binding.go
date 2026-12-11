package claude

import (
	"slices"
	"strings"

	"github.com/Novirmor/homonto/internal/adapter/structproj"
	"github.com/Novirmor/homonto/internal/config"
)

// Binding is what the config root's Claude Code project files carry for
// homonto: the agent-policy hook whenever a rendered builtin agent targets
// Claude Code, and the workflow runtime (context and event hooks, the
// coordinator's runtime tools and the homonto MCP server) whenever a builtin
// engine or workflow with a coordinator does.
type Binding struct {
	ConfigPath string
	// AgentDirs are where rendered agents live, searched for policies.
	AgentDirs []string
	// PolicyHook installs the PreToolUse hook that enforces agent policies.
	PolicyHook bool
	// Runtime installs the workflow runtime integration.
	Runtime bool
	// Coordinator is the installed name of the shared coordinator agent the
	// session runs as.
	Coordinator string
	// Hosts are the hosting providers whose draft tools the runtime serves.
	Hosts []string
	// StatusLine projects the workflow status line.
	StatusLine bool
	// Suggestions offers bash_allow_add snippets for twice-approved commands.
	Suggestions bool
}

// runtimePackages are the builtin packages that install the shared
// coordinator and need the workflow runtime.
var runtimePackages = []string{"builtin:onto", "builtin:to", "builtin:h"}

// BindingFor derives the binding from the config. Paths are filled in by the
// adapter, which knows its project root.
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
	if b.Coordinator == "" || (c.Integrations.Claude.WorkflowContext != nil && !*c.Integrations.Claude.WorkflowContext) {
		b.Runtime, b.Hosts = false, nil
	}
	b.StatusLine = b.Runtime && c.Integrations.Claude.StatusLine
	b.Suggestions = b.Runtime && c.Integrations.Claude.PermissionSuggestions
	return b
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'" }

// HookCommand is the one command every homonto hook runs.
func (b Binding) HookCommand() string {
	parts := []string{"homonto", "runtime", "hook", "--config", shellQuote(b.ConfigPath)}
	for _, dir := range b.AgentDirs {
		if dir != "" {
			parts = append(parts, "--agents-dir", shellQuote(dir))
		}
	}
	if b.Runtime && b.Coordinator != "" {
		parts = append(parts, "--coordinator", shellQuote(b.Coordinator))
	}
	return strings.Join(parts, " ")
}

// PolicyMatcher names the tools whose calls the agent-policy hook judges.
const PolicyMatcher = "Bash|Read|Glob|Grep|LS|Edit|Write|MultiEdit|NotebookEdit|Agent|Task|AskUserQuestion|mcp__homonto__.*"

// runtimeEvents are the hook events the workflow runtime observes.
var runtimeEvents = []string{"SessionStart", "UserPromptSubmit", "PostToolUse", "PostToolUseFailure",
	"PermissionRequest", "PermissionDenied", "SubagentStop", "Stop", "SessionEnd"}

func hookGroup(matcher, command string) []any {
	group := map[string]any{"hooks": []any{map[string]any{"type": "command", "command": command}}}
	if matcher != "" {
		group["matcher"] = matcher
	}
	return []any{group}
}

// coordinatorTools are the runtime tools the coordinator may call: reads are
// allowed outright, publication always asks (the native permission prompt
// precedes the correlated approval question).
func (b Binding) coordinatorTools() (allow, ask []string) {
	allow = []string{"mcp__homonto__homonto_status", "mcp__homonto__homonto_handoff"}
	for _, h := range b.Hosts {
		allow = append(allow, "mcp__homonto__homonto_"+h+"_draft", "mcp__homonto__homonto_"+h+"_status")
		ask = append(ask, "mcp__homonto__homonto_"+h+"_publish")
	}
	return allow, ask
}

// projectSettings are the keys homonto owns in the config root's
// .claude/settings.json.
func (b Binding) projectSettings() map[string]string {
	out := map[string]string{}
	if !b.PolicyHook && !b.Runtime {
		return out
	}
	command := b.HookCommand()
	out["projsetting.hooks.PreToolUse"] = structproj.MustJSON(hookGroup(PolicyMatcher, command))
	if !b.Runtime {
		return out
	}
	for _, event := range runtimeEvents {
		out["projsetting.hooks."+event] = structproj.MustJSON(hookGroup("", command))
	}
	allow, ask := b.coordinatorTools()
	out["projsetting.permissions.allow"] = structproj.MustJSON(allow)
	if len(ask) > 0 {
		out["projsetting.permissions.ask"] = structproj.MustJSON(ask)
	}
	// The hook relay and the runtime are the harness's, never the model's.
	out["projsetting.permissions.deny"] = structproj.MustJSON([]string{"Bash(homonto runtime:*)"})
	out["projsetting.enabledMcpjsonServers"] = structproj.MustJSON([]string{RuntimeServer})
	out["projsetting.agent"] = structproj.MustJSON(b.Coordinator)
	if b.StatusLine {
		out["projsetting.statusLine"] = structproj.MustJSON(map[string]any{"type": "command",
			"command": "homonto runtime statusline --config " + shellQuote(b.ConfigPath)})
	}
	return out
}

// projectMCP is homonto's own server entry in the config root's .mcp.json.
func (b Binding) projectMCP() map[string]string {
	out := map[string]string{}
	if !b.Runtime {
		return out
	}
	args := []string{"runtime", "mcp", "--config", b.ConfigPath}
	for _, h := range b.Hosts {
		args = append(args, "--host", h)
	}
	if b.Suggestions {
		args = append(args, "--suggest-permissions")
	}
	out["projmcp."+RuntimeServer] = structproj.MustJSON(map[string]any{"type": "stdio", "command": "homonto", "args": args})
	return out
}
