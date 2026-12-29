package baseadapter

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Novirmor/homonto/internal/adapter"
	"github.com/Novirmor/homonto/internal/agentfm"
	"github.com/Novirmor/homonto/internal/config"
	"github.com/Novirmor/homonto/internal/fsutil"
	"github.com/Novirmor/homonto/internal/link"
	"github.com/Novirmor/homonto/internal/resourcepath"
)

// ResourceDiagnostics checks the materialized content and native links of
// a harness's resources. A harness that projects only a subset of the
// expanded commands can supply the same filter it uses when planning.
func ResourceDiagnostics(
	e adapter.ProjectionContext, tool string,
	filterCommands func(skills, commands []config.NamedResource) []config.NamedResource,
) []string {
	var out []string
	skills, err := e.Cfg.ExpandedSkillEntriesForTool(tool)
	if err != nil {
		out = append(out, fmt.Sprintf("warn: cannot expand %s skills: %v", tool, err))
	} else {
		out = append(out, doctorSkills(e, tool, skills)...)
	}
	commands, err := e.Cfg.ExpandedCommandEntriesForTool(tool)
	if err != nil {
		out = append(out, fmt.Sprintf("warn: cannot expand %s commands: %v", tool, err))
	} else {
		if filterCommands != nil {
			commands = filterCommands(skills, commands)
		}
		out = append(out, doctorCommands(e, tool, commands)...)
	}
	subagents, err := e.Cfg.ExpandedSubagentEntriesForTool(tool)
	if err != nil {
		out = append(out, fmt.Sprintf("warn: cannot expand %s subagents: %v", tool, err))
	} else {
		out = append(out, doctorSubagents(e, tool, subagents)...)
	}
	return out
}

// doctorOp parameterizes the per-resource health probe so the three near-
// identical doctor{Skills,Commands,Subagents} methods share one walk. Each
// kind supplies its own sourcePath (where the content lives) and linkPath
// (where it is symlinked into the tool).
type doctorOp struct {
	kind       string // "skill" | "command" | "subagent"
	entries    []config.NamedResource
	sourcePath func(e adapter.ProjectionContext, entry config.NamedResource, tool string) (path string, skip bool)
	linkPath   func(e adapter.ProjectionContext, tool string, entry config.NamedResource) string
}

// doctorResource walks op.entries and reports per-entry ok (content present and
// linked into the tool) or warn (content missing or link stale). skip=true on
// the sourcePath call suppresses the entry entirely — used for the subagent
// "deliberately not projected here" case so a by-design absence is never
// reported as a fixable finding.
func doctorResource(e adapter.ProjectionContext, tool string, op doctorOp) []string {
	var out []string
	for _, entry := range op.entries {
		name := entry.Name
		p, skip := op.sourcePath(e, entry, tool)
		if skip {
			continue
		}
		if _, err := os.Stat(p); err != nil {
			out = append(out, fmt.Sprintf("warn: %s %q missing from %s (run apply)", op.kind, name, p))
			continue
		}
		dst := op.linkPath(e, tool, entry)
		if target, err := os.Readlink(dst); err == nil && link.SameTarget(dst, p, target) {
			out = append(out, fmt.Sprintf("ok: %s %q linked (%s)", op.kind, name, tool))
		} else {
			out = append(out, fmt.Sprintf("warn: %s %q content present, not linked for %s (run apply)", op.kind, name, tool))
		}
	}
	return out
}

// sourceDir is the shared source-path rule for a directory-style resource
// (skills): builtin:<name> resolves under the catalog root; local:<name> (or
// any other source) resolves under <contentDir>/<plural>/<source-or-entry-name>.
func sourceDir(e adapter.ProjectionContext, entry config.NamedResource, plural, catalogDir string) string {
	if strings.HasPrefix(entry.Resource.Source, "builtin:") {
		return filepath.Join(catalogDir, strings.TrimPrefix(entry.Resource.Source, "builtin:"))
	}
	sourceName := entry.Name
	if strings.HasPrefix(entry.Resource.Source, "local:") {
		sourceName = strings.TrimPrefix(entry.Resource.Source, "local:")
	}
	return filepath.Join(e.ContentDir, plural, sourceName)
}

