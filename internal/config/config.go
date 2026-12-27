// Package config defines the homonto.toml schema and its load/migrate/validate
// pipeline. The schema types and their immediate accessors live in this file;
// decode+migrate+normalize+Load live in load.go, validation in validate.go, and
// framework expansion in expand.go. Splitting the formerly 1300-line god file
// keeps each concern under 350 lines without changing any behavior.
package config

import (
	"slices"
	"sort"
	"strings"

	"github.com/Novirmor/homonto/internal/state"
)

// Resource is the common shape of every declarable managed resource: a source
// string (builtin:|local:|remote:), an install scope, optional target-tool
// restriction, and an optional content digest (required for remote: sources).
// Embedded by MCP, Skill, Command, Subagent, Agent, and Framework so the
// loader's source/scope/target validation runs uniformly.
type Resource struct {
	Source  string   `toml:"source"`
	Scope   string   `toml:"scope"`
	Targets []string `toml:"targets"`
	// Repo optionally targets this resource at a declared repository instead
	// of the config repo (ADR 0024 stage 2): the skill/command installs its
	// link under that repo's .opencode/ tree. Requires scope = "project" and
	// a name declared under [repos]. Packages do not take repo (their
	// projection is config-repo only).
	Repo string `toml:"repo"`
	// Digest is the sha256 content pin required when Source is a remote: source.
	Digest string `toml:"digest"`
}

// TargetsOrAll returns the explicit targets, or OpenCode when none are set.
// Load fills omitted targets from the top-level harnesses list, so an empty
// list here means no harness set was declared.
func (r Resource) TargetsOrAll() []string {
	if len(r.Targets) == 0 {
		return []string{"opencode"}
	}
	return r.Targets
}

// NamedResource pairs a Resource with the name it was declared under, plus
// projection-mode metadata that only applies to subagents. The engine and
// adapters iterate []NamedResource so each entry carries its declarative key.
type NamedResource struct {
	Name     string
	Resource Resource
	// Repo names the declared repository this entry targets ("" = the config
	// repo). Populated by the entry methods from the declared repo field so
	// the engine can fan out per-repo adapters (ADR 0024 stage 2).
	Repo string
	// Mode is the subagent projection mode ("link"|"copy"); empty means link and
	// is the only value skills/commands ever carry. It lets the adapters route a
	// copy-mode subagent to the content-file path instead of the symlink path.
	Mode string
	// Origins records why this resource exists (ADR 0025): the direct
	// declaration when it came from a [<kind>s.<name>] table, or the
	// framework(s) whose expansion produced it. Empty means the entry predates
	// provenance tracking — unknown, never guessed.
	Origins []ResourceOrigin
}

// ResourceOrigin is one declaration path that put a resource into the
// effective set. It aliases state.Origin so engine enrichment needs no
// conversion between the config view and the recorded view.
type ResourceOrigin = state.Origin

// Subagent is a declarative agent projected by `apply` (distinct from the shared
// Resource so it can carry lifecycle fields the reconciliation adds without
// affecting skills/commands). `mode` selects link (symlink, today's behavior) or
// copy (an editable, versioned, mergeable install — landing incrementally);
// `version` is informational until pinning is wired.
type Subagent struct {
	Source  string   `toml:"source"`
	Scope   string   `toml:"scope"`
	Targets []string `toml:"targets"`
	// Repo optionally targets this subagent at a declared repository instead
	// of the config repo (ADR 0024 stage 2). Requires scope = "project"
	// (the default) and a name declared under [repos].
	Repo    string `toml:"repo"`
	Mode    string `toml:"mode"`
	Version string `toml:"version"`
	// Digest is the sha256 content pin ("sha256:<hex>") required when Source is a
	// remote: source and unused otherwise.
	Digest string `toml:"digest"`
	// Claude and OpenCode are the per-harness overrides for THIS subagent,
	// declared as [subagents.<name>.claude] and [subagents.<name>.opencode].
	// An OpenCode-targeted builtin agent must set a non-empty model; a Claude
	// Code agent without one inherits the session's model (ADR 0095).
	// Claude Code uses effort; OpenCode uses variant.
	Claude      ModelRoute `toml:"claude"`
	OpenCode    ModelRoute `toml:"opencode"`
	Antigravity ModelRoute `toml:"antigravity"`
	Generic     ModelRoute `toml:"generic"`
	// Reserved for the [subagents.engine.*] role configuration namespace.
	Explorer    *EngineRole  `toml:"explorer"`
	Implementer *EngineRole  `toml:"implementer"`
	Reviewer    *EngineRole  `toml:"reviewer"`
	Skeptic     *EngineRole  `toml:"skeptic"`
	No          *EngineRoles `toml:"no"`
	To          *EngineRoles `toml:"to"`
	Onto        *EngineRoles `toml:"onto"`
}

