package adapter

import (
	"github.com/Novirmor/homonto/internal/agentfm"
	"github.com/Novirmor/homonto/internal/config"
	"github.com/Novirmor/homonto/internal/workspace"
)

// ProjectionContext is the shared, resolved input for native harness rendering
// and diagnostics. Native configuration remains in the harness's own schema.
type ProjectionContext struct {
	Cfg                                                                     *config.Config
	Home, ContentDir, ProjectRoot, ConfigPath                               string
	CatalogRoot, CommandCatalogRoot, SubagentCatalogRoot, RemoteSubagentDir string
	WorkspaceLayout                                                         workspace.Layout
}

// HarnessContext handles harness-specific rendering policy and health checks.
type HarnessContext interface {
	RenderContexts(targets map[string]map[string]bool) (map[string]agentfm.RenderContext, error)
	ConfigDiagnostics() []string
	ResourceDiagnostics() []string
	Warnings() []string
	PluginSources() []string
	ValidateWorkspace() error
}
