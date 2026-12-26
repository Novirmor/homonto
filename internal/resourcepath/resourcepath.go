// Package resourcepath is the single source of truth for where each tool's
// owned skills, commands, and subagents are linked, as a function of the
// resource kind, tool, and install scope. The adapters and the engine's doctor
// all call Dir so the path convention lives in exactly one place — important
// because the kind leaf names are not uniform (OpenCode uses plural "skills"
// but singular "command" and "agent"), the two scopes do not share a common
// base directory, and the scope-flip rule for inactive-scope pruning must be
// consistent across all three resource kinds.
//
// This package unifies the former skillpath / commandpath / subagentpath
// trio, whose three near-identical switch bodies had drifted in subtle ways.
package resourcepath

import (
	"fmt"
	"path/filepath"
)

// Kind identifies a managed resource kind that gets linked into a tool.
type Kind string

const (
	Skill    Kind = "skill"
	Command  Kind = "command"
	Subagent Kind = "subagent"
)

// Dir returns the directory a tool's owned resources of kind are linked into.
//
//	opencode + user     + skill    -> <home>/.config/opencode/skills
//	opencode + project  + skill    -> <projectRoot>/.opencode/skills
//	opencode + user     + command  -> <home>/.config/opencode/command
//	opencode + project  + command  -> <projectRoot>/.opencode/command
//	opencode + user     + subagent -> <home>/.config/opencode/agent
//	opencode + project  + subagent -> <projectRoot>/.opencode/agent
//	claude   + user     + <kind>   -> <home>/.claude/{skills,commands,agents}
//	claude   + project  + <kind>   -> <projectRoot>/.claude/{skills,commands,agents}
//
// Any scope other than "project" is treated as "user" (config.Load rejects
// empty/invalid scope; this fallback only guards against an unnormalized value
// reaching here). An unknown tool or kind returns "".
func Dir(kind Kind, tool, scope, home, projectRoot string) string {
	leaf, ok := leafName(kind, tool)
	if !ok {
		return ""
	}
	project := scope == "project"
	switch tool {
	case "opencode":
		if project {
			// OpenCode reads project skills/commands/subagents from
			// <repo>/.opencode/<leaf>; this differs from its global
			// ~/.config/opencode/<leaf>, so it is not a base-directory swap.
			// https://opencode.ai/docs/skills/
			return filepath.Join(projectRoot, ".opencode", leaf)
		}
		return filepath.Join(home, ".config", "opencode", leaf)
	case "claude":
		// Claude Code reads <repo>/.claude/<leaf> and ~/.claude/<leaf>.
		if project {
			return filepath.Join(projectRoot, ".claude", leaf)
		}
		return filepath.Join(home, ".claude", leaf)
	case "antigravity":
		// Antigravity reads skills from <repo>/.agents/skills and ~/.gemini/config/skills;
		// commands and subagents live inside the homonto plugin directory.
		if kind == Skill {
			if project {
				return filepath.Join(projectRoot, ".agents", leaf)
			}
			return filepath.Join(home, ".gemini", "config", leaf)
		}
		if project {
			return filepath.Join(projectRoot, ".agents", "plugins", "homonto", leaf)
		}
		return filepath.Join(home, ".gemini", "config", "plugins", "homonto", leaf)
	case "generic":
		if project {
			return filepath.Join(projectRoot, ".agents", leaf)
		}
		return filepath.Join(home, ".config", "homonto", "generic", leaf)
	}
	return ""
}

// leafName is the per-kind leaf directory name. skills is plural "skills" on
// every harness; OpenCode spells the others singular ("command", "agent"),
// Claude Code plural ("commands", "agents").
func leafName(kind Kind, tool string) (string, bool) {
	switch kind {
	case Skill:
		return "skills", true
	case Command:
		switch tool {
		case "opencode":
			return "command", true
		case "antigravity":
			return "skills", true
		case "claude", "generic":
			return "commands", true
		}
	case Subagent:
		switch tool {
		case "opencode":
			return "agent", true
		case "claude", "antigravity", "generic":
			return "agents", true
		}
	}
	return "", false
}

// CommandFile is relative to the command root. Antigravity only discovers
// plugin skills, not standalone command documents.
func CommandFile(tool, name string) string {
	if tool == "antigravity" {
		return filepath.Join(name, "SKILL.md")
	}
	return name + ".md"
}

// OtherScope returns the opposite scope, used to locate a resource's
// inactive-scope link so a scope switch can prune it. "project" maps to
// "user"; every other value (including "user" and "") maps to "project".
func OtherScope(scope string) string {
	if scope == "project" {
		return "user"
	}
	return "project"
}

// String returns a debug-friendly description of kind. Useful in error
// messages where a bare string would lose context.
func (k Kind) String() string { return fmt.Sprintf("resourcepath.Kind(%q)", string(k)) }