// EngineRole contains harness-specific role tuning, separate from individual agents.
type EngineRole struct {
	OpenCode    EngineModelRoute `toml:"opencode"`
	Claude      EngineModelRoute `toml:"claude"`
	Antigravity EngineModelRoute `toml:"antigravity"`
	Generic     EngineModelRoute `toml:"generic"`
}

type EngineModelRoute struct {
	Model   string `toml:"model"`
	Variant string `toml:"variant"`
	Effort  string `toml:"effort"`
}

type EngineRoles struct {
	Explorer    *EngineRole `toml:"explorer"`
	Implementer *EngineRole `toml:"implementer"`
	Reviewer    *EngineRole `toml:"reviewer"`
	Skeptic     *EngineRole `toml:"skeptic"`
}

func (r EngineRoles) role(name string) *EngineRole {
	switch name {
	case "explorer":
		return r.Explorer
	case "implementer":
		return r.Implementer
	case "reviewer":
		return r.Reviewer
	case "skeptic":
		return r.Skeptic
	}
	return nil
}

func (r *EngineRole) route(tool string) ModelRoute {
	if r == nil {
		return ModelRoute{}
	}
	var m EngineModelRoute
	switch tool {
	case HarnessOpenCode:
		m = r.OpenCode
	case HarnessClaude:
		m = r.Claude
	case HarnessAntigravity:
		m = r.Antigravity
	case HarnessGeneric:
		m = r.Generic
	}
	return ModelRoute{Model: strings.TrimSpace(m.Model), Variant: strings.TrimSpace(m.Variant), Effort: strings.TrimSpace(m.Effort)}
}

func mergeRoleRoute(base, override ModelRoute) ModelRoute {
	if override.Model != "" {
		base.Model = override.Model
	}
	if override.Variant != "" {
		base.Variant = override.Variant
	}
	if override.Effort != "" {
		base.Effort = override.Effort
	}
	if override.Steps != nil {
		base.Steps = override.Steps
	}
	if len(override.BashAllowAdd) > 0 {
		base.BashAllowAdd = override.BashAllowAdd
	}
	return base
}

// ModelOverrideFor returns this subagent's override for tool.
func (s Subagent) ModelOverrideFor(tool string) ModelRoute {
	switch tool {
	case HarnessOpenCode:
		return s.OpenCode
	case HarnessClaude:
		return s.Claude
	case HarnessAntigravity:
		return s.Antigravity
	case HarnessGeneric:
		return s.Generic
	}
	return ModelRoute{}
}

// IsTuneOnly reports whether this entry only tunes an agent's models rather than
// declaring one: no source, but at least one per-tool model block.
//
// It exists because a framework's subagents may not be re-declared explicitly
// (that collision is an error), which would otherwise leave no way at all to
// retune the model of an agent you installed via [engines.*] — the main
// reason to reach for an override. So
//
//	[subagents.onto-skeptic.opencode]
//	effort = "max"
//
// with no source is read as "tune onto-skeptic", not "declare it": it projects
// nothing, and never collides with the framework that owns the agent.
func (s Subagent) IsTuneOnly() bool {
	return strings.TrimSpace(s.Source) == "" && s.hasModelOverride()
}

