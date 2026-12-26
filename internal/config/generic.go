package config

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// GenericLayout describes where the generic harness adapter projects skills,
// commands, agents, MCP config, hooks config, and coordinator rules relative to
// the project root.
type GenericLayout struct {
	SkillsDir   string
	CommandsDir string
	AgentsDir   string
	MCPFile     string
	HooksFile   string
	RulesFile   string
}

var (
	genericDefaultLayout = GenericLayout{
		SkillsDir:   ".agents/skills",
		CommandsDir: ".agents/commands",
		AgentsDir:   ".agents/agents",
		MCPFile:     ".agents/mcp.json",
		HooksFile:   ".agents/hooks.json",
		RulesFile:   ".agents/AGENTS.md",
	}
	genericPiLayout = GenericLayout{
		SkillsDir:   ".pi/skills",
		CommandsDir: ".pi/prompts",
		AgentsDir:   ".pi/agents",
		MCPFile:     ".pi/mcp.json",
		HooksFile:   ".pi/hooks.json",
		RulesFile:   ".pi/AGENTS.md",
	}
	genericSettingsKeys = []string{"preset", "skills_dir", "commands_dir", "agents_dir", "mcp_file", "hooks_file", "rules_file"}
)

// GenericLayout resolves [settings.generic] into concrete project-relative paths.
func (c *Config) GenericLayout() GenericLayout {
	layout := genericDefaultLayout
	if c == nil || len(c.Settings.Generic) == 0 {
		return layout
	}
	if preset, _ := c.Settings.Generic["preset"].(string); strings.TrimSpace(preset) == "pi" {
		layout = genericPiLayout
	}
	override := func(key string, dst *string) {
		if raw, ok := c.Settings.Generic[key].(string); ok {
			if v := filepath.ToSlash(filepath.Clean(strings.TrimSpace(raw))); v != "" && v != "." {
				*dst = v
			}
		}
	}
	override("skills_dir", &layout.SkillsDir)
	override("commands_dir", &layout.CommandsDir)
	override("agents_dir", &layout.AgentsDir)
	override("mcp_file", &layout.MCPFile)
	override("hooks_file", &layout.HooksFile)
	override("rules_file", &layout.RulesFile)
	return layout
}

func validateGenericSettings(c *Config) error {
	if len(c.Settings.Generic) == 0 {
		return nil
	}
	for _, key := range sortedKeys(c.Settings.Generic) {
		if !slices.Contains(genericSettingsKeys, key) {
			return fmt.Errorf("parse config: settings.generic.%s is unknown (accepted: %s)", key, strings.Join(genericSettingsKeys, ", "))
		}
		raw, ok := c.Settings.Generic[key].(string)
		if !ok {
			return fmt.Errorf("parse config: settings.generic.%s must be a string", key)
		}
		val := strings.TrimSpace(raw)
		if key == "preset" {
			if val != "" && val != "pi" {
				return fmt.Errorf("parse config: settings.generic.preset %q is unknown (accepted: \"pi\")", val)
			}
			continue
		}
		if err := validateGenericRelPath("settings.generic."+key, val); err != nil {
			return err
		}
	}
	// Validate the resolved paths, including any inherited from the preset.
	// Two owners of one destination cannot be reconciled independently.
	l := c.GenericLayout()
	paths := []string{l.SkillsDir, l.CommandsDir, l.AgentsDir, l.MCPFile, l.HooksFile, l.RulesFile}
	for i, path := range paths {
		for _, other := range paths[:i] {
			if path == other || strings.HasPrefix(path, other+"/") || strings.HasPrefix(other, path+"/") {
				return fmt.Errorf("parse config: settings.generic destinations %q and %q overlap", path, other)
			}
		}
	}
	return nil
}

func validateGenericRelPath(label, p string) error {
	if p == "" {
		return fmt.Errorf("parse config: %s must not be empty", label)
	}
	if filepath.IsAbs(p) || strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\`) {
		return fmt.Errorf("parse config: %s %q must be a relative path inside the project root", label, p)
	}
	clean := filepath.ToSlash(filepath.Clean(p))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return fmt.Errorf("parse config: %s %q must stay inside the project root", label, p)
	}
	if strings.Contains("/"+clean+"/", "/.git/") {
		return fmt.Errorf("parse config: %s %q must not target .git", label, p)
	}
	return nil
}
