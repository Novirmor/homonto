// Package generic is the generic harness integration: portable Markdown/YAML
// projection of skills, commands/prompts, agents, mcp.json, hooks.json, and
// AGENTS.md into configurable project directories.
package generic

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Novirmor/homonto/internal/adapter"
	"github.com/Novirmor/homonto/internal/adapter/baseadapter"
	"github.com/Novirmor/homonto/internal/adapter/copyproj"
	"github.com/Novirmor/homonto/internal/adapter/fileproj"
	"github.com/Novirmor/homonto/internal/agentfm"
	"github.com/Novirmor/homonto/internal/config"
	"github.com/Novirmor/homonto/internal/copyfile"
	"github.com/Novirmor/homonto/internal/fsutil"
	"github.com/Novirmor/homonto/internal/secret"
	"github.com/Novirmor/homonto/internal/state"
)

// Adapter projects desired config into a generic harness's files.
type Adapter struct {
	baseadapter.Base
	configPath string
}

// New builds a generic harness adapter. home is $HOME; content holds owned content.
func New(home, content string) *Adapter {
	return &Adapter{Base: baseadapter.Base{Tool: Tool, VariantSuffix: ".generic.md", Home: home, Content: content}}
}

func (a *Adapter) WithProjectRoot(p string) *Adapter         { a.ProjectRoot = p; return a }
func (a *Adapter) WithCatalogRoot(p string) *Adapter         { a.CatalogRoot = p; return a }
func (a *Adapter) WithCommandCatalogRoot(p string) *Adapter  { a.CommandCatalogRoot = p; return a }
func (a *Adapter) WithSubagentCatalogRoot(p string) *Adapter { a.SubagentCatalogRoot = p; return a }
func (a *Adapter) WithRemoteSubagentRoot(p string) *Adapter  { a.RemoteSubagentRoot = p; return a }
func (a *Adapter) WithRepo(repo string) *Adapter             { a.RepoName = repo; return a }
func (a *Adapter) WithConfigPath(p string) *Adapter          { a.configPath = p; return a }

func (a *Adapter) global() bool { return a.RepoName == "" }

func (a *Adapter) applyLayout(c *config.Config) config.GenericLayout {
	layout := c.GenericLayout()
	a.ProjectSkillsDir = layout.SkillsDir
	a.ProjectCommandsDir = layout.CommandsDir
	a.ProjectSubagentsDir = layout.AgentsDir
	a.UserSkillsDir = layout.UserSkillsDir
	a.UserCommandsDir = layout.UserCommandsDir
	a.UserSubagentsDir = layout.UserAgentsDir
	return layout
}

func (a *Adapter) binding(c *config.Config) Binding {
	if !a.global() || a.ProjectRoot == "" {
		return Binding{}
	}
	b := BindingFor(c)
	b.ConfigPath = a.configPath
	if b.ConfigPath == "" {
		b.ConfigPath = filepath.Join(a.ProjectRoot, "homonto.toml")
	}
	b.AgentDirs = []string{a.SubagentsDir("project"), a.SubagentsDir("user")}
	layout := c.GenericLayout()
	b.coordinatorDir = layout.AgentsDir
	for _, e := range a.Subagents {
		if e.Name == b.Coordinator && e.Resource.Scope == "user" {
			b.coordinatorDir = a.SubagentsDir("user")
		}
	}
	b.commandDirs = ruleDirs(a.Commands, layout.CommandsDir, a.CommandsDir("user"))
	b.skillDirs = ruleDirs(a.Skills, layout.SkillsDir, a.SkillsDir("user"))
	return b
}

// Project paths stay portable. User paths refer to the installed files.
func ruleDirs(entries []config.NamedResource, project, user string) []string {
	var hasUser, hasProject bool
	for _, e := range entries {
		if e.Resource.Scope == "user" {
			hasUser = true
		} else {
			hasProject = true
		}
	}
	if !hasUser {
		return []string{project}
	}
	if !hasProject {
		return []string{filepath.ToSlash(user)}
	}
	return []string{project, filepath.ToSlash(user)}
}

func (a *Adapter) desiredFiles(c *config.Config) map[string]string {
	return a.binding(c).desiredFiles()
}

