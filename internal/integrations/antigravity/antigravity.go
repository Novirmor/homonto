// Package antigravity is the Antigravity harness integration: native
// projection of skills into `.agents/skills/` (or `~/.gemini/config/skills/`),
// user settings into `~/.gemini/config/config.json`, and the workflow runtime
// plugin (`plugin.json`, `hooks.json`, `mcp_config.json`, `rules/AGENTS.md`,
// `commands/`, `agents/`) into `.agents/plugins/homonto/`.
package antigravity

import (
	"fmt"
	"os"
	"os/exec"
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
const Tool = config.HarnessAntigravity

// RuntimeServer is the one mcp_config.json server name homonto owns.
const RuntimeServer = "homonto"

// Adapter projects desired config into Antigravity's files.
type Adapter struct {
	baseadapter.Base
	configPath string
}

// New builds an Antigravity adapter. home is $HOME; content holds owned content.
func New(home, content string) *Adapter {
	return &Adapter{Base: baseadapter.Base{Tool: Tool, VariantSuffix: ".antigravity.md", Home: home, Content: content}}
}

func (a *Adapter) WithProjectRoot(p string) *Adapter         { a.ProjectRoot = p; return a }
func (a *Adapter) WithCatalogRoot(p string) *Adapter         { a.CatalogRoot = p; return a }
func (a *Adapter) WithCommandCatalogRoot(p string) *Adapter  { a.CommandCatalogRoot = p; return a }
func (a *Adapter) WithSubagentCatalogRoot(p string) *Adapter { a.SubagentCatalogRoot = p; return a }
func (a *Adapter) WithRemoteSubagentRoot(p string) *Adapter  { a.RemoteSubagentRoot = p; return a }
func (a *Adapter) WithRepo(repo string) *Adapter             { a.RepoName = repo; return a }
func (a *Adapter) WithConfigPath(p string) *Adapter          { a.configPath = p; return a }

func (a *Adapter) settingsFile() string {
	return filepath.Join(a.Home, ".gemini", "config", "config.json")
}

func (a *Adapter) global() bool { return a.RepoName == "" }

func settingDocPath(key string) string {
	return jsonutil.EscapePath(strings.TrimPrefix(key, "setting."))
}

func (a *Adapter) desiredSettings(c *config.Config) map[string]string {
	out := map[string]string{}
	if !a.global() {
		return out
	}
	for k, v := range c.Settings.Antigravity {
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

func (a *Adapter) desiredPlugin(c *config.Config) map[string]string {
	return a.binding(c).desiredPluginFiles()
}

func managedPrefix(k string) bool {
	return baseadapter.HasAnyPrefix(k, "skill.", "command.", "subagent.")
}

// Plan diffs the desired Antigravity files against disk and state.
func (a *Adapter) Plan(c *config.Config, st *state.State) (adapter.ChangeSet, error) {
	if err := a.Expand(c); err != nil {
		return adapter.ChangeSet{}, err
	}
	cs := adapter.ChangeSet{Tool: a.Name()}

	userDoc, err := jsonutil.Standardize(nil)
	if err != nil {
		return adapter.ChangeSet{}, err
	}
	if a.global() {
		if userDoc, err = baseadapter.ReadStandardizedJSON(a.settingsFile()); err != nil {
			return adapter.ChangeSet{}, err
		}
	}
	settingChanges, err := structproj.Project(Tool, "setting.", a.desiredSettings(c), userDoc, st, jsoncodec.Codec{}, settingDocPath)
	if err != nil {
		return adapter.ChangeSet{}, err
	}
	cs.Changes = append(cs.Changes, settingChanges...)

	desiredPlugin := a.desiredPlugin(c)
	for k, want := range desiredPlugin {
		dst := pluginFilePath(a.ProjectRoot, k)
		wantHash := copyfile.Hash([]byte(want))
		entry, recorded := st.Get(Tool, k)
		disk, readErr := os.ReadFile(dst)
		switch {
		case !recorded && readErr != nil:
			cs.Changes = append(cs.Changes, adapter.Change{Action: adapter.ActionCreate, Key: k, New: dst, Cause: adapter.CauseDeclare})
		case !recorded && readErr == nil && copyfile.Hash(disk) == wantHash:
			cs.Changes = append(cs.Changes, adapter.Change{Action: adapter.ActionAdopt, Key: k, Old: dst, New: dst, Cause: adapter.CauseAdopt})
		case readErr != nil || copyfile.Hash(disk) != wantHash:
			cause := adapter.CauseUpdate
			if recorded && entry.Applied == wantHash {
				cause = adapter.CauseDriftFix
			}
			cs.Changes = append(cs.Changes, adapter.Change{Action: adapter.ActionUpdate, Key: k, Old: dst, New: dst, Cause: cause})
		}
	}
	for _, k := range st.Keys(Tool) {
		if !strings.HasPrefix(k, "projplugin.") {
			continue
		}
		if _, keep := desiredPlugin[k]; !keep {
			cs.Changes = append(cs.Changes, adapter.Change{Action: adapter.ActionDelete, Key: k, Old: adapter.SecretRedaction, Cause: adapter.CauseRemove})
		}
	}

	roots := a.ManagedRoots()
	declared := map[string]bool{}
	for _, links := range [][]fileproj.Link{a.SkillFileLinks(), a.CommandFileLinks(), a.SubagentFileLinks()} {
		changes, err := fileproj.Project(Tool, links, st, roots)
		if err != nil {
			return adapter.ChangeSet{}, err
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
			return adapter.ChangeSet{}, fmt.Errorf("antigravity: %s exists and is not a homonto-managed copy-mode subagent; not overwriting", op.Dst)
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
	if a.global() {
		doc, err := baseadapter.ReadStandardizedJSON(a.settingsFile())
		if err != nil {
			return nil, err
		}
		got, err := structproj.Observe(Tool, "setting.", doc, st, jsoncodec.Codec{}, settingDocPath)
		if err != nil {
			return nil, err
		}
		for k, v := range got {
			out[k] = v
		}
	}
	if a.ProjectRoot != "" {
		for _, k := range st.Keys(Tool) {
			if !strings.HasPrefix(k, "projplugin.") {
				continue
			}
			dst := pluginFilePath(a.ProjectRoot, k)
			if dst == "" {
				continue
			}
			if data, err := os.ReadFile(dst); err == nil {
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
func (a *Adapter) Apply(cfg *config.Config, cs adapter.ChangeSet, res *secret.Resolver, st *state.State) error {
	if err := a.Expand(cfg); err != nil {
		return err
	}
	userDoc, err := jsonutil.Standardize(nil)
	if err != nil {
		return err
	}
	if a.global() {
		if userDoc, err = baseadapter.ReadStandardizedJSON(a.settingsFile()); err != nil {
			return err
		}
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
			return fmt.Errorf("antigravity: %s exists and is not a homonto-managed copy-mode subagent; not overwriting", op.Dst)
		}
	}

	doc, changed, err := structproj.Apply(Tool, "setting.", baseadapter.FilterChanges(cs.Changes, "setting."), userDoc, jsoncodec.Codec{}, res, st, settingDocPath)
	if err != nil {
		return err
	}
	if changed {
		if err := os.MkdirAll(filepath.Dir(a.settingsFile()), 0o755); err != nil {
			return err
		}
		if err := fsutil.WriteAtomic(a.settingsFile(), doc); err != nil {
			return err
		}
	}

	desiredPlugin := a.desiredPlugin(cfg)
	for _, c := range baseadapter.FilterChanges(cs.Changes, "projplugin.") {
		dst := pluginFilePath(a.ProjectRoot, c.Key)
		switch c.Action {
		case adapter.ActionDelete:
			if dst != "" {
				if err := os.Remove(dst); err != nil && !os.IsNotExist(err) {
					return err
				}
			}
			st.Delete(Tool, c.Key)
		case adapter.ActionCreate, adapter.ActionUpdate, adapter.ActionAdopt:
			want := desiredPlugin[c.Key]
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return err
			}
			if c.Action != adapter.ActionAdopt {
				if err := fsutil.WriteAtomic(dst, []byte(want)); err != nil {
					return err
				}
			}
			st.Set(Tool, c.Key, want, copyfile.Hash([]byte(want)))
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
		out = append(out, adapter.ManagedResource{Tool: a.Name(), Key: key, Kind: kind, Name: name, Destination: dst,
			Origin: &state.Origin{Kind: "direct"}})
	}
	for k := range a.desiredSettings(c) {
		add("setting", strings.TrimPrefix(k, "setting."), k, a.settingsFile())
	}
	for k := range a.desiredPlugin(c) {
		add("projplugin", strings.TrimPrefix(k, "projplugin."), k, pluginFilePath(a.ProjectRoot, k))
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

// RuntimeFindings reports the runtime MCP registration for doctor.
func (a *Adapter) RuntimeFindings(c *config.Config, lookPath func(string) (string, error)) []string {
	want, ok := a.desiredPlugin(c)["projplugin.mcp"]
	if !ok {
		return nil
	}
	var out []string
	path := pluginFilePath(a.ProjectRoot, "projplugin.mcp")
	doc, err := baseadapter.ReadStandardizedJSON(path)
	codec := jsoncodec.Codec{}
	if err != nil {
		out = append(out, fmt.Sprintf("warn: antigravity: runtime MCP server: cannot read %s: %v", path, err))
	} else {
		got, present, err := codec.Get(doc, "mcpServers."+RuntimeServer)
		switch {
		case err != nil:
			out = append(out, fmt.Sprintf("warn: antigravity: runtime MCP server: %s: %v", path, err))
		case !present:
			out = append(out, fmt.Sprintf("warn: antigravity: runtime MCP server %q is not registered in %s (run `homonto apply`)", RuntimeServer, path))
		case got != "" && strings.Contains(want, RuntimeServer):
			out = append(out, fmt.Sprintf("ok: antigravity: runtime MCP server %q registered in %s", RuntimeServer, path))
		default:
			out = append(out, fmt.Sprintf("warn: antigravity: runtime MCP server %q in %s differs from the selected config (run `homonto apply`)", RuntimeServer, path))
		}
	}
	if _, err := lookPath("homonto"); err != nil {
		out = append(out, "warn: antigravity: `homonto` is not on PATH; Antigravity cannot start the runtime MCP server or its hooks")
	}
	return out
}

// Unused import guard for exec when needed by tests/callers.
var _ = exec.LookPath