func (s Subagent) hasModelOverride() bool {
	return s.OpenCode.IsSet() || s.Claude.IsSet() || s.Antigravity.IsSet() || s.Generic.IsSet()
}

// IsSet reports whether any override field is present — the "this block
// tunes an agent" signal for source-less subagent entries.
func (r ModelRoute) IsSet() bool {
	return r.Model != "" || r.Effort != "" || r.Variant != "" || r.Steps != nil || len(r.BashAllowAdd) > 0
}

// Equal compares two routes field-by-field (slice-safe).
func (r ModelRoute) Equal(o ModelRoute) bool {
	if (r.Steps == nil) != (o.Steps == nil) || (r.Steps != nil && *r.Steps != *o.Steps) {
		return false
	}
	if r.Model != o.Model || r.Effort != o.Effort || r.Variant != o.Variant || len(r.BashAllowAdd) != len(o.BashAllowAdd) {
		return false
	}
	for i := range r.BashAllowAdd {
		if r.BashAllowAdd[i] != o.BashAllowAdd[i] {
			return false
		}
	}
	return true
}

// SubagentCatalogName returns the builtin catalog name a source resolves to.
// Only builtin: sources have one — local:/remote: content is not catalog-keyed.
func SubagentCatalogName(source string) (string, bool) {
	return strings.CutPrefix(source, "builtin:")
}

// TargetsOrAll returns the explicit targets, or OpenCode when none are set.
// Load fills omitted targets from the top-level harnesses list, so an empty
// list here means no harness set was declared.
func (s Subagent) TargetsOrAll() []string {
	if len(s.Targets) == 0 {
		return []string{"opencode"}
	}
	return s.Targets
}

// ScopeOrDefault returns the scope, defaulting to project when unset.
func (s Subagent) ScopeOrDefault() string {
	if s.Scope == "" {
		return "project"
	}
	return s.Scope
}

// ModeOrDefault returns the projection mode, defaulting to link (symlink).
func (s Subagent) ModeOrDefault() string {
	if s.Mode == "" {
		return "link"
	}
	return s.Mode
}

// asResource extracts the shared resource fields for link projection.
func (s Subagent) asResource() Resource {
	return Resource{Source: s.Source, Scope: s.ScopeOrDefault(), Targets: s.Targets, Digest: s.Digest}
}

// Agent is the [agents] input folded into [subagents] at load.
type Agent struct {
	Source  string   `toml:"source"`  // builtin:<name> | local:<name>
	Version string   `toml:"version"` // optional; empty = unpinned
	Targets []string `toml:"targets"`
	Mode    string   `toml:"mode"` // optional; copy | link (empty = link)
}

// TargetsOrAll returns the configured targets, defaulting to OpenCode.
func (a Agent) TargetsOrAll() []string {
	if len(a.Targets) == 0 {
		return []string{"opencode"}
	}
	return a.Targets
}

// ModeOrDefault returns the lifecycle mode, defaulting to link when unset.
func (a Agent) ModeOrDefault() string {
	if a.Mode == "" {
		return "link"
	}
	return a.Mode
}

// ModelRoute is one harness's [subagents.<name>.<tool>] block.
type ModelRoute struct {
	Model   string `toml:"model"`
	Effort  string `toml:"effort"`
	Variant string `toml:"variant"`
	Steps   *int   `toml:"steps"` // optional positive host iteration budget
	// BashAllowAdd appends exact commands to a framework agent's base
	// bash_allow list (ADR 0029): the reviewed output of permission
	// suggestions. Only legal on tune-only entries; pattern
	// syntax and secrets are rejected at load.
	BashAllowAdd []string `toml:"bash_allow_add"`
}

