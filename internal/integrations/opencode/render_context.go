package opencode

import (
	"fmt"
	"github.com/Novirmor/homonto/internal/agentfm"
	"github.com/Novirmor/homonto/internal/config"
	"github.com/Novirmor/homonto/internal/resourcepath"
	"path/filepath"
	"sort"
	"strings"
)

func (e ProjectionContext) RenderContexts(targets map[string]map[string]bool) (map[string]agentfm.RenderContext, error) {
	externalDirectories := make([]string, 0, len(e.Cfg.RepoDirs()))
	for _, dir := range e.Cfg.RepoDirs() {
		externalDirectories = append(externalDirectories, dir)
	}
	if e.WorkspaceLayout.ExplicitRepos() && e.WorkspaceLayout.WorktreesDir != "" {
		for name := range e.WorkspaceLayout.Repos {
			externalDirectories = append(externalDirectories, filepath.Join(e.WorkspaceLayout.WorktreesDir, name))
		}
	}
	sort.Strings(externalDirectories)
	externalDirectoriesByAgent := map[string][]string{}
	externalDirectoryDeniesByAgent := map[string][]string{}
	editDirectoryDeniesByAgent := map[string][]string{}
	records := e.Cfg.Workflow.RootOrDefault()
	if e.WorkspaceLayout.ExplicitRepos() {
		records = e.WorkspaceLayout.WorkflowRoot
	} else if !filepath.IsAbs(records) {
		records = filepath.Join(e.ProjectRoot, records)
	}
	recordRoots := []string{records, permissionCanonicalPath(records)}
	roles, err := agentfm.BuiltinRoles()
	if err != nil {
		return nil, err
	}
	// Native record protection follows the builtin role even when installed
	// directly rather than through a framework. It grants no external access.
	for agent, role := range roles {
		if role.Writer {
			externalDirectoryDeniesByAgent[agent] = recordRoots
		}
	}
	// ADR 0068: builtin workers may inspect all declared repositories. Directory
	// access does not grant shell or edit capability to read-only specialists.
	workflowFrameworkInstalled := false
	for _, resource := range e.Cfg.Packages {
		switch resource.Source {
		case "builtin:onto", "builtin:to", "builtin:no", "builtin:h":
			workflowFrameworkInstalled = true
		}
	}
	if workflowFrameworkInstalled {
		// Grant only selected skill installations and their desired content roots,
		// never all of HOME or even all user-installed skills.
		if skills, err := e.Cfg.ExpandedSkillEntriesForTool("opencode"); err == nil {
			for _, skill := range skills {
				root := e.ProjectRoot
				if skill.Repo != "" {
					root = e.Cfg.RepoDirs()[skill.Repo]
				}
				installed := filepath.Join(resourcepath.Dir(resourcepath.Skill, "opencode", skill.Resource.Scope, e.Home, root), skill.Name)
				externalDirectories = append(externalDirectories, installed)
				// Resolve the parent, not a stale installed link to an old source.
				externalDirectories = append(externalDirectories, filepath.Join(permissionCanonicalPath(filepath.Dir(installed)), skill.Name))
				var source string
				switch {
				case strings.HasPrefix(skill.Resource.Source, "builtin:"):
					source = filepath.Join(e.CatalogRoot, strings.TrimPrefix(skill.Resource.Source, "builtin:"))
				case strings.HasPrefix(skill.Resource.Source, "local:"):
					source = filepath.Join(e.ContentDir, "skills", strings.TrimPrefix(skill.Resource.Source, "local:"))
				}
				if source != "" {
					externalDirectories = append(externalDirectories, source, permissionCanonicalPath(source))
				}
			}
		}
		// Every builtin role may read workflow records, even outside the
		// project. A writer's record denies render last and remove that allow.
		for agent := range roles {
			externalDirectoriesByAgent[agent] = append(append([]string(nil), externalDirectories...), recordRoots...)
		}
	}
	names := map[string]string{}
	if entries, err := e.Cfg.ExpandedSubagentEntriesForTool("opencode"); err == nil {
		for _, entry := range entries {
			if source, ok := config.SubagentCatalogName(entry.Resource.Source); ok {
				names[source] = entry.Name
				if len(externalDirectoryDeniesByAgent[source]) == 0 {
					continue
				}
				// User-scoped workflow agents use this configuration's launch root;
				// a repo-targeted project install instead belongs to that repository.
				directory := e.ProjectRoot
				if entry.Resource.Scope == "project" && entry.Repo != "" {
					directory = e.Cfg.RepoDirs()[entry.Repo]
				}
				for _, root := range recordRoots {
					// V2 checks internal edits relative to the active Location,
					// and external files by absolute canonical path (already
					// included in recordRoots). Mixing in V1 worktree-relative
					// paths would deny unrelated source files in nested layouts.
					for _, base := range []string{directory, permissionCanonicalPath(directory)} {
						rel, err := filepath.Rel(base, root)
						if err != nil {
							return nil, fmt.Errorf("permission host %q records %q: %w", base, root, err)
						}
						if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
							continue
						}
						editDirectoryDeniesByAgent[source] = append(editDirectoryDeniesByAgent[source], rel)
					}
				}
			}
		}
	}
	overrides := func(pick func(config.Subagent) config.ModelRoute) map[string]agentfm.ModelSpec {
		m := map[string]agentfm.ModelSpec{}
		for key, sa := range e.Cfg.Subagents {
			r := pick(sa)
			if !r.IsSet() {
				continue
			}
			// Resolve to the CATALOG name, which is what materialization renders
			// per file. A declared entry carries it in its builtin: source; a
			// tune-only entry names it directly (it retunes a framework's agent,
			// whose config key IS its catalog name).
			name := key
			if !sa.IsTuneOnly() {
				cat, ok := config.SubagentCatalogName(sa.Source)
				if !ok {
					continue // local:/remote: content is not catalog-keyed
				}
				name = cat
			}
			m[name] = agentfm.ModelSpec{Model: r.Model, Variant: r.Variant, Effort: r.Effort, Steps: r.Steps, BashAllowAdd: r.BashAllowAdd}
		}
		skeptic := m["no-skeptic"]
		if _, installed := names["no-skeptic"]; installed && skeptic.Model == "" {
			reviewer := m["no-reviewer"]
			skeptic.Model = reviewer.Model
			if skeptic.Variant == "" {
				skeptic.Variant = reviewer.Variant
			}
			m["no-skeptic"] = skeptic
		}
		return m
	}
	return map[string]agentfm.RenderContext{
		"opencode": {
			Names:                          names,
			Overrides:                      overrides(func(s config.Subagent) config.ModelRoute { return s.OpenCode }),
			ShellProxy:                     e.Cfg.ResolvedTooling().ShellProxy,
			ExternalDirectoriesByAgent:     externalDirectoriesByAgent,
			ExternalDirectoryDeniesByAgent: externalDirectoryDeniesByAgent,
			EditDirectoryDeniesByAgent:     editDirectoryDeniesByAgent,
			Targets:                        targets["opencode"],
		},
	}, nil
}

// Materialization may not have created the leaf yet. Resolve existing ancestors
// so a first apply and its repeat grant exactly the same bounded content root.
func permissionCanonicalPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	parent := filepath.Dir(path)
	if parent == path {
		return path
	}
	return filepath.Join(permissionCanonicalPath(parent), filepath.Base(path))
}
