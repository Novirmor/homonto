package opencode

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Novirmor/homonto/internal/adapter/baseadapter"
	"github.com/Novirmor/homonto/internal/agentfm"
	"github.com/Novirmor/homonto/internal/config"
)

func (e ProjectionContext) RenderContexts(targets map[string]map[string]bool) (map[string]agentfm.RenderContext, error) {
	scope, err := baseadapter.ScopeFor(e.ProjectionContext, "opencode")
	if err != nil {
		return nil, err
	}
	recordRoots := scope.RecordRoots
	externalDirectoriesByAgent := scope.AllowByAgent
	externalDirectoryDeniesByAgent := scope.DenyByAgent
	editDirectoryDeniesByAgent := map[string][]string{}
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
					for _, base := range []string{directory, baseadapter.CanonicalPath(directory)} {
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
	installed := make(map[string]bool, len(names))
	for source := range names {
		installed[source] = true
	}
	overrides := map[string]agentfm.ModelSpec{}
	for name, r := range e.Cfg.SubagentOverridesFor("opencode", installed) {
		overrides[name] = agentfm.ModelSpec{
			Model:        r.Model,
			Variant:      r.Variant,
			Effort:       r.Effort,
			Steps:        r.Steps,
			BashAllowAdd: r.BashAllowAdd,
		}
	}
	return map[string]agentfm.RenderContext{
		"opencode": {
			Names:                          names,
			Overrides:                      overrides,
			ShellProxy:                     e.Cfg.ResolvedTooling().ShellProxy,
			ExternalDirectoriesByAgent:     externalDirectoriesByAgent,
			ExternalDirectoryDeniesByAgent: externalDirectoryDeniesByAgent,
			EditDirectoryDeniesByAgent:     editDirectoryDeniesByAgent,
			Targets:                        targets["opencode"],
		},
	}, nil
}
