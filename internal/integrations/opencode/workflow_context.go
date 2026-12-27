package opencode

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/Novirmor/homonto/internal/adapter"
	"github.com/Novirmor/homonto/internal/config"
	"github.com/Novirmor/homonto/internal/fsutil"
)

// WorkflowContext owns the OpenCode workflow plugin's binding and projection.
// The core supplies canonical roots and selected configuration; this integration
// owns link names, compatibility cleanup, and native plugin-file requirements.
type WorkflowContext struct {
	Cfg                                                  *config.Config
	ConfigPath, ProjectRoot, StateDir, PluginCatalogRoot string
}

// RequiredPlugins lists native context resources that must be materialized
// even when no package explicitly declares them.
func (e WorkflowContext) RequiredPlugins() []string {
	var out []string
	if e.Cfg.WorkflowContextEnabled() {
		out = append(out, WorkflowPlugin)
	}
	if e.Cfg.HUDEnabled(config.HarnessOpenCode) {
		out = append(out, HUDPlugin)
	}
	return out
}

// PlanCatalog captures the binding bytes and native file requirements for
// this plan; it does not write to the catalog.
func (e WorkflowContext) PlanCatalog(plugins []string) (adapter.RuntimeCatalog, error) {
	p := workflowCatalog{context: e, plugins: slices.Clone(plugins), enabled: e.Cfg.WorkflowContextEnabled()}
	if slices.Contains(plugins, WorkflowPlugin) {
		var err error
		p.binding, err = e.Binding()
		if err != nil {
			return nil, err
		}
	}
	return p, nil
}

type workflowCatalog struct {
	context WorkflowContext
	plugins []string
	enabled bool
	binding []byte
}

func (p workflowCatalog) Fingerprint() string {
	if len(p.binding) == 0 {
		return ""
	}
	digest := sha256.Sum256(p.binding)
	return ":" + hex.EncodeToString(digest[:])
}

func (p workflowCatalog) Present() bool {
	return PluginDirectoriesPresent(p.context.PluginCatalogRoot, p.plugins, p.enabled) && p.context.BindingPresent(p.binding)
}

func (p workflowCatalog) Materialize() error {
	if len(p.binding) == 0 {
		return nil
	}
	if err := fsutil.WriteControlPlaneWithin(p.context.StateDir, p.context.BindingPath(), p.binding, 0o644); err != nil {
		return fmt.Errorf("workflow bridge binding: %w", err)
	}
	return nil
}

// Preflight checks every destination before the core modifies any catalog files.
func (e WorkflowContext) Preflight() error {
	for _, link := range e.workflowPluginLinks() {
		if err := e.preflightWorkflowPluginDestination(link); err != nil {
			return err
		}
	}
	return nil
}

// PluginDirectoriesPresent checks the native entrypoints and required files
// for each materialized OpenCode plugin.
func PluginDirectoriesPresent(root string, names []string, workflowContext bool) bool {
	for _, n := range names {
		files := []string{"index.ts"}
		if n == "permission-observer" {
			files = append(files, "v2.ts")
		}
		if n == WorkflowPlugin && workflowContext {
			files = append(files, "tui.tsx", "rpc.ts", "v2.ts", "runtime.ts", "authorization.ts", "compat.ts")
		}
		if n == HUDPlugin {
			files = append(files, "v2.ts", "tui.tsx")
		}
		for _, file := range files {
			fi, err := os.Lstat(filepath.Join(root, n, file))
			if err != nil || !fi.Mode().IsRegular() {
				return false
			}
		}
	}
	return true
}

// WorkflowPlugin is the bundled OpenCode workflow context plugin: homonto's
// "homonto" plugin on OpenCode (ADR 0096).
const WorkflowPlugin = "homonto-workflow"

// HUDPlugin is the bundled OpenCode HUD plugin: homonto's "hud" plugin, a
// placeholder panel for now (ADR 0096).
const HUDPlugin = "homonto-hud"

// BindingPath names the generated config binding in the materialized catalog.
func (e WorkflowContext) BindingPath() string {
	return filepath.Join(e.PluginCatalogRoot, WorkflowPlugin, "binding.json")
}

