// Package registry is the tool-id-keyed adapter registry: the projector sources its
// tool adapters from here instead of a hardcoded slice, so adding a built-in
// adapter is a single registration in Builtins() rather than an edit to the
// projection's composition root. Deps bundles the construction inputs an adapter may
// need; a Factory builds one adapter from them.
package registry

import (
	"fmt"
	"slices"

	"github.com/Novirmor/homonto/internal/adapter"
	"github.com/Novirmor/homonto/internal/config"
	"github.com/Novirmor/homonto/internal/integrations/opencode"
)

// Deps are the construction inputs shared across adapters. An adapter's Factory
// uses whichever fields it needs (Codex, for instance, uses only Home).
type Deps struct {
	Home               string
	ContentDir         string
	ProjectRoot        string
	Repo               string // empty for the config root; otherwise the repository alias
	CatalogDir         string
	CommandCatalogDir  string
	SubagentCatalogDir string
	PluginCatalogDir   string
	RemoteSubagentDir  string
}

// WorkflowRuntime composes the builtin harness runtime. OpenCode is the only
// supported harness today; core need not know its native files or binding.
func WorkflowRuntime(cfg *config.Config, configPath, projectRoot, stateDir, pluginRoot string) adapter.Runtime {
	return opencode.WorkflowContext{Cfg: cfg, ConfigPath: configPath, ProjectRoot: projectRoot, StateDir: stateDir, PluginCatalogRoot: pluginRoot}
}

// HarnessContext selects the native implementation of rendering and diagnostics.
// Only OpenCode ships today; this is composition, not a public plugin API.
func HarnessContext(ctx adapter.ProjectionContext) adapter.HarnessContext {
	return opencode.ProjectionContext{ProjectionContext: ctx}
}

// Factory builds one adapter from the shared dependencies.
type Factory func(Deps) adapter.Adapter

// Registry holds adapter factories keyed by tool id, preserving registration
// order so the built adapter list is deterministic.
type Registry struct {
	order     []string
	factories map[string]Factory
}

// New returns an empty registry.
func New() *Registry {
	return &Registry{factories: map[string]Factory{}}
}

// Register adds a factory under a tool id. It panics on a duplicate id — a
// double registration is a programming error, caught at startup, not silently
// shadowed.
func (r *Registry) Register(id string, f Factory) {
	if _, dup := r.factories[id]; dup {
		panic(fmt.Sprintf("registry: adapter %q already registered", id))
	}
	r.factories[id] = f
	r.order = append(r.order, id)
}

// IDs returns the registered tool identifiers in registration order.
func (r *Registry) IDs() []string {
	return slices.Clone(r.order)
}

// Build constructs every registered adapter from d, in registration order.
func (r *Registry) Build(d Deps) []adapter.Adapter {
	out := make([]adapter.Adapter, 0, len(r.order))
	for _, id := range r.order {
		out = append(out, r.factories[id](d))
	}
	return out
}

// BuildOne constructs the named harness adapter with the given scoping inputs.
func (r *Registry) BuildOne(id string, d Deps) (adapter.Adapter, error) {
	f, ok := r.factories[id]
	if !ok {
		return nil, fmt.Errorf("adapter: unknown harness %q", id)
	}
	return f(d), nil
}

// Builtins returns a fresh registry with the built-in adapters registered. This
// is the single place built-in adapters are wired: adding one is one Register
// line here. A fresh registry per call keeps it free of global mutable state.
// OpenCode is the only adapter since v0.13.0 (Claude Code and the codex pilot
// were removed; see the v0.13.0 entry in CHANGELOG.md).
func Builtins() *Registry {
	r := New()
	r.Register("opencode", func(d Deps) adapter.Adapter {
		return opencode.New(d.Home, d.ContentDir).
			WithProjectRoot(d.ProjectRoot).
			WithCatalogRoot(d.CatalogDir).
			WithCommandCatalogRoot(d.CommandCatalogDir).
			WithSubagentCatalogRoot(d.SubagentCatalogDir).
			WithPluginCatalogRoot(d.PluginCatalogDir).
			WithRemoteSubagentRoot(d.RemoteSubagentDir).
			WithRepo(d.Repo)
	})
	return r
}
