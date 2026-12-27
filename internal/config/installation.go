package config

import "slices"

// Installation resolves the main partition of one harness. Repository-only
// roles cannot grant capabilities to a project-wide runtime.
type Installation struct {
	Packages    map[string]Resource
	Roles       map[string]string // catalog role to installed alias
	Coordinator string
	Runtime     bool
	Hosts       []string
	HUD         bool
}

// Resolve the plugin switch without expanding subagents: validation and
// plugin-only configurations also query this before a catalog is available.
func (c *Config) packageInstallation(tool string) Installation {
	i := Installation{Packages: map[string]Resource{}}
	for name, r := range c.Packages {
		if !slices.Contains(r.TargetsOrAll(), tool) {
			continue
		}
		i.Packages[name] = r
		switch r.Source {
		case "builtin:h":
			i.Hosts = []string{"github"}
			i.Runtime = true
		case "builtin:to", "builtin:onto":
			i.Runtime = true
		}
	}
	plugin, declared := c.OwnPlugin(tool, PluginHomonto)
	if tool == HarnessOpenCode {
		if declared {
			i.Runtime = plugin.IsEnabled()
		} else if legacy := c.Integrations.OpenCode.WorkflowContext; legacy != nil {
			i.Runtime = *legacy
		}
	} else if declared && !plugin.IsEnabled() {
		i.Runtime = false
	}
	return i
}

// RuntimeBindingFor resolves package switches and explicit coordinator
// aliases without reading local package content. OpenCode can materialize
// this binding even for plugin-only installations.
func (c *Config) RuntimeBindingFor(tool string) Installation {
	i := c.packageInstallation(tool)
	i.Roles = map[string]string{}
	// An explicit alias takes precedence over a package default,
	// regardless of the expanded entries' lexical order.
	for _, entry := range c.SubagentEntriesForTool(tool) {
		if name, ok := SubagentCatalogName(entry.Resource.Source); ok && entry.Repo == "" {
			i.Roles[name] = entry.Name
		}
	}
	i.Coordinator = i.Roles["homonto"]
	if !i.Runtime {
		i.Hosts = nil
	}
	i.HUD = c.HUDEnabled(tool)
	return i
}

func (c *Config) InstallationFor(tool string) (Installation, error) {
	i := c.RuntimeBindingFor(tool)
	entries, err := c.ExpandedSubagentEntriesForTool(tool)
	if err != nil {
		return Installation{}, err
	}
	for _, entry := range entries {
		if name, ok := SubagentCatalogName(entry.Resource.Source); ok && entry.Repo == "" && i.Roles[name] == "" {
			i.Roles[name] = entry.Name
		}
	}
	i.Coordinator = i.Roles["homonto"]
	if tool != HarnessOpenCode && i.Coordinator == "" {
		i.Runtime = false
		i.Hosts = nil
	}
	return i, nil
}

// FallbackWorker can also be used manually without a workflow runtime.
func (i Installation) FallbackWorker() string {
	if i.Coordinator == "" {
		return ""
	}
	return i.Roles["safeguard_fallback"]
}

// RuntimeFallback is the worker whose retries can be tracked by a tool.
func (i Installation) RuntimeFallback() string {
	if !i.Runtime {
		return ""
	}
	return i.FallbackWorker()
}