func managedPrefix(k string) bool {
	return baseadapter.HasAnyPrefix(k, "skill.", "command.", "subagent.")
}

// Recorded paths can belong to a previous layout. Check containment before
// using them, including when a project directory has moved.
func (a *Adapter) checkProjectDir(dir string) error {
	rel, err := filepath.Rel(a.ProjectRoot, dir)
	if a.ProjectRoot == "" || err != nil || dir != filepath.Clean(dir) || strings.Contains("/"+filepath.ToSlash(rel)+"/", "/.git/") {
		return fmt.Errorf("generic: invalid project directory %q", dir)
	}
	return fsutil.RequireRealParents(a.ProjectRoot, dir)
}

func (a *Adapter) generatedFileHash(st *state.State, dst, key, want string) (string, error) {
	if dst == "" || dst != filepath.Clean(dst) || filepath.Base(dst) == ".git" {
		return "", fmt.Errorf("generic: invalid project destination for %s", key)
	}
	if err := a.checkProjectDir(filepath.Dir(dst)); err != nil {
		return "", err
	}
	info, err := os.Lstat(dst)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%w: generic: refusing non-regular path %s", adapter.ErrOwnership, dst)
	}
	data, err := os.ReadFile(dst)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	got := copyfile.Hash(data)
	entry, recorded := st.Get(Tool, key)
	if (!recorded || entry.Desired != dst || got != entry.Applied) && (want == "" || got != copyfile.Hash([]byte(want))) {
		return "", fmt.Errorf("%w: generic: %s is foreign or locally edited; move it aside before applying", adapter.ErrOwnership, dst)
	}
	return got, nil
}

// A preset change moves links within the same scope. Pass their
// previous locations to fileproj so its managed-link checks govern removal.
func (a *Adapter) layoutLinks(st *state.State) ([][]fileproj.Link, error) {
	groups := [][]fileproj.Link{a.SkillFileLinks(), a.CommandFileLinks(), a.SubagentFileLinks()}
	if a.ProjectRoot == "" {
		return groups, nil
	}
	for _, dir := range []func(string) string{a.SkillsDir, a.CommandsDir, a.SubagentsDir} {
		if err := a.checkProjectDir(dir("project")); err != nil {
			return nil, err
		}
		if err := fsutil.RequireRealParents(a.Home, dir("user")); err != nil {
			return nil, err
		}
	}
	for _, links := range groups {
		for i, l := range links {
			entry, _ := st.Get(Tool, l.Key)
			old, ok := fileproj.RecordedDst(entry.Desired)
			if !ok || old == l.Dst || old == l.Inactive || filepath.Base(old) != filepath.Base(l.Dst) {
				continue
			}
			if a.validResourceDir(filepath.Dir(old)) {
				links[i].Inactive = old
			}
		}
	}
	return groups, nil
}

func (a *Adapter) validResourceDir(dir string) bool {
	if a.checkProjectDir(dir) == nil {
		return true
	}
	rel, err := filepath.Rel(a.Home, dir)
	return err == nil && rel != "." && !strings.Contains("/"+filepath.ToSlash(rel)+"/", "/.git/") &&
		fsutil.RequireRealParents(a.Home, dir) == nil
}

// Plan diffs the desired generic harness files against disk and state.
func (a *Adapter) Plan(c *config.Config, st *state.State) (adapter.ChangeSet, error) {
	cs, err := a.plan(c, st)
	if err != nil && !errors.Is(err, adapter.ErrOwnership) && !errors.Is(err, adapter.ErrInvalidPlan) {
		return adapter.ChangeSet{}, fmt.Errorf("%w: %w", adapter.ErrInvalidPlan, err)
	}
	return cs, err
}

