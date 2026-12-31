// Package claude is the Claude Code harness integration
// (ADR 0095): native projection of skills, commands and agents into
// `.claude/`, user settings into ~/.claude/settings.json, and the workflow
// runtime — hooks, permission rules and the homonto MCP server — into the
// config root's `.claude/settings.json` and `.mcp.json`. It runs on the shared
// projection contracts (ADR 0014) and renders nothing it cannot express
// natively.
package claude

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Novirmor/homonto/internal/adapter"
	"github.com/Novirmor/homonto/internal/adapter/baseadapter"
	"github.com/Novirmor/homonto/internal/adapter/copyproj"
	"github.com/Novirmor/homonto/internal/adapter/fileproj"
	"github.com/Novirmor/homonto/internal/adapter/jsoncodec"
	"github.com/Novirmor/homonto/internal/adapter/structproj"
	"github.com/Novirmor/homonto/internal/config"
	"github.com/Novirmor/homonto/internal/copyfile"
	"github.com/Novirmor/homonto/internal/fsutil"
	"github.com/Novirmor/homonto/internal/jsonutil"
	"github.com/Novirmor/homonto/internal/secret"
	"github.com/Novirmor/homonto/internal/state"
)

// Tool is the adapter's state partition and target name.
const Tool = config.HarnessClaude

// RuntimeServer is the one .mcp.json server name homonto owns.
const RuntimeServer = "homonto"

// Adapter projects desired config into Claude Code's files.
type Adapter struct {
	baseadapter.Base
	// configPath is the selected homonto.toml the runtime binds to.
	configPath string
}

// New builds a Claude Code adapter. home is $HOME; content holds owned content.
func New(home, content string) *Adapter {
	return &Adapter{Base: baseadapter.Base{Tool: Tool, VariantSuffix: ".claude.md", Home: home, Content: content}}
}

func (a *Adapter) WithProjectRoot(p string) *Adapter         { a.ProjectRoot = p; return a }
func (a *Adapter) WithCatalogRoot(p string) *Adapter         { a.CatalogRoot = p; return a }
func (a *Adapter) WithCommandCatalogRoot(p string) *Adapter  { a.CommandCatalogRoot = p; return a }
func (a *Adapter) WithSubagentCatalogRoot(p string) *Adapter { a.SubagentCatalogRoot = p; return a }
func (a *Adapter) WithRemoteSubagentRoot(p string) *Adapter  { a.RemoteSubagentRoot = p; return a }

// WithRepo puts the adapter in repo mode (ADR 0024): only repo-tagged project
// resources, no user settings and no runtime integration.
func (a *Adapter) WithRepo(repo string) *Adapter { a.RepoName = repo; return a }

// WithConfigPath binds the runtime integration to the selected config.
func (a *Adapter) WithConfigPath(p string) *Adapter { a.configPath = p; return a }

func (a *Adapter) settingsFile() string { return filepath.Join(a.Home, ".claude", "settings.json") }
func (a *Adapter) projectSettingsFile() string {
	return filepath.Join(a.ProjectRoot, ".claude", "settings.json")
}
func (a *Adapter) projectMCPFile() string { return filepath.Join(a.ProjectRoot, ".mcp.json") }

func (a *Adapter) global() bool { return a.RepoName == "" }

func (a *Adapter) readProject(path func() string) ([]byte, error) {
	if a.ProjectRoot == "" {
		return jsonutil.Standardize(nil)
	}
	return baseadapter.ReadStandardizedJSON(path())
}

func settingDocPath(key string) string {
	return jsonutil.EscapePath(strings.TrimPrefix(key, "setting."))
}

// codecFor is the codec of one namespace: the project settings merge
// homonto's recorded entries with the user's (ADR 0102).
func codecFor(prefix string, st *state.State) structproj.Codec {
	if prefix == "projsetting." {
		return projectSettingsCodec(st)
	}
	return jsoncodec.Codec{}
}

func projectSettingsCodec(st *state.State) jsoncodec.Shared {
	return jsoncodec.Shared{
		State: st, Tool: Tool, Prefix: "projsetting.", File: ".claude/settings.json", ProtectScalars: true,
		MergeList: func(path string) bool {
			return strings.HasPrefix(path, "hooks.") || strings.HasPrefix(path, "permissions.") || path == "enabledMcpjsonServers"
		},
	}
}

// Project keys are homonto's own fixed names; their dots are path separators.
func projSettingDocPath(key string) string { return strings.TrimPrefix(key, "projsetting.") }

func projMCPDocPath(key string) string {
	return "mcpServers." + jsonutil.EscapePath(strings.TrimPrefix(key, "projmcp."))
}

func (a *Adapter) desiredSettings(c *config.Config) map[string]string {
	out := map[string]string{}
	if !a.global() {
		return out
	}
	for k, v := range c.Settings.Claude {
		out["setting."+k] = structproj.MustJSON(v)
	}
	return out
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
	return b
}

func (a *Adapter) desiredProjectSettings(c *config.Config) map[string]string {
	return a.binding(c).projectSettings()
}