// Plugin is one declared plugin. Source is homonto's own plugin name or, on
// OpenCode, the npm package / local plugin directory placed in `plugins`.
type Plugin struct {
	Source  string         `toml:"source"`
	Enabled *bool          `toml:"enabled"` // nil == true (default enabled)
	Config  map[string]any `toml:"config"`  // non-sensitive per-plugin options
}

// IsEnabled reports whether the plugin is enabled (default true when omitted).
func (p Plugin) IsEnabled() bool { return p.Enabled == nil || *p.Enabled }

// Plugins groups per-tool plugin declarations. Both accept homonto's own
// plugins, "homonto" and "hud" (ADR 0096); OpenCode also takes the user's
// npm plugins and permission-observer, while other Claude Code plugins stay
// the user's own.
type Plugins struct {
	Claude      map[string]Plugin `toml:"claude"`
	OpenCode    map[string]Plugin `toml:"opencode"`
	Antigravity map[string]Plugin `toml:"antigravity"`
	Generic     map[string]Plugin `toml:"generic"`
}

// Settings groups per-tool arbitrary managed settings keys. Values are
// projected through the structured-document contract into the tool's native
// settings file: [settings.opencode] into opencode.jsonc,
// [settings.claude] into ~/.claude/settings.json (ADR 0095), and
// [settings.antigravity] into ~/.gemini/config/config.json.
type Settings struct {
	Claude      map[string]any `toml:"claude"`
	OpenCode    map[string]any `toml:"opencode"`
	Antigravity map[string]any `toml:"antigravity"`
	Generic     map[string]any `toml:"generic"`
}

type TUI struct {
	OpenCode map[string]any `toml:"opencode"`
}

// Integrations controls opt-out runtime integrations that accompany a
// framework. Nil preserves the framework's documented defaults.
type Integrations struct {
	OpenCode OpenCodeIntegrations `toml:"opencode"`
}

// OpenCodeIntegrations controls project-local OpenCode runtime integrations.
// The V2 workflow context is the default for builtin workflow frameworks.
type OpenCodeIntegrations struct {
	// WorkflowBridge is a detector for the removed V1 bridge (ADR 0079): true
	// fails at load; false is a no-op left over from the old opt-out advice.
	WorkflowBridge  *bool `toml:"workflow_bridge"`
	WorkflowContext *bool `toml:"workflow_context"`
}

// Marketplace lets the strict decoder identify unsupported marketplace
// declarations and report the name. Claude Code manages its own marketplaces.
type Marketplace struct {
	Source     string `toml:"source"`      // github | url | git-subdir | directory
	Repo       string `toml:"repo"`        // github
	URL        string `toml:"url"`         // url, git-subdir
	Path       string `toml:"path"`        // git-subdir, directory
	AutoUpdate *bool  `toml:"auto_update"` // optional
}

// Marketplaces detects [marketplaces.claude] declarations.
type Marketplaces struct {
	Claude map[string]Marketplace `toml:"claude"`
}

// CurrentConfigSchemaVersion is the homonto.toml schema version this binary
// supports. A config declaring a higher version is rejected fail-closed at load.
const CurrentConfigSchemaVersion = 2