func (a *Adapter) plan(c *config.Config, st *state.State) (adapter.ChangeSet, error) {
	layout := a.applyLayout(c)
	if err := a.Expand(c); err != nil {
		return adapter.ChangeSet{}, fmt.Errorf("%w: %w", adapter.ErrInvalidPlan, err)
	}
	cs := adapter.ChangeSet{Tool: a.Name()}

	mcp, err := a.planMCP(c, st)
	if err != nil {
		return adapter.ChangeSet{}, err
	}
	if mcp.change.Key != "" {
		cs.Changes = append(cs.Changes, mcp.change)
	}
	desired := a.desiredFiles(c)
	for k, want := range desired {
		dst := filePath(a.ProjectRoot, layout, k)
		wantHash := copyfile.Hash([]byte(want))
		entry, recorded := st.Get(Tool, k)
		got, err := a.generatedFileHash(st, dst, k, want)
		if err != nil {
			return adapter.ChangeSet{}, err
		}
		switch {
		case recorded && entry.Desired != dst:
			if _, err := a.generatedFileHash(st, entry.Desired, k, ""); err != nil {
				return adapter.ChangeSet{}, err
			}
			cs.Changes = append(cs.Changes, adapter.Change{Action: adapter.ActionUpdate, Key: k, Old: entry.Desired, New: dst, Cause: adapter.CauseRelocate})
		case !recorded && got == "":
			cs.Changes = append(cs.Changes, adapter.Change{Action: adapter.ActionCreate, Key: k, New: dst, Cause: adapter.CauseDeclare})
		case got == wantHash && (!recorded || entry.Applied != got):
			cs.Changes = append(cs.Changes, adapter.Change{Action: adapter.ActionAdopt, Key: k, Old: dst, New: dst, Cause: adapter.CauseAdopt})
		case got != wantHash:
			cause := adapter.CauseUpdate
			if recorded && entry.Applied == wantHash {
				cause = adapter.CauseDriftFix
			}
			cs.Changes = append(cs.Changes, adapter.Change{Action: adapter.ActionUpdate, Key: k, Old: dst, New: dst, Cause: cause})
		}
	}
	for _, k := range st.Keys(Tool) {
		if !strings.HasPrefix(k, "genfile.") || k == mcpKey {
			continue
		}
		if _, keep := desired[k]; !keep {
			dst := filePath(a.ProjectRoot, layout, k)
			if e, ok := st.Get(Tool, k); ok && e.Desired != "" {
				dst = e.Desired
			}
			if _, err := a.generatedFileHash(st, dst, k, ""); err != nil {
				return adapter.ChangeSet{}, err
			}
			cs.Changes = append(cs.Changes, adapter.Change{Action: adapter.ActionDelete, Key: k, Old: dst, Cause: adapter.CauseRemove})
		}
	}

	roots := a.ManagedRoots()
	declared := map[string]bool{}
	groups, err := a.layoutLinks(st)
	if err != nil {
		return adapter.ChangeSet{}, err
	}
	for _, links := range groups {
		changes, err := fileproj.Project(Tool, links, st, roots)
		if err != nil {
			return adapter.ChangeSet{}, fmt.Errorf("%w: %w", adapter.ErrOwnership, err)
		}
		cs.Changes = append(cs.Changes, changes...)
	}
	for _, e := range a.Skills {
		declared["skill."+e.Name] = true
	}
	for _, e := range a.Commands {
		declared["command."+e.Name] = true
	}
	for _, e := range a.Subagents {
		declared["subagent."+e.Name] = true
	}
	copyOps, err := a.PlanCopyOps(st)
	if err != nil {
		return adapter.ChangeSet{}, err
	}
	for _, op := range copyOps {
		name := copyproj.Name(op.Dst)
		switch op.Action {
		case copyfile.Conflict:
			return adapter.ChangeSet{}, fmt.Errorf("%w: generic: %s exists and is not a homonto-managed copy-mode subagent; not overwriting", adapter.ErrOwnership, op.Dst)
		case copyfile.Create:
			cs.Changes = append(cs.Changes, adapter.Change{Action: adapter.ActionCreate, Key: "subagentcopy." + name, New: op.Dst, Cause: adapter.CauseDeclare})
		case copyfile.Update, copyfile.LocalEdit:
			cs.Changes = append(cs.Changes, adapter.Change{Action: adapter.ActionUpdate, Key: "subagentcopy." + name, New: op.Dst, Cause: adapter.CauseUpdate})
		case copyfile.Prune:
			cs.Changes = append(cs.Changes, adapter.Change{Action: adapter.ActionDelete, Key: "subagentcopy." + name, Old: op.Dst, Cause: adapter.CauseRemove})
		}
	}
	for _, k := range st.Keys(Tool) {
		if declared[k] || !managedPrefix(k) {
			continue
		}
		cs.Changes = append(cs.Changes, adapter.Change{Action: adapter.ActionDelete, Key: k, Old: adapter.SecretRedaction, Cause: adapter.CauseRemove})
	}
	sort.SliceStable(cs.Changes, func(i, j int) bool { return cs.Changes[i].Key < cs.Changes[j].Key })
	return cs, nil
}

