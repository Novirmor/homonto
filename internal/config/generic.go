package config

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// GenericLayout is data, not a host adapter. User paths are relative to HOME;
// all other destinations are relative to the project.
type GenericLayout struct {
	CLI             string
	MCPFormat       string
	HooksFormat     string
	UserSkillsDir   string
	UserCommandsDir string
	UserAgentsDir   string
	SkillsDir       string
	CommandsDir     string
	AgentsDir       string
	MCPFile         string
	HooksFile       string
	RulesFile       string
}

const (
	GenericMCPServers   = "mcpServers"
	GenericMCPStdio     = "mcp"
	GenericHooksGrouped = "grouped"
	GenericHooksEvents  = "events"
)

var (
	genericDefaultLayout = GenericLayout{
		MCPFormat:       GenericMCPServers,
		HooksFormat:     GenericHooksGrouped,
		UserSkillsDir:   ".config/homonto/generic/skills",
		UserCommandsDir: ".config/homonto/generic/commands",
		UserAgentsDir:   ".config/homonto/generic/agents",
		SkillsDir:       ".agents/skills",
		CommandsDir:     ".agents/commands",
		AgentsDir:       ".agents/agents",
		MCPFile:         ".agents/mcp.json",
		HooksFile:       ".agents/hooks.json",
		RulesFile:       ".agents/AGENTS.md",
	}
	genericSettingsKeys = []string{
		"cli", "mcp_format", "hooks_format",
		"skills_dir", "commands_dir", "agents_dir", "user_skills_dir", "user_commands_dir", "user_agents_dir",
		"mcp_file", "hooks_file", "rules_file",
	}
)

// GenericLayout resolves [settings.generic] overrides after the preset.
func (c *Config) GenericLayout() GenericLayout {
	layout := genericDefaultLayout
	if c == nil || len(c.Settings.Generic) == 0 {
		return layout
	}
	src := c.GenericPresetSource()
	if selected, ok := genericPresets[strings.TrimPrefix(src.Source, "builtin:")]; ok {
		layout = selected
	} else if c.genericProfile != nil {
		layout = *c.genericProfile
	}
	return layout.withOverrides(c.Settings.Generic)
}

func (layout GenericLayout) withOverrides(fields map[string]any) GenericLayout {
	set := func(key string, dst *string) {
		if raw, ok := fields[key].(string); ok {
			*dst = strings.TrimSpace(raw)
		}
	}
	set("cli", &layout.CLI)
	set("mcp_format", &layout.MCPFormat)
	set("hooks_format", &layout.HooksFormat)
	override := func(key string, dst *string) {
		set(key, dst)
		*dst = filepath.ToSlash(filepath.Clean(*dst))
	}
	override("skills_dir", &layout.SkillsDir)
	override("commands_dir", &layout.CommandsDir)
	override("agents_dir", &layout.AgentsDir)
	override("user_skills_dir", &layout.UserSkillsDir)
	override("user_commands_dir", &layout.UserCommandsDir)
	override("user_agents_dir", &layout.UserAgentsDir)
	override("mcp_file", &layout.MCPFile)
	override("hooks_file", &layout.HooksFile)
	override("rules_file", &layout.RulesFile)
	return layout
}

func validateGenericFields(fields map[string]any, inline bool) error {
	for _, key := range sortedKeys(fields) {
		if inline && (key == "preset" || key == "source" || key == "digest") {
			if _, ok := fields[key].(string); !ok {
				return fmt.Errorf("parse config: settings.generic.%s must be a string", key)
			}
			continue
		}
		if !slices.Contains(genericSettingsKeys, key) {
			return fmt.Errorf("parse config: settings.generic.%s is unknown (accepted: %s)", key, strings.Join(genericSettingsKeys, ", "))
		}
		raw, ok := fields[key].(string)
		if !ok {
			return fmt.Errorf("parse config: settings.generic.%s must be a string", key)
		}
		val := strings.TrimSpace(raw)
		switch key {
		case "cli":
			if val == "" || val == "." || val == ".." || strings.ContainsAny(val, "/\\ \t\r\n\x00") {
				return fmt.Errorf("parse config: settings.generic.cli must be an executable name on PATH")
			}
			continue
		case "mcp_format":
			if val != GenericMCPServers && val != GenericMCPStdio {
				return fmt.Errorf("parse config: settings.generic.mcp_format must be %q or %q", GenericMCPServers, GenericMCPStdio)
			}
			continue
		case "hooks_format":
			if val != GenericHooksGrouped && val != GenericHooksEvents {
				return fmt.Errorf("parse config: settings.generic.hooks_format must be %q or %q", GenericHooksGrouped, GenericHooksEvents)
			}
			continue
		}
		if err := validateGenericRelPath("settings.generic."+key, val); err != nil {
			return err
		}
	}
	return nil
}

func (layout GenericLayout) validatePaths() error {
	if err := distinctGenericPaths(layout.SkillsDir, layout.CommandsDir, layout.AgentsDir, layout.MCPFile, layout.HooksFile, layout.RulesFile); err != nil {
		return err
	}
	return distinctGenericPaths(layout.UserSkillsDir, layout.UserCommandsDir, layout.UserAgentsDir)
}

func distinctGenericPaths(paths ...string) error {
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
	if filepath.IsAbs(p) || strings.HasPrefix(p, "/") || strings.ContainsAny(p, "\\\x00") || strings.HasPrefix(p, "~/") {
		return fmt.Errorf("parse config: %s %q must be a relative path inside its scope", label, p)
	}
	clean := filepath.ToSlash(filepath.Clean(p))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return fmt.Errorf("parse config: %s %q must stay inside the project root or user home for its scope", label, p)
	}
	if strings.Contains("/"+clean+"/", "/.git/") {
		return fmt.Errorf("parse config: %s %q must not target .git", label, p)
	}
	return nil
}