// Config is the tool-agnostic desired state parsed from homonto.toml.
type Config struct {
	Integration map[string]IntegrationCheck `toml:"integration"`
	// SchemaVersion is the homonto.toml format version. Absent/0 means a legacy
	// (pre-versioning) config and retains implicit-repository semantics; a value
	// greater than CurrentConfigSchemaVersion is rejected fail-closed at load so
	// an older binary never silently mis-applies a newer config.
	SchemaVersion int `toml:"schema_version,omitempty"`
	// Harnesses names the harnesses a declaration without its own targets
	// projects to. Absent means OpenCode alone, so existing configs are
	// unchanged (ADR 0095).
	Harnesses []string  `toml:"harnesses"`
	Workflow  Workflow  `toml:"workflow"`
	Worktrees Worktrees `toml:"worktrees"`
	// MCPs captures a removed [mcps.*] table so Load can reject it by name:
	// MCP servers are bring-your-own (ADR 0085).
	MCPs map[string]any `toml:"mcps"`
	// Workflows provide user-facing coordination. Engines provide the work model
	// and, when applicable, a companion binary. They are declared separately so
	// a workflow such as h can be installed without an engine.
	Workflows map[string]Resource `toml:"workflows"`
	Engines   map[string]Resource `toml:"engines"`
	Experts   map[string]Expert   `toml:"experts"`
	// Packages is the normalized union of workflows, engines and managed experts. It is kept
	// internal to the config API while the projection pipeline is generalized;
	// it is never decoded from a [frameworks] TOML table.
	Packages            map[string]Resource    `toml:"-"`
	Skills              map[string]Resource    `toml:"skills"`
	Commands            map[string]Resource    `toml:"commands"`
	Subagents           map[string]Subagent    `toml:"subagents"`
	EngineRoleDefaults  EngineRoles            `toml:"-"`
	EngineRoleOverrides map[string]EngineRoles `toml:"-"`
	// Repos maps code repository names to paths relative to this config file.
	// Schema 0/1 implicitly includes the config repo and forbids listing it;
	// schema 2 uses only explicit declarations and permits path ".".
	Repos map[string]string `toml:"repos"`
	// Models captures any legacy [models.<tool>.<tier>] block so Load can
	// detect and reject it. The field must be exported for pelletier/go-toml/v2
	// to populate it; the private type is not an access restriction, since
	// callers can read its exported fields.
	Models modelsTable `toml:"models"`
	// Tooling captures the raw [tooling] table (shell-proxy and
	// code-intelligence provider selection). It is a raw map so an unknown key
	// survives decode and can be rejected by name; read it through
	// ResolvedTooling, which applies the "none" defaults.
	Tooling toolingTable `toml:"tooling"`
	// Tmp captures the raw [tmp] table (the declared workspace scratch
	// directory, ADR 0048). A POINTER so a bare [tmp] (enabled, defaults)
	// is distinguishable from an absent table; read it through ResolvedTmp,
	// which applies the default dir.
	Tmp          *tmpTable        `toml:"tmp"`
	Plugins      Plugins          `toml:"plugins"`
	Settings     Settings         `toml:"settings"`
	TUI          TUI              `toml:"tui"`
	Integrations Integrations     `toml:"integrations"`
	Marketplaces Marketplaces     `toml:"marketplaces"`
	Agents       map[string]Agent `toml:"agents"`

	// baseDir is the absolute directory of the homonto.toml this config was
	// loaded from. It resolves a package source="local:<path>" root
	// root relative to the config file, so local paths need not be threaded
	// through the Expanded* method signatures. Empty for a config not built via
	// Load (e.g. decode in tests): local frameworks then resolve relative to cwd.
	baseDir string

	// genericProfile is the validated external preset, before inline overrides.
	genericProfile *GenericLayout

	// remoteFrameworkDirs maps a package source="remote:<url>" name to the
	// verified cache dir the engine resolved through the remote trust pipeline
	// (fetch → verify → digest-pin → revocation). The engine injects it via
	// SetRemoteFrameworkDirs after resolution so PackageCatalog overlays a
	// remote framework root exactly like a local:<path> one. Nil for a config with
	// no remote frameworks (or before resolution): the builtin path is unchanged.
	remoteFrameworkDirs map[string]string

	// repoDirs holds each [repos] entry resolved to its absolute directory,
	// populated by Load's filesystem validation. Nil for a config with no
	// repos (or one not built via Load): RepoDirs then reports none.
	repoDirs map[string]string
}

