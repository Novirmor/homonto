package claude

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/Novirmor/homonto/internal/adapter"
	"github.com/Novirmor/homonto/internal/adapter/baseadapter"
	"github.com/Novirmor/homonto/internal/agentfm"
	"github.com/Novirmor/homonto/internal/config"
)

// ProjectionContext carries the common inputs Claude Code's native rendering
// and health checks need.
type ProjectionContext struct{ adapter.ProjectionContext }

// ExperimentalWarning is printed by plan and status whenever a config targets
// Claude Code.
const ExperimentalWarning = "Claude Code support is experimental (ADR 0095): its configuration, projected files and runtime behavior may change in any release"

// RenderContexts renders agents for Claude Code: installed aliases, model
// overrides, and the workflow-record roots writers may not edit.
func (e ProjectionContext) RenderContexts(targets map[string]map[string]bool) (map[string]agentfm.RenderContext, error) {
	names := map[string]string{}
	if entries, err := e.Cfg.ExpandedSubagentEntriesForTool(Tool); err == nil {
		for _, entry := range entries {
			if source, ok := config.SubagentCatalogName(entry.Resource.Source); ok {
				names[source] = entry.Name
			}
		}
	}
	installed := make(map[string]bool, len(names))
	for source := range names {
		installed[source] = true
	}
	overrides := map[string]agentfm.ModelSpec{}
	for name, r := range e.Cfg.SubagentOverridesFor(Tool, installed) {
		overrides[name] = agentfm.ModelSpec{Model: r.Model, Variant: r.Variant, Effort: r.Effort, Steps: r.Steps, BashAllowAdd: r.BashAllowAdd}
	}
	records := e.Cfg.Workflow.RootOrDefault()
	if e.WorkspaceLayout.ExplicitRepos() {
		records = e.WorkspaceLayout.WorkflowRoot
	} else if !filepath.IsAbs(records) {
		records = filepath.Join(e.ProjectRoot, records)
	}
	recordRoots := []string{records}
	if canonical := canonicalPath(records); canonical != records {
		recordRoots = append(recordRoots, canonical)
	}
	roles, err := agentfm.BuiltinRoles()
	if err != nil {
		return nil, err
	}
	denies := map[string][]string{}
	for agent, role := range roles {
		if role.Writer {
			denies[agent] = recordRoots
		}
	}
	return map[string]agentfm.RenderContext{Tool: {
		Names:                          names,
		Overrides:                      overrides,
		ShellProxy:                     e.Cfg.ResolvedTooling().ShellProxy,
		ExternalDirectoryDeniesByAgent: denies,
		Targets:                        targets[Tool],
	}}, nil
}

// canonicalPath resolves existing ancestors so a first apply and its repeat
// deny the same roots before the records directory exists.
func canonicalPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	parent := filepath.Dir(path)
	if parent == path {
		return path
	}
	return filepath.Join(canonicalPath(parent), filepath.Base(path))
}

// ConfigDiagnostics checks Claude Code's user configuration location and
// homonto's runtime MCP registration.
func (e ProjectionContext) ConfigDiagnostics() []string {
	var out []string
	dir := filepath.Join(e.Home, ".claude")
	if _, err := os.Stat(dir); err != nil {
		out = append(out, fmt.Sprintf("warn: .claude (Claude Code) config location %s not found", dir))
	} else {
		out = append(out, "ok: .claude (Claude Code) config location present")
	}
	if e.ProjectRoot == "" {
		return out
	}
	a := New(e.Home, e.ContentDir).WithProjectRoot(e.ProjectRoot).WithConfigPath(e.ConfigPath)
	return append(out, a.RuntimeFindings(e.Cfg, exec.LookPath)...)
}

// ResourceDiagnostics checks the configured resources against native links.
func (e ProjectionContext) ResourceDiagnostics() []string {
	return baseadapter.ResourceDiagnostics(e.ProjectionContext, Tool)
}

// Warnings names what an experimental harness does not promise.
func (e ProjectionContext) Warnings() []string {
	out := []string{ExperimentalWarning}
	if b := BindingFor(e.Cfg); len(b.Hosts) > 0 {
		out = append(out, "Claude Code GitHub publication: a draft holds at most four items (one AskUserQuestion question each), and claude -p cannot ask, so publication there stays pending")
	}
	return out
}

// PluginSources is empty: Claude Code plugins are bring-your-own.
func (e ProjectionContext) PluginSources() []string { return nil }

// ValidateWorkspace has nothing Claude Code-specific to check.
func (e ProjectionContext) ValidateWorkspace() error { return nil }