func (a *Adapter) desiredProjectMCP(c *config.Config) map[string]string {
	return a.binding(c).projectMCP()
}

type namespace struct {
	prefix  string
	desired map[string]string
	doc     []byte
	path    structproj.PathFor
	file    func() string
}

func (a *Adapter) namespaces(c *config.Config) ([]*namespace, error) {
	user, err := jsonutil.Standardize(nil)
	if err != nil {
		return nil, err
	}
	if a.global() {
		if user, err = baseadapter.ReadStandardizedJSON(a.settingsFile()); err != nil {
			return nil, err
		}
	}
	proj, err := a.readProject(a.projectSettingsFile)
	if err != nil {
		return nil, err
	}
	mcp, err := a.readProject(a.projectMCPFile)
	if err != nil {
		return nil, err
	}
	return []*namespace{
		{"setting.", a.desiredSettings(c), user, settingDocPath, a.settingsFile},
		{"projsetting.", a.desiredProjectSettings(c), proj, projSettingDocPath, a.projectSettingsFile},
		{"projmcp.", a.desiredProjectMCP(c), mcp, projMCPDocPath, a.projectMCPFile},
	}, nil
}

func managedPrefix(k string) bool {
	return baseadapter.HasAnyPrefix(k, "skill.", "command.", "subagent.")
}

// Plan diffs the desired Claude Code files against disk and state.
func (a *Adapter) Plan(c *config.Config, st *state.State) (adapter.ChangeSet, error) {
	if err := a.Expand(c); err != nil {
		return adapter.ChangeSet{}, fmt.Errorf("%w: %w", adapter.ErrInvalidPlan, err)
	}
	cs := adapter.ChangeSet{Tool: a.Name()}
	spaces, err := a.namespaces(c)
	if err != nil {
		return adapter.ChangeSet{}, fmt.Errorf("%w: %w", adapter.ErrUnavailable, err)
	}
	for _, ns := range spaces {
		codec := codecFor(ns.prefix, st)
		if settings, ok := codec.(jsoncodec.Shared); ok {
			if err := settings.ExcludeUserSettings(ns.doc, ns.desired); err != nil {
				return adapter.ChangeSet{}, fmt.Errorf("%w: %w", adapter.ErrUnavailable, err)
			}
		}
		changes, err := structproj.Project(Tool, ns.prefix, ns.desired, ns.doc, st, codec, ns.path)
		if err != nil {
			return adapter.ChangeSet{}, fmt.Errorf("%w: %w", adapter.ErrUnavailable, err)
		}
		cs.Changes = append(cs.Changes, changes...)
	}
	roots := a.ManagedRoots()
	declared := map[string]bool{}
	for _, links := range [][]fileproj.Link{a.SkillFileLinks(), a.CommandFileLinks(), a.SubagentFileLinks()} {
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
		return adapter.ChangeSet{}, fmt.Errorf("%w: %w", adapter.ErrUnavailable, err)
	}
	for _, op := range copyOps {
		name := copyproj.Name(op.Dst)
		switch op.Action {
		case copyfile.Conflict:
			return adapter.ChangeSet{}, fmt.Errorf("%w: claude: %s exists and is not a homonto-managed copy-mode subagent; not overwriting", adapter.ErrOwnership, op.Dst)
		case copyfile.Create:
			cs.Changes = append(cs.Changes, adapter.Change{Action: "create", Key: "subagentcopy." + name, New: op.Dst, Cause: adapter.CauseDeclare})
		case copyfile.Update, copyfile.LocalEdit:
			cs.Changes = append(cs.Changes, adapter.Change{Action: "update", Key: "subagentcopy." + name, New: op.Dst, Cause: adapter.CauseUpdate})
		case copyfile.Prune:
			cs.Changes = append(cs.Changes, adapter.Change{Action: "delete", Key: "subagentcopy." + name, Old: op.Dst, Cause: adapter.CauseRemove})
		}
	}
	for _, k := range st.Keys(Tool) {
		if declared[k] || !managedPrefix(k) {
			continue
		}
		cs.Changes = append(cs.Changes, adapter.Change{Action: "delete", Key: k, Old: adapter.SecretRedaction, Cause: adapter.CauseRemove})
	}
	sort.SliceStable(cs.Changes, func(i, j int) bool { return cs.Changes[i].Key < cs.Changes[j].Key })
	return cs, nil
}