func (c *Config) WorkflowContextEnabled() bool {
	if p, ok := c.OwnPlugin(HarnessOpenCode, PluginHomonto); ok {
		return p.IsEnabled()
	}
	if c.Integrations.OpenCode.WorkflowContext != nil {
		return *c.Integrations.OpenCode.WorkflowContext
	}
	for _, framework := range c.Packages {
		switch framework.Source {
		case "builtin:onto", "builtin:to", "builtin:h":
			if slices.Contains(framework.TargetsOrAll(), HarnessOpenCode) {
				return true
			}
		}
	}
	return false
}

// Workflow configures the shared home for onto or to artifacts.
// The frameworks share this root; their records stay in disjoint subtrees
// (changes/ vs tasks/, ADR 0042).
type Workflow struct {
	Root                 string               `toml:"root"`
	Git                  string               `toml:"git"`
	FinalSkeptic         *string              `toml:"final_skeptic"`
	FinalSkepticByEngine FinalSkepticByEngine `toml:"final_skeptic_by_engine"`
}

// FinalSkepticByEngine contains optional overrides for the shared policy.
type FinalSkepticByEngine struct {
	To   *string `toml:"to"`
	Onto *string `toml:"onto"`
	No   *string `toml:"no"`
}

// FinalSkepticOrDefault resolves the policy for to.
func (w Workflow) FinalSkepticOrDefault() string {
	return w.FinalSkepticFor("to")
}

// FinalSkepticFor resolves an engine override, shared policy, then default.
func (w Workflow) FinalSkepticFor(engine string) string {
	var override *string
	switch engine {
	case "to":
		override = w.FinalSkepticByEngine.To
	case "onto":
		override = w.FinalSkepticByEngine.Onto
	case "no":
		override = w.FinalSkepticByEngine.No
	}
	if override != nil {
		return *override
	}
	if w.FinalSkeptic != nil {
		return *w.FinalSkeptic
	}
	switch engine {
	case "no":
		return "off"
	case "onto":
		return "two"
	}
	return "one"
}

// roleFallback keeps role-specific tuning while inheriting a related role's
// model and variant (or effort) when no model was selected.
func roleFallback(role, parent ModelRoute) ModelRoute {
	if role.Model == "" {
		role.Model = parent.Model
		if role.Variant == "" {
			role.Variant = parent.Variant
		}
		// Claude Code's counterpart of variant; always empty on OpenCode.
		if role.Effort == "" {
			role.Effort = parent.Effort
		}
	}
	return role
}

// SubagentOverridesFor returns catalog-keyed ModelRoutes for tool, applying
// the same shared defaults and fallback policy for all engine roles.
func (c *Config) SubagentOverridesFor(tool string, installed map[string]bool) map[string]ModelRoute {
	m := map[string]ModelRoute{}
	for key, sa := range c.Subagents {
		r := sa.ModelOverrideFor(tool)
		if !r.IsSet() {
			continue
		}
		// Resolve to the CATALOG name, which is what materialization renders
		// per file. A declared entry carries it in its builtin: source; a
		// tune-only entry names it directly (it retunes a framework's agent,
		// whose config key IS its catalog name).
		name := key
		if !sa.IsTuneOnly() {
			cat, ok := SubagentCatalogName(sa.Source)
			if !ok {
				continue // local:/remote: content is not catalog-keyed
			}
			name = cat
		}
		m[name] = r
	}
	for _, engine := range []string{"no", "to", "onto"} {
		for _, role := range []string{"explorer", "implementer", "reviewer", "skeptic"} {
			name := engine + "-" + role
			r := mergeRoleRoute(c.EngineRoleDefaults.role(role).route(tool), c.EngineRoleOverrides[engine].role(role).route(tool))
			r = mergeRoleRoute(r, m[name])
			if r.IsSet() {
				m[name] = r
			}
		}
	}
	for _, engine := range []string{"no", "to", "onto"} {
		for role, parentRole := range map[string]string{"explorer": "implementer", "skeptic": "reviewer"} {
			name := engine + "-" + role
			if !installed[name] {
				continue
			}
			parent := m[engine+"-"+parentRole]
			if route := roleFallback(m[name], parent); route.IsSet() {
				m[name] = route
			}
		}
	}
	for _, engine := range []string{"no", "to", "onto"} {
		for _, role := range []string{"explorer", "implementer", "reviewer", "skeptic"} {
			name := engine + "-" + role
			if !installed[name] {
				// Preserve explicit routes for standalone agents, but do not synthesize defaults.
				delete(m, name)
			}
		}
	}
	return m
}