// ObserveHashes re-hashes every recorded key still on disk.
func (a *Adapter) ObserveHashes(st *state.State) (map[string]string, error) {
	out := map[string]string{}
	if a.ProjectRoot != "" {
		for _, k := range st.Keys(Tool) {
			if !strings.HasPrefix(k, "genfile.") {
				continue
			}
			e, ok := st.Get(Tool, k)
			if !ok || e.Desired == "" {
				continue
			}
			if k == mcpKey {
				target, err := recordedTarget(e.Desired)
				if err != nil {
					return nil, err
				}
				edit, err := target.Inspect(a.ProjectRoot)
				if err != nil {
					return nil, err
				}
				if edit.Before != "" {
					out[k] = target.Hash(edit.Before)
				}
				continue
			}
			if data, err := os.ReadFile(e.Desired); err == nil {
				out[k] = copyfile.Hash(data)
			}
		}
	}
	for _, prefix := range []string{"skill.", "command.", "subagent."} {
		for k, v := range fileproj.Observe(Tool, prefix, st) {
			out[k] = v
		}
	}
	for _, key := range st.Keys(Tool) {
		if !strings.HasPrefix(key, "subagentcopy.") {
			continue
		}
		e, _ := st.Get(Tool, key)
		if content, err := os.ReadFile(e.Desired); err == nil {
			out[key] = copyfile.Hash(content)
		}
	}
	return out, nil
}

