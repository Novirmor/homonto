package opencode

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/Novirmor/homonto/internal/adapter/baseadapter"
	"github.com/Novirmor/homonto/internal/config"
)

// ConfigDiagnostics checks the native harness's configuration location.
func (e ProjectionContext) ConfigDiagnostics() []string {
	var out []string
	for _, loc := range []struct{ label, path string }{
		{".config/opencode (OpenCode)", filepath.Join(e.Home, ".config", "opencode")},
	} {
		if _, err := os.Stat(loc.path); err != nil {
			out = append(out, fmt.Sprintf("warn: %s config location %s not found", loc.label, loc.path))
		} else {
			out = append(out, fmt.Sprintf("ok: %s config location present", loc.label))
		}
	}
	return out
}

// ResourceDiagnostics checks the configured resources against native links.
func (e ProjectionContext) ResourceDiagnostics() []string {
	return baseadapter.ResourceDiagnostics(e.ProjectionContext, "opencode")
}

func (e ProjectionContext) Warnings() []string {
	plugins := map[string]bool{}
	for _, plugin := range e.Cfg.Plugins.OpenCode {
		if plugin.IsEnabled() {
			plugins[plugin.Source] = true
		}
	}
	names := make([]string, 0, len(plugins))
	for name := range plugins {
		names = append(names, name)
	}
	sort.Strings(names)
	var out []string
	for _, name := range names {
		switch name {
		case config.PluginHomonto:
		case config.PluginHUD:
			out = append(out, "plugins.opencode.hud is a placeholder: its panel says so and shows nothing else yet")
		case "permission-observer":
			out = append(out, "OpenCode V2 permission suggestions: only two correlated explicit 'once' approvals of one exact shell command qualify; 'always' replies may be automatic and are not counted")
		default:
			out = append(out, fmt.Sprintf("OpenCode V2 compatibility unverified for plugin %q: verify its V2 entrypoint and runtime behavior before cutover; config normalization does not port plugins", name))
		}
	}
	if e.Cfg.WorkflowContextEnabled() {
		for _, framework := range e.Cfg.Packages {
			if framework.Source == "builtin:h" {
				out = append(out, "OpenCode V2 GitHub publication requires a bound local service, native question approval, and a live host verification; fail closed if the matching service cannot be discovered")
				break
			}
		}
	}
	return out
}
