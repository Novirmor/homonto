package config

import (
	"fmt"
	"slices"
)

// homonto's own plugins (ADR 0096). Both harnesses accept the same two names
// in [plugins.<harness>.<name>]; homonto projects them itself, with no
// marketplace, and decides where they are installed.
const (
	// PluginHomonto is the workflow runtime: workflow context, coordinator
	// tools, notifications and publication. It is on by default whenever
	// onto, to or h targets the harness; declaring it with enabled = false
	// turns it off.
	PluginHomonto = "homonto"
	// PluginHUD is the heads-up display. It is a placeholder for now and is
	// projected only when declared.
	PluginHUD = "hud"
)

var ownPlugins = []string{PluginHomonto, PluginHUD}

// IsOwnPlugin reports whether source names one of homonto's own plugins.
func IsOwnPlugin(source string) bool { return slices.Contains(ownPlugins, source) }

// claudePluginOptions are the options [plugins.claude.homonto] config takes.
var claudePluginOptions = map[string][]string{
	PluginHomonto: {"status_line", "permission_suggestions"},
	PluginHUD:     nil,
}

func (c *Config) pluginsFor(harness string) map[string]Plugin {
	switch harness {
	case HarnessOpenCode:
		return c.Plugins.OpenCode
	case HarnessClaude:
		return c.Plugins.Claude
	case HarnessAntigravity:
		return c.Plugins.Antigravity
	case HarnessGeneric:
		return c.Plugins.Generic
	}
	return nil
}

// OwnPlugin returns the declaration of homonto's plugin name for harness, if
// one is declared.
func (c *Config) OwnPlugin(harness, name string) (Plugin, bool) {
	for _, decl := range sortedKeys(c.pluginsFor(harness)) {
		if p := c.pluginsFor(harness)[decl]; p.Source == name {
			return p, true
		}
	}
	return Plugin{}, false
}

// HUDEnabled reports whether the HUD plugin is declared and enabled for
// harness.
func (c *Config) HUDEnabled(harness string) bool {
	p, ok := c.OwnPlugin(harness, PluginHUD)
	return ok && p.IsEnabled()
}

// Option reads a boolean plugin option; absent is false.
func (p Plugin) Option(key string) bool {
	v, _ := p.Config[key].(bool)
	return v
}

// defaultOwnPluginSources lets [plugins.<harness>.homonto] and
// [plugins.<harness>.hud] omit source: the declaration name is the plugin.
func defaultOwnPluginSources(m map[string]Plugin) {
	for name, p := range m {
		if p.Source == "" && IsOwnPlugin(name) {
			p.Source = name
			m[name] = p
		}
	}
}

// validateClaudePlugins accepts only homonto's own plugins on Claude Code:
// other Claude Code plugins are installed with Claude Code's own tools.
func validateClaudePlugins(c *Config) error {
	return validateOwnPluginsOnly("plugins.claude", c.Plugins.Claude, claudePluginOptions,
		"homonto manages only its own Claude Code plugins (\"homonto\", \"hud\"); install other plugins with `claude plugin install`")
}

// validateAntigravityPlugins accepts only homonto's own plugins on Antigravity.
func validateAntigravityPlugins(c *Config) error {
	return validateOwnPluginsOnly("plugins.antigravity", c.Plugins.Antigravity, map[string][]string{
		PluginHomonto: nil,
		PluginHUD:     nil,
	}, "homonto manages only its own Antigravity plugins (\"homonto\", \"hud\")")
}

// validateGenericPlugins accepts only homonto's own plugins on generic harnesses.
func validateGenericPlugins(c *Config) error {
	return validateOwnPluginsOnly("plugins.generic", c.Plugins.Generic, map[string][]string{
		PluginHomonto: nil,
		PluginHUD:     nil,
	}, "homonto manages only its own generic plugins (\"homonto\", \"hud\")")
}

func validateOwnPluginsOnly(prefix string, plugins map[string]Plugin, options map[string][]string, foreignMsg string) error {
	seen := map[string]string{}
	for _, decl := range sortedKeys(plugins) {
		if err := validateKey(prefix, decl); err != nil {
			return err
		}
		p := plugins[decl]
		if !IsOwnPlugin(p.Source) {
			return fmt.Errorf("parse config: %s.%s source %q — %s", prefix, decl, p.Source, foreignMsg)
		}
		if prev, dup := seen[p.Source]; dup {
			return fmt.Errorf("parse config: %s %q and %q both declare %q", prefix, prev, decl, p.Source)
		}
		seen[p.Source] = decl
		allowed := options[p.Source]
		for _, key := range sortedKeys(p.Config) {
			if !slices.Contains(allowed, key) {
				if len(allowed) == 0 {
					return fmt.Errorf("parse config: %s.%s takes no config", prefix, decl)
				}
				return fmt.Errorf("parse config: %s.%s config key %q is unknown; valid keys are %q", prefix, decl, key, allowed)
			}
			if _, ok := p.Config[key].(bool); !ok {
				return fmt.Errorf("parse config: %s.%s config %s must be true or false", prefix, decl, key)
			}
		}
	}
	return nil
}

// validateOwnOpenCodePlugins keeps [plugins.opencode.homonto] and the older
// [integrations.opencode] workflow_context from disagreeing.
func validateOwnOpenCodePlugins(c *Config) error {
	p, ok := c.OwnPlugin(HarnessOpenCode, PluginHomonto)
	if !ok || c.Integrations.OpenCode.WorkflowContext == nil {
		return nil
	}
	if *c.Integrations.OpenCode.WorkflowContext != p.IsEnabled() {
		return fmt.Errorf("parse config: plugins.opencode.homonto and integrations.opencode.workflow_context disagree; keep only [plugins.opencode.homonto]")
	}
	return nil
}