// Apply writes the planned changes.
func (a *Adapter) Apply(cfg *config.Config, cs adapter.ChangeSet, _ *secret.Resolver, st *state.State) error {
	layout := a.applyLayout(cfg)
	if err := a.Expand(cfg); err != nil {
		return err
	}
	desired := a.desiredFiles(cfg)
	mcp, err := a.planMCP(cfg, st)
	if err != nil {
		return err
	}
	genChanges := baseadapter.FilterChanges(cs.Changes, "genfile.")
	var plannedMCP adapter.Change
	for _, c := range genChanges {
		if c.Key == mcpKey {
			plannedMCP = c
			continue
		}
		want := desired[c.Key]
		if (c.Action == adapter.ActionDelete) != (want == "") {
			return fmt.Errorf("generic: stale plan for %s", c.Key)
		}
		dst := filePath(a.ProjectRoot, layout, c.Key)
		if c.Action == adapter.ActionDelete || c.Cause == adapter.CauseRelocate {
			entry, ok := st.Get(Tool, c.Key)
			if !ok || c.Old != entry.Desired {
				return fmt.Errorf("generic: stale destination for %s", c.Key)
			}
			if _, err := a.generatedFileHash(st, c.Old, c.Key, ""); err != nil {
				return err
			}
			if c.Action == adapter.ActionDelete {
				continue
			}
		}
		if dst != c.New {
			return fmt.Errorf("generic: stale layout for %s", c.Key)
		}
		got, err := a.generatedFileHash(st, dst, c.Key, want)
		if err != nil {
			return err
		}
		if c.Action == adapter.ActionAdopt && got != copyfile.Hash([]byte(want)) {
			return fmt.Errorf("generic: %s changed before adoption", c.Key)
		}
	}

	if plannedMCP != mcp.change {
		return fmt.Errorf("generic: stale MCP plan")
	}
	roots := a.ManagedRoots()
	groups, err := a.layoutLinks(st)
	if err != nil {
		return err
	}
	for _, links := range groups {
		if err := fileproj.Conflicts(Tool, links, st, roots); err != nil {
			return err
		}
	}
	for prefix, dir := range map[string]func(string) string{"skill.": a.SkillsDir, "command.": a.CommandsDir, "subagent.": a.SubagentsDir} {
		if err := fileproj.ApplyState(Tool, baseadapter.FilterChanges(cs.Changes, prefix), st, roots, func(k string) []string {
			name := strings.TrimPrefix(k, prefix)
			if prefix == "command." || prefix == "subagent." {
				name += ".md"
			}
			return []string{filepath.Join(dir("user"), name), filepath.Join(dir("project"), name)}
		}); err != nil {
			return err
		}
	}
	copyOps, err := a.PlanCopyOps(st)
	if err != nil {
		return err
	}
	var previousRoots []string
	for _, op := range copyOps {
		if op.Action == copyfile.Conflict {
			return fmt.Errorf("%w: generic: %s exists and is not a homonto-managed copy-mode subagent; not overwriting", adapter.ErrOwnership, op.Dst)
		}
		if op.Action == copyfile.Prune || (op.Action == copyfile.LocalEdit && op.Content == nil) {
			dir := filepath.Dir(op.Dst)
			if dir == a.SubagentsDir("user") || dir == a.SubagentsDir("project") {
				continue
			}
			entry, ok := st.Get(Tool, "subagentcopy."+copyproj.Name(op.Dst))
			if !ok || entry.Desired != op.Dst || filepath.Ext(op.Dst) != ".md" || !a.validResourceDir(dir) {
				return fmt.Errorf("generic: refusing to prune unrecognized agent path %s", op.Dst)
			}
			previousRoots = append(previousRoots, dir)
		}
	}

	if err := mcp.apply(a.ProjectRoot, st); err != nil {
		return err
	}
	for _, c := range genChanges {
		if c.Key == mcpKey {
			continue
		}
		dst := filePath(a.ProjectRoot, layout, c.Key)
		if c.Action == adapter.ActionDelete && c.Old != "" {
			dst = c.Old
		}
		switch c.Action {
		case adapter.ActionDelete:
			if dst != "" {
				if err := os.Remove(dst); err != nil && !os.IsNotExist(err) {
					return err
				}
			}
			st.Delete(Tool, c.Key)
		case adapter.ActionCreate, adapter.ActionUpdate, adapter.ActionAdopt:
			want := desired[c.Key]
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return err
			}
			if c.Action != adapter.ActionAdopt {
				if err := fsutil.WriteAtomic(dst, []byte(want)); err != nil {
					return err
				}
			}
			if c.Cause == adapter.CauseRelocate && c.Old != dst {
				if err := os.Remove(c.Old); err != nil && !os.IsNotExist(err) {
					return err
				}
			}
			st.Set(Tool, c.Key, dst, copyfile.Hash([]byte(want)))
		}
	}

	for _, links := range groups {
		if err := fileproj.ApplyLinks(Tool, links, st, roots); err != nil {
			return err
		}
	}
	return a.ApplyCopySubagents(st, previousRoots...)
}

