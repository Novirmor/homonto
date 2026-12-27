package projection

import (
	"maps"
	"slices"

	embedded "github.com/Novirmor/homonto/catalog"
	"github.com/Novirmor/homonto/internal/agentfm"
)

// Keep the coordinator's recovery instructions and available workers in sync
// with the dispatch grants for this harness, including installed aliases.
func (e *Projector) configureDispatch(tool string, ctx *agentfm.RenderContext) error {
	if ctx.Names["homonto"] == "" {
		return nil
	}
	inst, err := e.Cfg.InstallationFor(tool)
	if err != nil {
		return err
	}
	ctx.FallbackTool = inst.RuntimeFallback() != ""
	ctx.GitHubTools = slices.Contains(inst.Hosts, "github")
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
	ctx.ExpertWorkers = map[string]bool{}
	ctx.CoordinatorContext, err = e.dispatchExperts(tool, dispatch, ctx.ExpertWorkers)
	if err != nil {
		return err
	}
	agents := slices.Sorted(maps.Keys(dispatch))
	ctx.CoordinatorAgents = &agents
	// Repo-scoped roles can use manual retries without a project runtime.
	if fallback := ctx.Names["safeguard_fallback"]; fallback != "" && dispatch[fallback] {
		ctx.CoordinatorContext += "\n" + embedded.SafeguardRetry(fallback)
	}
	return nil
}
