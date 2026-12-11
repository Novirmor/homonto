package opencode

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Novirmor/homonto/internal/agentfm"
	"github.com/Novirmor/homonto/internal/config"
	"github.com/Novirmor/homonto/internal/fsutil"
	"github.com/Novirmor/homonto/internal/link"
	"github.com/Novirmor/homonto/internal/resourcepath"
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
	var out []string
	opencodeSkills, oerr := e.Cfg.ExpandedSkillEntriesForTool("opencode")
	if oerr != nil {
		out = append(out, fmt.Sprintf("warn: cannot expand opencode skills: %v", oerr))
	} else {
		out = append(out, e.doctorSkills("opencode", opencodeSkills)...)
	}
	opencodeCommands, ocerr := e.Cfg.ExpandedCommandEntriesForTool("opencode")
	if ocerr != nil {
		out = append(out, fmt.Sprintf("warn: cannot expand opencode commands: %v", ocerr))
	} else {
		out = append(out, e.doctorCommands("opencode", opencodeCommands)...)
	}
	opencodeSubagents, osaerr := e.Cfg.ExpandedSubagentEntriesForTool("opencode")
	if osaerr != nil {
		out = append(out, fmt.Sprintf("warn: cannot expand opencode subagents: %v", osaerr))
	} else {
		out = append(out, e.doctorSubagents("opencode", opencodeSubagents)...)
	}
	return out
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

// doctorOp parameterizes the per-resource health probe so the three near-
// identical doctor{Skills,Commands,Subagents} methods share one walk. Each
// kind supplies its own sourcePath (where the content lives) and linkPath
// (where it is symlinked into the tool).
type doctorOp struct {
	kind       string // "skill" | "command" | "subagent"
	entries    []config.NamedResource
	sourcePath func(e ProjectionContext, entry config.NamedResource, tool string) (path string, skip bool)
	linkPath   func(e ProjectionContext, tool string, entry config.NamedResource) string
}

// doctorResource walks op.entries and reports per-entry ok (content present and
// linked into the tool) or warn (content missing or link stale). skip=true on
// the sourcePath call suppresses the entry entirely — used for the subagent
// "deliberately not projected here" case so a by-design absence is never
// reported as a fixable finding.
func (e ProjectionContext) doctorResource(tool string, op doctorOp) []string {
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
func (e ProjectionContext) sourceDir(entry config.NamedResource, plural, catalogDir string) string {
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
func (e ProjectionContext) doctorSkills(tool string, entries []config.NamedResource) []string {
	return e.doctorResource(tool, doctorOp{
		kind:    "skill",
		entries: entries,
		sourcePath: func(e ProjectionContext, entry config.NamedResource, _ string) (string, bool) {
			return e.sourceDir(entry, "skills", e.CatalogRoot), false
		},
		linkPath: func(e ProjectionContext, tool string, entry config.NamedResource) string {
			return filepath.Join(resourcepath.Dir(resourcepath.Skill, tool, entry.Resource.Scope, e.Home, e.ProjectRoot), entry.Name)
		},
	})
}

// doctorCommands reports, per command, whether its content file is present at
// the right source (builtin: from the materialized command root, local: from
// the content dir) and whether it is linked into the tool's command directory.
func (e ProjectionContext) doctorCommands(tool string, entries []config.NamedResource) []string {
	return e.doctorResource(tool, doctorOp{
		kind:    "command",
		entries: entries,
		sourcePath: func(e ProjectionContext, entry config.NamedResource, _ string) (string, bool) {
			return e.sourceDir(entry, "commands", e.CommandCatalogRoot) + ".md", false
		},
		linkPath: func(e ProjectionContext, tool string, entry config.NamedResource) string {
			return filepath.Join(resourcepath.Dir(resourcepath.Command, tool, entry.Resource.Scope, e.Home, e.ProjectRoot), entry.Name+".md")
		},
	})
}

// doctorSubagents reports, per subagent, whether its content file is present at
// the right source (builtin: from the materialized subagent root, local: from
// the content dir) and whether it is linked into the tool's agent directory.
func (e ProjectionContext) doctorSubagents(tool string, entries []config.NamedResource) []string {
	return e.doctorResource(tool, doctorOp{
		kind:    "subagent",
		entries: entries,
		sourcePath: func(e ProjectionContext, entry config.NamedResource, tool string) (string, bool) {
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
				return e.sourceDir(entry, "subagents", e.SubagentCatalogRoot) + ".md", false
			}
		},
		linkPath: func(e ProjectionContext, tool string, entry config.NamedResource) string {
			return filepath.Join(resourcepath.Dir(resourcepath.Subagent, tool, entry.Resource.Scope, e.Home, e.ProjectRoot), entry.Name+".md")
		},
	})
}
