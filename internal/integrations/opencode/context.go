package opencode

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Novirmor/homonto/internal/adapter"
)

// ProjectionContext carries the common inputs needed by OpenCode's native
// rendering and health checks.
type ProjectionContext struct{ adapter.ProjectionContext }

func (e ProjectionContext) PluginSources() []string {
	var out []string
	for _, plugin := range e.Cfg.Plugins.OpenCode {
		if plugin.IsEnabled() {
			out = append(out, plugin.Source)
		}
	}
	sort.Strings(out)
	return out
}

func (e ProjectionContext) ValidateWorkspace() error {
	if e.WorkspaceLayout.WorktreesDir != "" {
		var names []string
		for name := range e.WorkspaceLayout.Repos {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			if strings.ContainsAny(name, "*?") {
				return fmt.Errorf("repos.%s: worktree namespace contains OpenCode permission wildcard characters", name)
			}
		}
	}
	return nil
}
