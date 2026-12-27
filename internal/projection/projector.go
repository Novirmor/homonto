package projection

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Novirmor/homonto/internal/adapter"
	"github.com/Novirmor/homonto/internal/adapter/registry"
	"github.com/Novirmor/homonto/internal/agentfm"
	"github.com/Novirmor/homonto/internal/config"
	"github.com/Novirmor/homonto/internal/secret"
	"github.com/Novirmor/homonto/internal/state"
	"github.com/Novirmor/homonto/internal/workspace"
)

// sortedRepoNames returns the declared repo names in deterministic order, so
// adapter fan-out order — and plan output — is stable.
func sortedRepoNames(repos map[string]string) []string {
	names := make([]string, 0, len(repos))
	for name := range repos {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Projector wires config, adapters, secret resolver, and state for plan/apply.
type Projector struct {
	Cfg                 *config.Config
	Adapters            []adapter.Adapter
	State               *state.State
	StateDir            string
	ContentDir          string
	CatalogRoot         string // materialized builtin catalog root (<stateDir>/catalog/skills)
	CommandCatalogRoot  string // materialized builtin command root (<stateDir>/catalog/commands)
	SubagentCatalogRoot string // materialized builtin subagent root (<stateDir>/catalog/subagents)
	PluginCatalogRoot   string // materialized bundled plugin root (<stateDir>/catalog/plugins)
	RemoteRoot          string // materialized remote content root (<stateDir>/remote)
	RemoteCacheRoot     string // content-addressed remote cache (<stateDir>/cache/remote)
	Home                string
	ConfigPath          string           // exact absolute selected config filename, for every schema
	ProjectRoot         string           // directory of homonto.toml; skill-scope project root
	WorkspaceLayout     workspace.Layout // resolved schema-2 layout, including the exact config filename
	Resolver            *secret.Resolver
	// RepoTargets pairs each declared [repos] repository with its own adapter
	// and state partition (ADR 0024 stage 2): the adapter projects that repo's
	// repo-tagged project-scoped resources into the repo's .opencode/ tree,
	// recording state in <stateDir>/state.<name>.json so pruning, adoption,
	// and drift never cross repositories. Empty for single-repo configs.
	RepoTargets []RepoTarget
	// HomontoVersion is the running binary version, set by the CLI. When set, Plan
	// enforces each declared framework's [compat].homonto range fail-closed; empty
	// (tests/unstamped) skips the check.
	HomontoVersion string
	// Warnings collects non-fatal per-adapter failures from the last Plan (e.g.
	// an unparseable tool file); other tools still proceed.
	Warnings []string
}

// RepoTarget is one declared repository's projection pair.
type RepoTarget struct {
	Name    string          // the [repos] key
	Dir     string          // resolved absolute repository directory
	Adapter adapter.Adapter // opencode adapter in repo mode (Name() = "opencode@<name>")
	State   *state.State    // partition at <stateDir>/state.<name>.json
}

// Build loads config and wires both adapters. home is $HOME; contentDir is the
// local provider root; state lives in <repo>/.homonto next to the config. The
// context bounds the in-Build remote-framework resolution (fetch/verify can
// touch the network) and is propagated to every Resolver.Resolve call.
func Build(ctx context.Context, configPath, home, contentDir string) (*Projector, error) {
	configPath, err := filepath.Abs(configPath)
	if err != nil {
		return nil, err
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		return nil, err
	}
	var layout workspace.Layout
	if cfg.SchemaVersion >= 2 {
		layout, err = workspace.Load(configPath)
		if err != nil {
			return nil, err
		}
		if err := registry.HarnessContext(adapter.ProjectionContext{Cfg: cfg, WorkspaceLayout: layout}).ValidateWorkspace(); err != nil {
			return nil, err
		}
	}
	// A relative content dir is relative to the config file, not the shell
	// working directory — symlink targets must stay valid from anywhere.
	if !filepath.IsAbs(contentDir) {
		base, err := filepath.Abs(filepath.Dir(configPath))
		if err != nil {
			return nil, err
		}
		contentDir = filepath.Join(base, contentDir)
	}
	// The project root anchors project-scope skill installs — the same directory
	// that already anchors homonto/ and .homonto/ (the config file's directory).
	projectRoot, err := filepath.Abs(filepath.Dir(configPath))
	if err != nil {
		return nil, err
	}
	// Anchor state (and the materialized catalog under it) on the absolute
	// projectRoot, not filepath.Dir(configPath): with the default relative
	// --config, the latter is "." and every catalog-skill symlink target would
	// be stored as ".homonto/catalog/skills/<name>" — relative to the *link's*
	// directory (e.g. .opencode/skills/), which dangles. contentDir is
	// absolutized above for the same reason; stateDir must match.
	stateDir := filepath.Join(projectRoot, ".homonto")
	catalogDir := filepath.Join(stateDir, "catalog", "skills")
	commandCatalogDir := filepath.Join(stateDir, "catalog", "commands")
	subagentCatalogDir := filepath.Join(stateDir, "catalog", "subagents")
	pluginCatalogDir := filepath.Join(stateDir, "catalog", "plugins")
	remoteRoot := filepath.Join(stateDir, "remote")
	remoteSubagentDir := filepath.Join(remoteRoot, "subagents")
	remoteCacheRoot := filepath.Join(stateDir, "cache", "remote")
	st, err := state.Load(stateDir)
	if err != nil {
		return nil, err
	}
	adapters := registry.Builtins()
	deps := registry.Deps{
		Home:               home,
		ContentDir:         contentDir,
		ProjectRoot:        projectRoot,
		CatalogDir:         catalogDir,
		CommandCatalogDir:  commandCatalogDir,
		SubagentCatalogDir: subagentCatalogDir,
		PluginCatalogDir:   pluginCatalogDir,
		RemoteSubagentDir:  remoteSubagentDir,
		ConfigPath:         configPath,
	}
	e := &Projector{
		Cfg:                 cfg,
		Adapters:            adapters.BuildActive(deps, activeHarness(cfg, st)),
		State:               st,
		StateDir:            stateDir,
		ContentDir:          contentDir,
		CatalogRoot:         catalogDir,
		CommandCatalogRoot:  commandCatalogDir,
		SubagentCatalogRoot: subagentCatalogDir,
		PluginCatalogRoot:   pluginCatalogDir,
		RemoteRoot:          remoteRoot,
		RemoteCacheRoot:     remoteCacheRoot,
		Home:                home,
		ConfigPath:          configPath,
		ProjectRoot:         projectRoot,
		WorkspaceLayout:     layout,
		Resolver:            secret.NewResolver(),
	}
	// Resolve any [engines.X] source="remote:<url>" through the trust pipeline
	// now that the cache/lock/revocation paths are known, and inject the verified
	// cache dirs so BOTH Plan (framework expansion) and materializeCatalog (which
	// builds via Cfg.PackageCatalog()) overlay the remote framework roots. A
	// config with no remote frameworks resolves nothing (no network); a bad,
	// mismatched, or revoked digest fails closed here and aborts Build.
	dirs, err := e.resolveRemoteFrameworks(ctx)
	if err != nil {
		return nil, err
	}
	if len(dirs) > 0 {
		cfg.SetRemoteFrameworkDirs(dirs)
	}
	if err := cfg.ValidateExpertInstallation(); err != nil {
		return nil, err
	}
	// Fan out one adapter+state pair per declared repository (ADR 0024 stage
	// 2). Each shares the config repo's materialized catalog roots (links
	// point here, absolute) but projects into its own root with its own state
	// partition. Sorted names keep adapter order — and plan output —
	// deterministic.
	for _, name := range sortedRepoNames(cfg.Repos) {
		st, err := state.LoadNamed(stateDir, name)
		if err != nil {
			return nil, fmt.Errorf("repo %s: %w", name, err)
		}
		repoDeps := deps
		repoDeps.ProjectRoot = cfg.RepoDirs()[name]
		repoDeps.Repo = name
		active := activeHarness(cfg, st)
		for _, id := range adapters.IDs() {
			if !active(id) {
				continue
			}
			a, err := adapters.BuildOne(id, repoDeps)
			if err != nil {
				return nil, err
			}
			e.RepoTargets = append(e.RepoTargets, RepoTarget{Name: name, Dir: cfg.RepoDirs()[name], Adapter: a, State: st})
		}
	}
	return e, nil
}

// activeHarness reports the harnesses a projection reads and writes: those the
// config targets, plus any whose recorded state still needs pruning.
func activeHarness(cfg *config.Config, st *state.State) func(string) bool {
	return func(id string) bool {
		return cfg.TargetsHarness(id) || len(st.Keys(id)) > 0
	}
}

// CatalogDir returns the materialized builtin catalog root.
func (e *Projector) CatalogDir() string { return e.CatalogRoot }

// CommandDir returns the materialized builtin command root.
func (e *Projector) CommandDir() string { return e.CommandCatalogRoot }

// SubagentDir returns the materialized builtin subagent root.
func (e *Projector) SubagentDir() string { return e.SubagentCatalogRoot }

// Plan skips unavailable native integrations with a warning. Generic hosts
// need no CLI at plan time: an error means the requested projection itself
// cannot be reconciled safely, so abort before offering a partial plan.
func (e *Projector) Plan() ([]adapter.ChangeSet, error) {
	if err := e.checkFrameworkCompat(); err != nil {
		return nil, err
	}
	e.Warnings = nil
	var sets []adapter.ChangeSet
	plan := func(a adapter.Adapter, st *state.State) error {
		cs, err := a.Plan(e.Cfg, st)
		if err != nil {
			if tool, _, _ := strings.Cut(a.Name(), "@"); tool == config.HarnessGeneric {
				return fmt.Errorf("%s plan: %w", a.Name(), err)
			}
			e.Warnings = append(e.Warnings, fmt.Sprintf("%s skipped: %v", a.Name(), err))
			return nil
		}
		sets = append(sets, cs)
		return nil
	}
	for _, a := range e.Adapters {
		if err := plan(a, e.State); err != nil {
			return nil, err
		}
	}
	for _, t := range e.RepoTargets {
		if err := plan(t.Adapter, t.State); err != nil {
			return nil, err
		}
	}
	return sets, nil
}

// Apply is two-phase: resolve every non-noop change's secrets first (abort
// before any write on error), then apply each adapter, saving state after each
// successful adapter so a later failure never loses an earlier one's record.
// The context bounds remote-source fetches during materializeRemotes so the
// caller (typically a cobra command) can interrupt a hung network operation.
func (e *Projector) Apply(ctx context.Context, sets []adapter.ChangeSet) error {
	// Fail closed on a malformed plan before any side effect: an unknown tool
	// (otherwise silently skipped below) or an operation with an undefined action
	// (otherwise a silent no-op) must abort — never quietly drop a change to a
	// user's config files.
	knownTools := make(map[string]bool, len(e.Adapters)+len(e.RepoTargets))
	for _, a := range e.Adapters {
		knownTools[a.Name()] = true
	}
	for _, t := range e.RepoTargets {
		knownTools[t.Adapter.Name()] = true
	}
	for _, cs := range sets {
		if err := cs.Validate(knownTools); err != nil {
			return err
		}
	}
	// Remote materialization can write the shared state root even without
	// declared remotes. Reject redirected catalog/control parents before it runs.
	if err := e.preflightCatalogRoots(); err != nil {
		return err
	}
	if err := e.runtime().Preflight(); err != nil {
		return err
	}
	for _, cs := range sets {
		for _, c := range cs.Changes {
			// Deletes carry no New value; nothing to resolve. Adopt is non-secret
			// by construction (Plan only emits it for a value without a ${...} ref),
			// so it too has nothing to resolve — the adapter's Apply records its
			// state hash directly from the already-matching on-disk value.
			if c.Action == "noop" || c.Action == "delete" || c.Action == "adopt" {
				continue
			}
			if _, err := e.Resolver.Resolve(c.New); err != nil {
				return err
			}
		}
	}
	// Resolve, verify, and materialize remote sources before any adapter links
	// them. This fetches → validates → pin-matches → caches, aborting the whole
	// apply before any adapter write if any remote resource fails closed.
	if err := e.materializeRemotes(ctx); err != nil {
		return err
	}
	// Materialize builtin skills before any adapter links them, so no symlink is
	// created ahead of its target.
	if err := e.materializeCatalog(); err != nil {
		return err
	}
	// The declared [tmp] directory is workspace surface, not catalog content:
	// create it and keep it gitignored even when nothing builtin is declared
	// (ADR 0048). Unconditional on config, independent of the materialize gate.
	if err := e.ensureTmpSurface(); err != nil {
		return err
	}
	// The workflow bridge is project-local runtime content. It observes the
	// workflow snapshot but never writes state, so it is installed after its
	// catalog source exists and before OpenCode can load the project directory.
	if err := e.runtime().Ensure(); err != nil {
		return err
	}
	// Match each planned set to its adapter by tool name (Plan may have skipped
	// some adapters, so indexes need not line up). The config repo's adapters
	// record into the main state; each repo target's changeset records into
	// that repository's partition, saved immediately after its adapter writes
	// (ADR 0024 stage 2: one apply, per-repo state scoping).
	byName := map[string]adapter.Adapter{}
	for _, a := range e.Adapters {
		byName[a.Name()] = a
	}
	pair := map[string]RepoTarget{}
	for _, t := range e.RepoTargets {
		byName[t.Adapter.Name()] = t.Adapter
		pair[t.Adapter.Name()] = t
	}
	// Provenance recording brackets each adapter's write: origins + last
	// events for live keys, tombstones for deletes, one operation per apply
	// (allocated lazily so a no-op apply records nothing).
	enrich := e.enrichApply()
	for _, cs := range sets {
		a, ok := byName[cs.Tool]
		if !ok {
			continue
		}
		if t, isRepo := pair[cs.Tool]; isRepo {
			// Name the tool in every per-adapter failure: with several adapters
			// an unwrapped error leaves the user guessing which file broke.
			post := enrich(cs, t.State)
			if err := a.Apply(e.Cfg, cs, e.Resolver, t.State); err != nil {
				return fmt.Errorf("%s: %w", cs.Tool, err)
			}
			post()
			// Persist immediately into the repo's own partition.
			if err := t.State.SaveNamed(e.StateDir, t.Name); err != nil {
				return fmt.Errorf("%s: save state: %w", cs.Tool, err)
			}
			continue
		}
		// Name the tool in every per-adapter failure: with several adapters an
		// unwrapped error leaves the user guessing which file broke.
		post := enrich(cs, e.State)
		if err := a.Apply(e.Cfg, cs, e.Resolver, e.State); err != nil {
			return fmt.Errorf("%s: %w", cs.Tool, err)
		}
		post()
		// Persist immediately: a partial apply must keep the record of every
		// adapter that already wrote its files.
		if err := e.State.Save(e.StateDir); err != nil {
			return fmt.Errorf("%s: save state: %w", cs.Tool, err)
		}
	}
	e.recordVersions()
	return e.State.Save(e.StateDir)
}

// recordVersions writes down, in state, the binary and framework versions behind
// this apply — so `homonto update` can report the transition and `onto` can
// detect a binary/framework skew. Best-effort: a catalog that will not load
// leaves framework versions untouched rather than failing the completed apply.
func (e *Projector) recordVersions() {
	e.State.SetHomontoVersion(e.HomontoVersion)
	cl, err := e.Cfg.PackageCatalog()
	if err != nil {
		return
	}
	for name, r := range e.Cfg.Packages {
		catName, ok := config.PackageCatalogName(name, r.Source)
		if !ok {
			continue
		}
		if v, ok := cl.FrameworkVersion(catName); ok {
			e.State.SetFrameworkVersion(name, v)
		}
	}
}

// subagentRenderContextFor builds the per-tool agentfm render context: each
// subagent's override from [subagents.<name>.<tool>]. There are no role tiers
// anymore — every installed builtin agent MUST declare a non-empty model in
// its per-tool override block, enforced at config load. A tool with no
// overrides yields an empty map (which would fail validation, since an
// installed agent without a model is a load-time error).
//
// Overrides are keyed by the subagent's CATALOG name, not its config key,
// because materialization writes one rendered file per catalog name. Config
// validation rejects multiple installed aliases and conflicting model routes;
// Names supplies that source's single effective host identity separately.
func (e *Projector) subagentRenderContextFor(targets map[string]map[string]bool) (map[string]agentfm.RenderContext, error) {
	contexts, err := e.harnessContext().RenderContexts(targets)
	if err != nil {
		return nil, err
	}
	for tool, ctx := range contexts {
		if err := e.configureDispatch(tool, &ctx); err != nil {
			return nil, err
		}
		contexts[tool] = ctx
	}
	return contexts, nil
}

func (e *Projector) adapterTools() []string {
	if len(e.Adapters) == 0 {
		return registry.Builtins().IDs()
	}
	seen := make(map[string]bool, len(e.Adapters))
	tools := make([]string, 0, len(e.Adapters))
	for _, a := range e.Adapters {
		tool, _, _ := strings.Cut(a.Name(), "@")
		if tool == "" || seen[tool] {
			continue
		}
		seen[tool] = true
		tools = append(tools, tool)
	}
	if len(tools) == 0 {
		return registry.Builtins().IDs()
	}
	return tools
}

// runtime supplies common roots to the native integration composition root.
func (e *Projector) runtime() adapter.Runtime {
	return registry.WorkflowRuntime(e.Cfg, e.ConfigPath, e.ProjectRoot, e.StateDir, e.PluginCatalogRoot)
}

func (e *Projector) harnessContext() adapter.HarnessContext {
	return registry.HarnessContext(adapter.ProjectionContext{
		Cfg: e.Cfg, Home: e.Home, ContentDir: e.ContentDir, ProjectRoot: e.ProjectRoot, ConfigPath: e.ConfigPath,
		CatalogRoot: e.CatalogRoot, CommandCatalogRoot: e.CommandCatalogRoot,
		SubagentCatalogRoot: e.SubagentCatalogRoot, RemoteSubagentDir: e.remoteSubagentDir(),
		WorkspaceLayout: e.WorkspaceLayout,
	})
}
