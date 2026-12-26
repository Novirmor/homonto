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
	"github.com/Novirmor/homonto/internal/agentfm"
	"github.com/Novirmor/homonto/internal/config"
	"github.com/Novirmor/homonto/internal/integrations/antigravity"
	"github.com/Novirmor/homonto/internal/integrations/claude"
	"github.com/Novirmor/homonto/internal/integrations/generic"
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
	// ConfigPath is the selected homonto.toml a harness runtime binds to.
	ConfigPath string
}

// WorkflowRuntime composes the OpenCode workflow plugin runtime. Claude Code's
// runtime is the binary itself (`homonto runtime`), wired by its adapter's
// project files, so it needs no catalog plugin.
func WorkflowRuntime(cfg *config.Config, configPath, projectRoot, stateDir, pluginRoot string) adapter.Runtime {
	return opencode.WorkflowContext{Cfg: cfg, ConfigPath: configPath, ProjectRoot: projectRoot, StateDir: stateDir, PluginCatalogRoot: pluginRoot}
}

// HarnessContext composes the native rendering and diagnostics of every
// harness the config targets: OpenCode and Claude Code
// (ADR 0095). This is composition, not a public plugin API.
func HarnessContext(ctx adapter.ProjectionContext) adapter.HarnessContext {
	var parts composite
	if ctx.Cfg == nil || ctx.Cfg.TargetsHarness(config.HarnessOpenCode) {
		parts = append(parts, opencode.ProjectionContext{ProjectionContext: ctx})
	}
	if ctx.Cfg != nil && ctx.Cfg.TargetsHarness(config.HarnessClaude) {
		parts = append(parts, claude.ProjectionContext{ProjectionContext: ctx})
	}
	if ctx.Cfg != nil && ctx.Cfg.TargetsHarness(config.HarnessAntigravity) {
		parts = append(parts, antigravity.ProjectionContext{ProjectionContext: ctx})
	}
	if ctx.Cfg != nil && ctx.Cfg.TargetsHarness(config.HarnessGeneric) {
		parts = append(parts, generic.ProjectionContext{ProjectionContext: ctx})
	}
	if len(parts) == 0 {
		parts = append(parts, opencode.ProjectionContext{ProjectionContext: ctx})
	}
	if len(parts) == 1 {
		return parts[0]
	}
	return parts
}

// composite merges several harness contexts in harness order.
type composite []adapter.HarnessContext

func (c composite) RenderContexts(targets map[string]map[string]bool) (map[string]agentfm.RenderContext, error) {
	out := map[string]agentfm.RenderContext{}
	for _, h := range c {
		got, err := h.RenderContexts(targets)
		if err != nil {
			return nil, err
		}
		for tool, ctx := range got {
			out[tool] = ctx
		}
	}
	return out, nil
}

func (c composite) collect(f func(adapter.HarnessContext) []string) []string {
	var out []string
	for _, h := range c {
		out = append(out, f(h)...)
	}
	return out
}

func (c composite) ConfigDiagnostics() []string {
	return c.collect(adapter.HarnessContext.ConfigDiagnostics)
}

func (c composite) ResourceDiagnostics() []string {
	return c.collect(adapter.HarnessContext.ResourceDiagnostics)
}

func (c composite) Warnings() []string { return c.collect(adapter.HarnessContext.Warnings) }

func (c composite) PluginSources() []string { return c.collect(adapter.HarnessContext.PluginSources) }

func (c composite) ValidateWorkspace() error {
	for _, h := range c {
		if err := h.ValidateWorkspace(); err != nil {
			return err
		}
	}
	return nil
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
	return r.BuildActive(d, func(string) bool { return true })
}

// BuildActive constructs the registered adapters active reports, in
// registration order. A harness the config does not target and that holds
// no recorded state is never read or written.
func (r *Registry) BuildActive(d Deps, active func(id string) bool) []adapter.Adapter {
	out := make([]adapter.Adapter, 0, len(r.order))
	for _, id := range r.order {
		if active(id) {
			out = append(out, r.factories[id](d))
		}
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
// OpenCode first, then Claude Code (ADR 0095).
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
	r.Register(config.HarnessClaude, func(d Deps) adapter.Adapter {
		return claude.New(d.Home, d.ContentDir).
			WithProjectRoot(d.ProjectRoot).
			WithCatalogRoot(d.CatalogDir).
			WithCommandCatalogRoot(d.CommandCatalogDir).
			WithSubagentCatalogRoot(d.SubagentCatalogDir).
			WithRemoteSubagentRoot(d.RemoteSubagentDir).
			WithConfigPath(d.ConfigPath).
			WithRepo(d.Repo)
	})
	r.Register(config.HarnessAntigravity, func(d Deps) adapter.Adapter {
		return antigravity.New(d.Home, d.ContentDir).
			WithProjectRoot(d.ProjectRoot).
			WithCatalogRoot(d.CatalogDir).
			WithCommandCatalogRoot(d.CommandCatalogDir).
			WithSubagentCatalogRoot(d.SubagentCatalogDir).
			WithRemoteSubagentRoot(d.RemoteSubagentDir).
			WithConfigPath(d.ConfigPath).
			WithRepo(d.Repo)
	})
	r.Register(config.HarnessGeneric, func(d Deps) adapter.Adapter {
		return generic.New(d.Home, d.ContentDir).
			WithProjectRoot(d.ProjectRoot).
			WithCatalogRoot(d.CatalogDir).
			WithCommandCatalogRoot(d.CommandCatalogDir).
			WithSubagentCatalogRoot(d.SubagentCatalogDir).
			WithRemoteSubagentRoot(d.RemoteSubagentDir).
			WithConfigPath(d.ConfigPath).
			WithRepo(d.Repo)
	})
	return r
}