// Worktrees declares a dedicated allocation parent, independent of records.
// An empty Dir does not authorize worktree allocation.
type Worktrees struct {
	Dir string `toml:"dir"`
}

func (w Workflow) GitOrDefault() string {
	if w.Git == "" {
		return "existing"
	}
	return w.Git
}

// RootOrDefault returns the configured root (default docs). Schema 2 may use an
// external path; workspace.Load resolves the filesystem location.
func (w Workflow) RootOrDefault() string {
	if w.Root == "" {
		return "docs"
	}
	return w.Root
}

// RepoDirs returns each declared [repos] entry resolved to its absolute
// directory, keyed by repo name. Empty for a config with no repos.
func (c *Config) RepoDirs() map[string]string {
	if c.repoDirs == nil {
		return map[string]string{}
	}
	return c.repoDirs
}

// SetRemoteFrameworkDirs injects the verified cache dirs the engine resolved for
// this config's remote frameworks (name → cache dir). PackageCatalog then
// overlays each as a framework root keyed by its config name, so both expansion
// (Plan) and catalog materialization (apply) see the remote framework's
// resources projected as builtin:<name>, identical to a local framework.
func (c *Config) SetRemoteFrameworkDirs(dirs map[string]string) {
	c.remoteFrameworkDirs = dirs
}

// SkillEntriesForTool returns the declared skills whose targets include tool
// (or all tools when targets is unset), as NamedResources sorted by name.
func (c *Config) SkillEntriesForTool(tool string) []NamedResource {
	return entriesForTool(c.Skills, tool)
}

// CommandEntriesForTool returns the declared commands whose targets include
// tool (or all tools when targets is unset), as NamedResources sorted by name.
func (c *Config) CommandEntriesForTool(tool string) []NamedResource {
	return entriesForTool(c.Commands, tool)
}

// SubagentEntriesForTool returns the declared subagents whose targets include
// tool (or all tools when targets is unset), as NamedResources sorted by name.
// Tune-only entries (no agent of their own) are excluded: they retune a
// framework-owned subagent, not project one.
func (c *Config) SubagentEntriesForTool(tool string) []NamedResource {
	var out []NamedResource
	for name, s := range c.Subagents {
		// A tune-only entry declares no agent — it retunes one a framework owns,
		// so it must not project, and must not count as an explicit declaration
		// that collides with that framework.
		if s.IsTuneOnly() {
			continue
		}
		if slices.Contains(s.TargetsOrAll(), tool) {
			src := s.asResource()
			out = append(out, NamedResource{
				Name: name, Resource: src, Repo: s.Repo, Mode: s.ModeOrDefault(),
				Origins: []ResourceOrigin{{
					Kind:   "direct",
					Source: src.Source,
					Scope:  src.Scope,
					Repo:   s.Repo,
				}},
			})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// modelsTable is the post-removal detector shape for legacy [models.<tool>.<tier>]
// blocks. Load rejects any non-empty value naming the offending key, so a
// config edited for the old tier system gets a clear error instead of silently
// dropping its model declarations.
type modelsTable struct {
	Claude   map[string]ModelRoute `toml:"claude"`
	OpenCode map[string]ModelRoute `toml:"opencode"`
}
