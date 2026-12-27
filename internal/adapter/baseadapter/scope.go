package baseadapter

import (
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/Novirmor/homonto/internal/adapter"
	"github.com/Novirmor/homonto/internal/agentfm"
)

// WorkspaceScope is the directory scope every harness renders for the
// builtin roles (ADR 0068): which directories outside the project each role
// may reach, and which workflow-record roots writers may not.
type WorkspaceScope struct {
	// RecordRoots are the workflow-record root, absolute and canonical.
	RecordRoots []string
	// AllowByAgent lists, per builtin role, the external directories it may
	// reach. A role present here is scoped: everything else outside the
	// project is denied to it. Empty when no workflow package is installed.
	AllowByAgent map[string][]string
	// DenyByAgent lists the record roots each writer role may not reach.
	DenyByAgent map[string][]string
}

// ScopeFor computes the workspace scope for tool's installed skills.
func ScopeFor(e adapter.ProjectionContext, tool string) (WorkspaceScope, error) {
	return ScopeForSkills(e, tool, "", "")
}

// ScopeForSkills follows the same skill directory overrides as Base.
func ScopeForSkills(e adapter.ProjectionContext, tool, projectSkillsDir, userSkillsDir string) (WorkspaceScope, error) {
	external := make([]string, 0, len(e.Cfg.RepoDirs()))
	for _, dir := range e.Cfg.RepoDirs() {
		external = append(external, dir)
	}
	if e.WorkspaceLayout.ExplicitRepos() && e.WorkspaceLayout.WorktreesDir != "" {
		for name := range e.WorkspaceLayout.Repos {
			external = append(external, filepath.Join(e.WorkspaceLayout.WorktreesDir, name))
		}
	}
	sort.Strings(external)
	records := e.Cfg.Workflow.RootOrDefault()
	if e.WorkspaceLayout.ExplicitRepos() {
		records = e.WorkspaceLayout.WorkflowRoot
	} else if !filepath.IsAbs(records) {
		records = filepath.Join(e.ProjectRoot, records)
	}
	scope := WorkspaceScope{
		RecordRoots:  []string{records, CanonicalPath(records)},
		AllowByAgent: map[string][]string{},
		DenyByAgent:  map[string][]string{},
	}
	roles, err := agentfm.BuiltinRoles()
	if err != nil {
		return WorkspaceScope{}, err
	}
	// Native record protection follows the builtin role even when installed
	// directly rather than through a package. It grants no external access.
	for agent, role := range roles {
		if role.Writer {
			scope.DenyByAgent[agent] = scope.RecordRoots
		}
	}
	experts, err := e.Cfg.ResolvedExperts(tool)
	if err != nil {
		return WorkspaceScope{}, err
	}
	installed := len(experts) != 0
	for _, resource := range e.Cfg.Packages {
		if !slices.Contains(resource.TargetsOrAll(), tool) {
			continue
		}
		switch resource.Source {
		case "builtin:onto", "builtin:to", "builtin:no", "builtin:h":
			installed = true
		}
	}
	if !installed {
		return scope, nil
	}
	// Grant only selected skill installations and their desired content roots,
	// never all of HOME or even all user-installed skills.
	if skills, err := e.Cfg.ExpandedSkillEntriesForTool(tool); err == nil {
		for _, skill := range skills {
			root := e.ProjectRoot
			if skill.Repo != "" {
				root = e.Cfg.RepoDirs()[skill.Repo]
			}
			base := Base{Tool: tool, Home: e.Home, ProjectRoot: root, ProjectSkillsDir: projectSkillsDir, UserSkillsDir: userSkillsDir}
			dir := filepath.Join(base.SkillsDir(skill.Resource.Scope), skill.Name)
			external = append(external, dir)
			// Resolve the parent, not a stale installed link to an old source.
			external = append(external, filepath.Join(CanonicalPath(filepath.Dir(dir)), skill.Name))
			var source string
			switch {
			case strings.HasPrefix(skill.Resource.Source, "builtin:"):
				source = filepath.Join(e.CatalogRoot, strings.TrimPrefix(skill.Resource.Source, "builtin:"))
			case strings.HasPrefix(skill.Resource.Source, "local:"):
				source = filepath.Join(e.ContentDir, "skills", strings.TrimPrefix(skill.Resource.Source, "local:"))
			}
			if source != "" {
				external = append(external, source, CanonicalPath(source))
			}
		}
	}
	// Every builtin role may read workflow records, even outside the
	// project. A writer's record denies render last and remove that allow.
	for agent := range roles {
		scope.AllowByAgent[agent] = append(append([]string(nil), external...), scope.RecordRoots...)
	}
	// Only validated package workers inherit workspace access. Referenced
	// native agents keep the user's policies.
	for _, expert := range experts {
		if !expert.External {
			for _, name := range []string{expert.Analyst, expert.Reviewer} {
				scope.AllowByAgent[name] = append(append([]string(nil), external...), scope.RecordRoots...)
			}
		}
	}
	return scope, nil
}

// CanonicalPath resolves existing ancestors, since materialization may not
// have created the leaf yet: a first apply and its repeat grant exactly the
// same roots.
func CanonicalPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	parent := filepath.Dir(path)
	if parent == path {
		return path
	}
	return filepath.Join(CanonicalPath(parent), filepath.Base(path))
}