// Describe enumerates the keys this adapter projects, for explain.
func (a *Adapter) Describe(c *config.Config) []adapter.ManagedResource {
	layout := a.applyLayout(c)
	if err := a.Expand(c); err != nil {
		return nil
	}
	var out []adapter.ManagedResource
	add := func(kind, name, key, dst string) {
		out = append(out, adapter.ManagedResource{
			Tool: a.Name(), Key: key, Kind: kind, Name: name, Destination: dst,
			Origin: &state.Origin{Kind: "direct"},
		})
	}
	for k := range a.desiredFiles(c) {
		add(adapter.GeneratedFileKind, strings.TrimPrefix(k, "genfile."), k, filePath(a.ProjectRoot, layout, k))
	}
	if a.binding(c).Runtime {
		add(adapter.GeneratedFileKind, "mcp", mcpKey, filePath(a.ProjectRoot, layout, mcpKey))
	}
	for _, e := range a.Subagents {
		if e.Mode == "copy" && !a.SkipsSubagent(e) {
			add("subagentcopy", e.Name, "subagentcopy."+e.Name, filepath.Join(a.SubagentsDir(e.Resource.Scope), e.Name+".md"))
		}
	}
	for kind, links := range map[string][]fileproj.Link{"skill": a.SkillFileLinks(), "command": a.CommandFileLinks(), "subagent": a.SubagentFileLinks()} {
		for _, l := range links {
			_, name, _ := strings.Cut(l.Key, ".")
			add(kind, name, l.Key, l.Dst)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// ProjectionContext is the generic harness's rendering and doctor context.
type ProjectionContext struct {
	adapter.ProjectionContext
}

// RenderContexts renders agents for the generic harness: installed aliases,
// model overrides, and workspace directory rules.
func (p ProjectionContext) RenderContexts(targets map[string]map[string]bool) (map[string]agentfm.RenderContext, error) {
	if p.Cfg == nil {
		return nil, nil
	}
	names := map[string]string{}
	installed := map[string]bool{}
	if entries, err := p.Cfg.ExpandedSubagentEntriesForTool(Tool); err == nil {
		for _, e := range entries {
			if source, ok := config.SubagentCatalogName(e.Resource.Source); ok {
				names[source] = e.Name
				installed[source] = true
			}
		}
	}
	overrides := map[string]agentfm.ModelSpec{}
	for name, r := range p.Cfg.SubagentOverridesFor(Tool, installed) {
		overrides[name] = agentfm.ModelSpec{Model: r.Model, Variant: r.Variant, Effort: r.Effort, Steps: r.Steps, BashAllowAdd: r.BashAllowAdd}
	}
	layout := p.Cfg.GenericLayout()
	scope, err := baseadapter.ScopeForSkills(p.ProjectionContext, Tool, layout.SkillsDir, layout.UserSkillsDir)
	if err != nil {
		return nil, err
	}
	return map[string]agentfm.RenderContext{Tool: {
		Names:                          names,
		Overrides:                      overrides,
		ShellProxy:                     p.Cfg.ResolvedTooling().ShellProxy,
		ExternalDirectoriesByAgent:     scope.AllowByAgent,
		ExternalDirectoryDeniesByAgent: scope.DenyByAgent,
		Targets:                        targets[Tool],
	}}, nil
}

// ConfigDiagnostics reports generic harness config notes.
func (p ProjectionContext) ConfigDiagnostics() []string { return nil }

// PluginSources returns nil: generic projects its files directly into the
// configured project layout.
func (p ProjectionContext) PluginSources() []string { return nil }

// ValidateWorkspace reports nil: generic projects only into configured project paths.
func (p ProjectionContext) ValidateWorkspace() error { return nil }

func (a *Adapter) SnapshotEffect(key string) adapter.Effect {
	switch key {
	case mcpKey:
		return adapter.SharedEntryEffect
	case "genfile.hooks", "genfile.rules":
		return adapter.FileEffect
	}
	return adapter.CommonEffect(key)
}

// CheckLegacyCopies protects whole-file snapshots predating semantic server
// entries and explicit vacated paths. State may still hold absolute paths.
func (a *Adapter) CheckLegacyCopies(before, after map[string]state.Entry, copied func(string) bool) error {
	if mcp := after[mcpKey]; filepath.IsAbs(mcp.Desired) && copied(mcp.Desired) {
		data, err := os.ReadFile(mcp.Desired)
		if err != nil || copyfile.Hash(data) != mcp.Applied {
			return fmt.Errorf("snapshot: refusing to restore an older whole-file snapshot over changes to %s", mcp.Desired)
		}
	}
	// Drift checks only see current destinations, not files that
	// reappeared at a removed or relocated generic path.
	for key, old := range before {
		// A shared MCP document may remain after the managed entry moves.
		// Older journals still own a whole file through a MutCopy op.
		if key == mcpKey && !copied(old.Desired) {
			continue
		}
		if !(strings.HasPrefix(key, "genfile.") || strings.HasPrefix(key, "subagentcopy.")) ||
			old.Desired == after[key].Desired {
			continue
		}
		if _, err := os.Lstat(old.Desired); !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("snapshot: expected %s to be absent; refusing to undo over a user edit", old.Desired)
		}
	}
	return nil
}