// doctorSkills reports, per skill, whether its content is present at the right
// source (builtin: from the materialized catalog, local: from the content dir)
// and whether it is linked into the tool's skills directory.
func doctorSkills(e adapter.ProjectionContext, tool string, entries []config.NamedResource) []string {
	return doctorResource(e, tool, doctorOp{
		kind:    "skill",
		entries: entries,
		sourcePath: func(e adapter.ProjectionContext, entry config.NamedResource, _ string) (string, bool) {
			return sourceDir(e, entry, "skills", e.CatalogRoot), false
		},
		linkPath: func(e adapter.ProjectionContext, tool string, entry config.NamedResource) string {
			return filepath.Join(resourcepath.Dir(resourcepath.Skill, tool, entry.Resource.Scope, e.Home, e.ProjectRoot), entry.Name)
		},
	})
}

// doctorCommands reports, per command, whether its content file is present at
// the right source (builtin: from the materialized command root, local: from
// the content dir) and whether it is linked into the tool's command directory.
func doctorCommands(e adapter.ProjectionContext, tool string, entries []config.NamedResource) []string {
	return doctorResource(e, tool, doctorOp{
		kind:    "command",
		entries: entries,
		sourcePath: func(e adapter.ProjectionContext, entry config.NamedResource, _ string) (string, bool) {
			return sourceDir(e, entry, "commands", e.CommandCatalogRoot) + ".md", false
		},
		linkPath: func(e adapter.ProjectionContext, tool string, entry config.NamedResource) string {
			return filepath.Join(resourcepath.Dir(resourcepath.Command, tool, entry.Resource.Scope, e.Home, e.ProjectRoot), resourcepath.CommandFile(tool, entry.Name))
		},
	})
}

// doctorSubagents reports, per subagent, whether its content file is present at
// the right source (builtin: from the materialized subagent root, local: from
// the content dir) and whether it is linked into the tool's agent directory.
func doctorSubagents(e adapter.ProjectionContext, tool string, entries []config.NamedResource) []string {
	return doctorResource(e, tool, doctorOp{
		kind:    "subagent",
		entries: entries,
		sourcePath: func(e adapter.ProjectionContext, entry config.NamedResource, tool string) (string, bool) {
			switch {
			case strings.HasPrefix(entry.Resource.Source, "builtin:"):
				// Mirror the adapter's per-tool variant preference: a subagent
				// with a neutral homonto: block is materialized as
				// <name>.<tool>.md and linked from there; fall back to the
				// shared <name>.md otherwise.
				base := strings.TrimPrefix(entry.Resource.Source, "builtin:")
				variant := filepath.Join(e.SubagentCatalogRoot, base+"."+tool+".md")
				shared := filepath.Join(e.SubagentCatalogRoot, base+".md")
				if fsutil.FileExists(variant) {
					return variant, false
				}
				// No variant. Mirror the adapters' skip rule too: an agent
				// that renders nothing for this tool (the Claude side of an
				// OpenCode-primary agent) is deliberately not projected here,
				// so its absent link is correct — warning about it would be a
				// permanent finding no apply could ever clear.
				if data, rerr := os.ReadFile(shared); rerr == nil {
					needsTransform, transformErr := agentfm.NeedsTransform(data)
					if needsTransform && transformErr == nil {
						if projects, perr := agentfm.ProjectsFor(data, tool); perr == nil && !projects {
							return "", true
						}
					}
				}
				return shared, false
			case strings.HasPrefix(entry.Resource.Source, "remote:"):
				return filepath.Join(e.RemoteSubagentDir, entry.Name+".md"), false
			default:
				return sourceDir(e, entry, "subagents", e.SubagentCatalogRoot) + ".md", false
			}
		},
		linkPath: func(e adapter.ProjectionContext, tool string, entry config.NamedResource) string {
			return filepath.Join(resourcepath.Dir(resourcepath.Subagent, tool, entry.Resource.Scope, e.Home, e.ProjectRoot), entry.Name+".md")
		},
	})
}
