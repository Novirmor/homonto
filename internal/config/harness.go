package config

import (
	"fmt"
	"slices"
)

// Harness identifiers. OpenCode is the supported harness; Claude Code is an
// experimental second harness (ADR 0095).
const (
	HarnessOpenCode = "opencode"
	HarnessClaude   = "claude"
)

// harnessIDs lists every harness a declaration can target, OpenCode first.
var harnessIDs = []string{HarnessOpenCode, HarnessClaude}

// HarnessIDs lists every harness a declaration can target, OpenCode first.
func HarnessIDs() []string { return slices.Clone(harnessIDs) }

// ExperimentalHarness reports whether a harness ships without the stability
// promise of the supported one: its configuration, projected files and
// runtime behavior may change in any release (ADR 0095).
func ExperimentalHarness(h string) bool { return h == HarnessClaude }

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
	if h == HarnessClaude && len(c.Settings.Claude) > 0 {
		return true
	}
	targets := func(t []string) bool { return slices.Contains(t, h) }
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
			return fmt.Errorf("parse config: harnesses names unknown harness %q; valid harnesses are \"opencode\" and \"claude\"", h)
		}
		if seen[h] {
			return fmt.Errorf("parse config: harnesses lists %q twice; list each harness once", h)
		}
		seen[h] = true
	}
	if len(c.Plugins.Claude) > 0 {
		names := sortedPluginNames(c.Plugins.Claude)
		return fmt.Errorf("parse config: plugins.claude.%s — homonto does not manage Claude Code plugins; enable your own in Claude Code's settings (enabledPlugins) and delete the block", names[0])
	}
	if len(c.Marketplaces.Claude) > 0 {
		names := sortedMarketplaceNames(c.Marketplaces.Claude)
		return fmt.Errorf("parse config: marketplaces.claude.%s — homonto does not manage Claude Code marketplaces; declare your own in Claude Code's settings (extraKnownMarketplaces) and delete the block", names[0])
	}
	for _, k := range sortedKeys(c.Settings.Claude) {
		if err := validateKey("settings.claude", k); err != nil {
			return err
		}
	}
	return nil
}