// ObserveHashes re-hashes every recorded key still on disk.
func (a *Adapter) ObserveHashes(st *state.State) (map[string]string, error) {
	out := map[string]string{}
	type obs struct {
		prefix string
		file   func() string
		path   structproj.PathFor
		global bool
	}
	for _, o := range []obs{
		{"setting.", a.settingsFile, settingDocPath, true},
		{"projsetting.", a.projectSettingsFile, projSettingDocPath, false},
		{"projmcp.", a.projectMCPFile, projMCPDocPath, false},
	} {
		if (o.global && !a.global()) || (!o.global && a.ProjectRoot == "") {
			continue
		}
		doc, err := baseadapter.ReadStandardizedJSON(o.file())
		if err != nil {
			return nil, err
		}
		got, err := structproj.Observe(Tool, o.prefix, doc, st, codecFor(o.prefix, st), o.path)
		if err != nil {
			return nil, err
		}
		for k, v := range got {
			out[k] = v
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
func (a *Adapter) Apply(cfg *config.Config, cs adapter.ChangeSet, res *secret.Resolver, st *state.State) error {
	if err := a.Expand(cfg); err != nil {
		return err
	}
	spaces, err := a.namespaces(cfg)
	if err != nil {
		return err
	}
	roots := a.ManagedRoots()
	for prefix, dir := range map[string]func(string) string{"skill.": a.SkillsDir, "command.": a.CommandsDir, "subagent.": a.SubagentsDir} {
		suffix := ".md"
		if prefix == "skill." {
			suffix = ""
		}
		if err := fileproj.ApplyState(Tool, baseadapter.FilterChanges(cs.Changes, prefix), st, roots, func(k string) []string {
			name := strings.TrimPrefix(k, prefix) + suffix
			return []string{filepath.Join(dir("user"), name), filepath.Join(dir("project"), name)}
		}); err != nil {
			return err
		}
	}
	// Fail on any link or copy conflict before writing a single file.
	for _, links := range [][]fileproj.Link{a.SkillFileLinks(), a.CommandFileLinks(), a.SubagentFileLinks()} {
		if err := fileproj.Conflicts(Tool, links, st, roots); err != nil {
			return err
		}
	}
	copyOps, err := a.PlanCopyOps(st)
	if err != nil {
		return err
	}
	for _, op := range copyOps {
		if op.Action == copyfile.Conflict {
			return fmt.Errorf("%w: claude: %s exists and is not a homonto-managed copy-mode subagent; not overwriting", adapter.ErrOwnership, op.Dst)
		}
	}
	for _, ns := range spaces {
		doc, changed, err := structproj.Apply(Tool, ns.prefix, baseadapter.FilterChanges(cs.Changes, ns.prefix), ns.doc, codecFor(ns.prefix, st), res, st, ns.path)
		if err != nil {
			return err
		}
		if changed {
			if err := os.MkdirAll(filepath.Dir(ns.file()), 0o755); err != nil {
				return err
			}
			if err := fsutil.WriteAtomic(ns.file(), doc); err != nil {
				return err
			}
		}
	}
	for _, links := range [][]fileproj.Link{a.SkillFileLinks(), a.CommandFileLinks(), a.SubagentFileLinks()} {
		if err := fileproj.ApplyLinks(Tool, links, st, roots); err != nil {
			return err
		}
	}
	return a.ApplyCopySubagents(st)
}

// Describe enumerates the keys this adapter projects, for explain.
func (a *Adapter) Describe(c *config.Config) []adapter.ManagedResource {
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
	for k := range a.desiredSettings(c) {
		add("setting", strings.TrimPrefix(k, "setting."), k, a.settingsFile())
	}
	for k := range a.desiredProjectSettings(c) {
		add("projsetting", strings.TrimPrefix(k, "projsetting."), k, a.projectSettingsFile())
	}
	for k := range a.desiredProjectMCP(c) {
		add("projmcp", strings.TrimPrefix(k, "projmcp."), k, a.projectMCPFile())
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

// RuntimeFindings reports the runtime MCP registration for doctor. It reads
// only homonto's own server entry: the user's servers in the same file are
// never enumerated, compared or reported.
func (a *Adapter) RuntimeFindings(c *config.Config, lookPath func(string) (string, error)) []string {
	want, ok := a.desiredProjectMCP(c)["projmcp."+RuntimeServer]
	if !ok {
		return nil
	}
	var out []string
	path := a.projectMCPFile()
	doc, err := baseadapter.ReadStandardizedJSON(path)
	codec := jsoncodec.Codec{}
	if err != nil {
		out = append(out, fmt.Sprintf("warn: claude: runtime MCP server: cannot read %s: %v", path, err))
	} else {
		got, present, err := codec.Get(doc, projMCPDocPath("projmcp."+RuntimeServer))
		switch {
		case err != nil:
			out = append(out, fmt.Sprintf("warn: claude: runtime MCP server: %s: %v", path, err))
		case !present:
			out = append(out, fmt.Sprintf("warn: claude: runtime MCP server %q is not registered in %s (run `homonto apply`)", RuntimeServer, path))
		case got != codec.Canonical(want):
			out = append(out, fmt.Sprintf("warn: claude: runtime MCP server %q in %s differs from the selected config (run `homonto apply`)", RuntimeServer, path))
		default:
			out = append(out, fmt.Sprintf("ok: claude: runtime MCP server %q registered in %s", RuntimeServer, path))
		}
	}
	if _, err := lookPath("homonto"); err != nil {
		out = append(out, "warn: claude: `homonto` is not on PATH; Claude Code cannot start the runtime MCP server or its hooks")
	}
	return out
}

func (a *Adapter) SnapshotEffect(key string) adapter.Effect {
	return adapter.CommonEffect(key)
}