// Binding renders the plugin's config identity and enabled capabilities.
func (e WorkflowContext) Binding() ([]byte, error) {
	if !filepath.IsAbs(e.ConfigPath) || filepath.Clean(e.ConfigPath) != e.ConfigPath || filepath.Dir(e.ConfigPath) != e.ProjectRoot {
		return nil, fmt.Errorf("workflow bridge: invalid selected config identity %q", e.ConfigPath)
	}
	coordinator := "homonto"
	for name, agent := range e.Cfg.Subagents {
		if catalogName, ok := config.SubagentCatalogName(agent.Source); ok && catalogName == "homonto" {
			coordinator = name
		}
	}
	githubEnabled := githubForOpenCode(e.Cfg)
	data, err := json.MarshalIndent(struct {
		Version       int    `json:"version"`
		ConfigPath    string `json:"configPath"`
		ConfigRoot    string `json:"configRoot"`
		Coordinator   string `json:"coordinator"`
		GithubEnabled bool   `json:"githubEnabled"`
	}{1, e.ConfigPath, e.ProjectRoot, coordinator, githubEnabled}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// BindingPresent checks the generated binding without following foreign links.
func (e WorkflowContext) BindingPresent(want []byte) bool {
	if len(want) == 0 {
		return true
	}
	path := e.BindingPath()
	if err := fsutil.RequireRealParents(e.StateDir, filepath.Dir(path)); err != nil {
		return false
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	data, err := os.ReadFile(path)
	return err == nil && bytes.Equal(data, want)
}

// LegacySource is the removed V1 bridge entry (ADR 0079). Its link stays
// in workflowPluginLinks, permanently disabled, so apply still removes a stale
// owned symlink; removal compares only the link target, so the file need not exist.
func (e WorkflowContext) LegacySource() string {
	return filepath.Join(e.PluginCatalogRoot, WorkflowPlugin, "plugin.ts")
}

// LegacyDestination is the retired V1 bridge link.
func (e WorkflowContext) LegacyDestination() string {
	return filepath.Join(e.ProjectRoot, ".opencode", "plugins", WorkflowPlugin+".ts")
}

// Destination is the V2 workflow context plugin directory link.
func (e WorkflowContext) Destination() string {
	return filepath.Join(e.ProjectRoot, ".opencode", "plugins", WorkflowPlugin+"-context")
}

// HUDDestination is the HUD plugin directory link.
func (e WorkflowContext) HUDDestination() string {
	return filepath.Join(e.ProjectRoot, ".opencode", "plugins", HUDPlugin)
}

type workflowPluginLink struct {
	source      string
	destination string
	enabled     bool
	directory   bool
	plugin      string // the bundled plugin a directory link must hold whole
}

func (e WorkflowContext) workflowPluginLinks() []workflowPluginLink {
	return []workflowPluginLink{
		{source: e.LegacySource(), destination: e.LegacyDestination(), enabled: false},
		{source: filepath.Join(e.PluginCatalogRoot, WorkflowPlugin, "v2.ts"), destination: e.Destination() + ".ts"},
		{source: filepath.Join(e.PluginCatalogRoot, WorkflowPlugin), destination: e.Destination(), enabled: e.Cfg.WorkflowContextEnabled(), directory: true, plugin: WorkflowPlugin},
		{source: filepath.Join(e.PluginCatalogRoot, HUDPlugin), destination: e.HUDDestination(), enabled: e.Cfg.HUDEnabled(config.HarnessOpenCode), directory: true, plugin: HUDPlugin},
	}
}

// Both endpoints move with the project (ADR 0026). Keep the exact relative
// spelling as the owned target; matching a foreign path's suffix is not proof.
func (link workflowPluginLink) target() (string, error) {
	return filepath.Rel(filepath.Dir(link.destination), link.source)
}

// Present reports whether the configured bridge state has
// converged. A foreign file deliberately remains "not present" so apply can
// name the conflict instead of treating an untrusted replacement as managed.
func (e WorkflowContext) Present() bool {
	for _, link := range e.workflowPluginLinks() {
		if !e.workflowPluginLinkPresent(link) {
			return false
		}
	}
	return true
}

func (e WorkflowContext) workflowPluginLinkPresent(link workflowPluginLink) bool {
	dst := link.destination
	if err := fsutil.RequireRealParents(e.ProjectRoot, filepath.Dir(dst)); err != nil {
		return false
	}
	if !link.enabled {
		_, err := os.Lstat(dst)
		return os.IsNotExist(err)
	}
	want, err := link.target()
	if err != nil {
		return false
	}
	target, err := os.Readlink(dst)
	return err == nil && target == want
}

// Ensure creates or removes only the exact symlink homonto owns.
// The source remains in the generated catalog even when disabled, so toggling
// the setting is reversible without a fetch or a copied plugin file.
func (e WorkflowContext) Ensure() error {
	links := e.workflowPluginLinks()
	for _, link := range links {
		if err := e.ensureWorkflowPluginLink(link, true); err != nil {
			return err
		}
	}
	for _, enabled := range []bool{false, true} {
		for _, link := range links {
			if link.enabled == enabled {
				if err := e.ensureWorkflowPluginLink(link, false); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (e WorkflowContext) preflightWorkflowPluginDestination(link workflowPluginLink) error {
	if err := fsutil.RequireRealParents(e.ProjectRoot, filepath.Dir(link.destination)); err != nil {
		return fmt.Errorf("workflow bridge: unsafe plugin directory: %w", err)
	}
	want, err := link.target()
	if err != nil {
		return fmt.Errorf("workflow bridge: relative plugin target: %w", err)
	}
	target, err := os.Readlink(link.destination)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("workflow bridge: %s exists and is not a homonto-managed symlink; not overwriting", link.destination)
	}
	if target != want && target != link.source {
		return fmt.Errorf("workflow bridge: %s points outside homonto's catalog; not replacing", link.destination)
	}
	return nil
}

func (e WorkflowContext) ensureWorkflowPluginLink(link workflowPluginLink, dryRun bool) error {
	dst := link.destination
	if err := fsutil.RequireRealParents(e.ProjectRoot, filepath.Dir(dst)); err != nil {
		return fmt.Errorf("workflow bridge: unsafe plugin directory: %w", err)
	}
	want, err := link.target()
	if err != nil {
		return fmt.Errorf("workflow bridge: relative plugin target: %w", err)
	}
	if !link.enabled {
		target, err := os.Readlink(dst)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("workflow bridge: %s exists and is not a homonto-managed symlink; not removing", dst)
		}
		if target != want && target != link.source {
			return fmt.Errorf("workflow bridge: %s points outside homonto's catalog; not removing", dst)
		}
		if dryRun {
			return nil
		}
		return os.Remove(dst)
	}
	if err := fsutil.RequireRealParents(e.ProjectRoot, filepath.Dir(link.source)); err != nil {
		return fmt.Errorf("workflow bridge: unsafe catalog source: %w", err)
	}
	info, err := os.Lstat(link.source)
	if err != nil {
		return fmt.Errorf("workflow bridge: catalog source missing: %w", err)
	}
	if (link.directory && !info.IsDir()) || (!link.directory && !info.Mode().IsRegular()) {
		return fmt.Errorf("workflow bridge: catalog source has wrong type: %s", link.source)
	}
	if link.directory && !PluginDirectoriesPresent(e.PluginCatalogRoot, []string{link.plugin}, true) {
		return fmt.Errorf("workflow bridge: catalog source incomplete: %s", link.source)
	}
	if target, err := os.Readlink(dst); err == nil {
		if target == want {
			return nil
		}
		if target != link.source {
			return fmt.Errorf("workflow bridge: %s points outside homonto's catalog; not replacing", dst)
		}
		if dryRun {
			return nil
		}
		// Migrate only the exact absolute target of this current project. A stale
		// pre-move absolute target has no recorded bridge provenance to authenticate.
		if err := os.Remove(dst); err != nil {
			return fmt.Errorf("workflow bridge: migrate absolute link: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("workflow bridge: %s exists and is not a homonto-managed symlink; not overwriting", dst)
	}
	if dryRun {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("workflow bridge: create plugin directory: %w", err)
	}
	if err := os.Symlink(want, dst); err != nil {
		return fmt.Errorf("workflow bridge: link plugin: %w", err)
	}
	return nil
}

func githubForOpenCode(c *config.Config) bool {
	if !c.WorkflowContextEnabled() {
		return false
	}
	for _, pkg := range c.Packages {
		if pkg.Source == "builtin:h" && slices.Contains(pkg.TargetsOrAll(), config.HarnessOpenCode) {
			return true
		}
	}
	return false
}
