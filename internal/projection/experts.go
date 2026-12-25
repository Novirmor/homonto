package projection

import "github.com/Novirmor/homonto/internal/catalog"

// Skills are shared across harnesses. Keep the inventory on the per-harness
// coordinator so it always agrees with that coordinator's actual permissions.
func (e *Projector) dispatchExperts(tool string, dispatch, managed map[string]bool) (string, error) {
	experts, err := e.Cfg.ResolvedExperts(tool)
	if err != nil {
		return "", err
	}
	for _, expert := range experts {
		for _, name := range []string{expert.Analyst, expert.Reviewer} {
			if name != "" {
				dispatch[name] = true
				if !expert.External {
					managed[name] = true
				}
			}
		}
	}
	return string(catalog.RenderExperts(experts)), nil
}
