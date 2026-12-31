package config

import (
	"fmt"
	"slices"
	"strings"
)

// Harness identifiers (ADR 0095, ADR 0097).
const (
	HarnessOpenCode    = "opencode"
	HarnessClaude      = "claude"
	HarnessAntigravity = "antigravity"
	HarnessGeneric     = "generic"
)

// harnessIDs lists every harness a declaration can target, OpenCode first.
var harnessIDs = []string{HarnessOpenCode, HarnessClaude, HarnessAntigravity, HarnessGeneric}

// HarnessIDs lists every harness a declaration can target, OpenCode first.
func HarnessIDs() []string { return slices.Clone(harnessIDs) }

// DefaultHarnesses is the harness set a declaration without its own targets
// projects to: the top-level `harnesses` list, or OpenCode alone.
func (c *Config) DefaultHarnesses() []string {
	if len(c.Harnesses) == 0 {
		return []string{HarnessOpenCode}
	}
	return slices.Clone(c.Harnesses)
}

// TargetsHarness reports whether anything in the config projects to harness
// h: the default harness set, a resource's explicit targets, or its native
// settings.
func (c *Config) TargetsHarness(h string) bool {
	if slices.Contains(c.DefaultHarnesses(), h) {
		return true
	}
	if h == HarnessClaude && (len(c.Settings.Claude) > 0 || len(c.Plugins.Claude) > 0) {
		return true
	}
	if h == HarnessAntigravity && (len(c.Settings.Antigravity) > 0 || len(c.Plugins.Antigravity) > 0) {
		return true
	}
	if h == HarnessGeneric && (len(c.Settings.Generic) > 0 || len(c.Plugins.Generic) > 0) {
		return true
	}
	targets := func(t []string) bool { return slices.Contains(t, h) }
	if c.HasExpertsFor(h) {
		return true
	}
	for _, r := range c.Packages {
		if targets(r.Targets) {
			return true
		}
	}
	for _, m := range []map[string]Resource{c.Skills, c.Commands} {
		for _, r := range m {
			if targets(r.Targets) {
				return true
			}
		}
	}
	for _, s := range c.Subagents {
		if !s.IsTuneOnly() && targets(s.Targets) {
			return true
		}
	}
	return false
}

// applyDefaultHarnesses gives every declaration without explicit targets the
// configured harness set, so downstream expansion and projection see one
// concrete placement. Without a `harnesses` list nothing changes: omitted
// targets keep meaning OpenCode.
func applyDefaultHarnesses(c *Config) {
	if len(c.Harnesses) == 0 {
		return
	}
	fill := func(m map[string]Resource) {
		for name, r := range m {
			if len(r.Targets) == 0 {
				r.Targets = slices.Clone(c.Harnesses)
				m[name] = r
			}
		}
	}
	fill(c.Workflows)
	fill(c.Engines)
	for name, e := range c.Experts {
		if len(e.Targets) == 0 {
			e.Targets = slices.Clone(c.Harnesses)
			c.Experts[name] = e
		}
	}
	fill(c.Skills)
	fill(c.Commands)
	for name, s := range c.Subagents {
		if len(s.Targets) == 0 && !s.IsTuneOnly() {
			s.Targets = slices.Clone(c.Harnesses)
			c.Subagents[name] = s
		}
	}
}

// validateHarnesses checks the harness list and the Claude Code surfaces
// homonto deliberately does not manage.
func validateHarnesses(c *Config) error {
	seen := map[string]bool{}
	for _, h := range c.Harnesses {
		if !slices.Contains(harnessIDs, h) {
			return fmt.Errorf("parse config: harnesses names unknown harness %q; valid harnesses are \"opencode\", \"claude\", \"antigravity\", and \"generic\"", h)
		}
		if seen[h] {
			return fmt.Errorf("parse config: harnesses lists %q twice; list each harness once", h)
		}
		seen[h] = true
	}
	if err := validateClaudePlugins(c); err != nil {
		return err
	}
	if err := validateAntigravityPlugins(c); err != nil {
		return err
	}
	if err := validateGenericPlugins(c); err != nil {
		return err
	}
	if err := validateGenericSettings(c); err != nil {
		return err
	}
	if len(c.Marketplaces.Claude) > 0 {
		names := sortedKeys(c.Marketplaces.Claude)
		return fmt.Errorf("parse config: marketplaces.claude.%s — homonto does not manage Claude Code marketplaces (its own plugins need none); declare your own in Claude Code's settings (extraKnownMarketplaces) and delete the block", names[0])
	}
	for _, k := range sortedKeys(c.Settings.Claude) {
		if err := validateKey("settings.claude", k); err != nil {
			return err
		}
	}
	for _, k := range sortedKeys(c.Settings.Antigravity) {
		if err := validateKey("settings.antigravity", k); err != nil {
			return err
		}
		if strings.HasPrefix(k, "permissions.") {
			return fmt.Errorf("parse config: use [settings.antigravity.permissions] instead of a literal %q key", k)
		}
	}
	if raw, ok := c.Settings.Antigravity["permissions"]; ok {
		return validateAntigravityPermissions(raw)
	}
	return nil
}

// Rules are tracked by exact value. A resolved secret would no longer match
// the reference recorded in state when the rule is later removed.
func validateAntigravityPermissions(raw any) error {
	groups, ok := raw.(map[string]any)
	if !ok {
		return fmt.Errorf("parse config: settings.antigravity.permissions must be a table")
	}
	for _, group := range sortedKeys(groups) {
		if group != "allow" && group != "ask" && group != "deny" {
			return fmt.Errorf("parse config: unknown settings.antigravity.permissions group %q", group)
		}
		rules, ok := groups[group].([]any)
		if !ok {
			return fmt.Errorf("parse config: settings.antigravity.permissions.%s must be a list of rules", group)
		}
		for _, item := range rules {
			rule, _ := item.(string)
			if strings.TrimSpace(rule) == "" || strings.Contains(rule, "${") {
				return fmt.Errorf("parse config: settings.antigravity.permissions.%s requires non-empty literal strings", group)
			}
		}
	}
	return nil
}
