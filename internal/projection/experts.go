package projection

import (
	"maps"
	"slices"

	"github.com/Novirmor/homonto/internal/agentfm"
	"github.com/Novirmor/homonto/internal/catalog"
)

// Skills are shared across harnesses. Keep the inventory on the per-harness
// coordinator so it always agrees with that coordinator's actual permissions.
func (e *Projector) configureDispatch(tool string, ctx *agentfm.RenderContext) error {
	if ctx.Names["homonto"] == "" {
		return nil
	}
	roles, err := agentfm.BuiltinRoles()
	if err != nil {
		return err
	}
	dispatch := map[string]bool{}
	for source, installed := range ctx.Names {
		if role, builtin := roles[source]; builtin && !role.Coordinator {
			dispatch[installed] = true
		}
	}
	experts, err := e.Cfg.ResolvedExperts(tool)
	if err != nil {
		return err
	}
	ctx.ExpertWorkers = map[string]bool{}
	for _, expert := range experts {
		for _, name := range []string{expert.Analyst, expert.Reviewer} {
			if name != "" {
				dispatch[name] = true
				if !expert.External {
					ctx.ExpertWorkers[name] = true
				}
			}
		}
	}
	agents := slices.Sorted(maps.Keys(dispatch))
	ctx.CoordinatorAgents = &agents
	ctx.CoordinatorContext = string(catalog.RenderExperts(experts))
	return nil
}
