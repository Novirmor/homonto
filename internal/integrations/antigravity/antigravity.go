// Package antigravity is the Antigravity harness integration: native
// projection of skills into `.agents/skills/` (or `~/.gemini/config/skills/`),
// user settings into `~/.gemini/antigravity-cli/settings.json`, and the workflow runtime
// plugin (`plugin.json`, `hooks.json`, `mcp_config.json`, `rules/AGENTS.md`,
// `skills/`, `agents/`) into `.agents/plugins/homonto/`.
package antigravity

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
	"github.com/Novirmor/homonto/internal/link"
	"github.com/Novirmor/homonto/internal/secret"
	"github.com/Novirmor/homonto/internal/state"
)

// Tool is the adapter's state partition and target name.
const Tool = config.HarnessAntigravity

// RuntimeServer is the one mcp_config.json server name homonto owns.
const RuntimeServer = "homonto"

// PluginRuntimeServer is the plugin-namespaced MCP server name Antigravity
// assigns to RuntimeServer when loaded from .agents/plugins/homonto/mcp_config.json.
const PluginRuntimeServer = RuntimeServer + "_" + RuntimeServer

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

// The old setting.* entries referred to .gemini/config/config.json, not
// the CLI's settings. They cannot establish ownership in a different file.
const cliSetting = "clisetting."

func (a *Adapter) settingsFile() string {
	return filepath.Join(a.Home, ".gemini", "antigravity-cli", "settings.json")
}

func (a *Adapter) global() bool { return a.RepoName == "" }

func (a *Adapter) settingsCodec(st *state.State) jsoncodec.Shared {
	return jsoncodec.Shared{
		State: st, Tool: Tool, Prefix: cliSetting, File: a.settingsFile(),
		MergeList: func(path string) bool { return strings.HasPrefix(path, "permissions.") },
	}
}

func settingDocPath(key string) string {
	name := strings.TrimPrefix(key, cliSetting)
	if group, ok := strings.CutPrefix(name, "permissions."); ok {
		return "permissions." + jsonutil.EscapePath(group)
	}
	return jsonutil.EscapePath(name)
}

func (a *Adapter) desiredSettings(c *config.Config) map[string]string {
	out := map[string]string{}
	if !a.global() {
		return out
	}
	for k, v := range c.Settings.Antigravity {
		if k == "permissions" {
			// Managing allow must never replace a user's ask or deny list.
			if groups, ok := v.(map[string]any); ok {
				for group, rules := range groups {
					out[cliSetting+"permissions."+group] = structproj.MustJSON(rules)
				}
			}
			continue
		}
		out[cliSetting+k] = structproj.MustJSON(v)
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

// A plugin file is a whole document, not a settings key. Check ownership
// again at apply time: the user may have edited it after seeing the plan.
func (a *Adapter) pluginHash(st *state.State, key, want string) (string, error) {
	dst := pluginFilePath(a.ProjectRoot, key)
	if dst == "" || a.ProjectRoot == "" {
		return "", fmt.Errorf("antigravity: invalid project plugin destination for %s", key)
	}
	for path := dst; path != filepath.Clean(a.ProjectRoot); path = filepath.Dir(path) {
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("%w: %w", adapter.ErrUnavailable, err)
		}
		if info.Mode()&os.ModeSymlink != 0 || (path == dst && !info.Mode().IsRegular()) {
			return "", fmt.Errorf("%w: antigravity: refusing non-regular plugin path %s", adapter.ErrOwnership, path)
		}
	}
	data, err := os.ReadFile(dst)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("%w: %w", adapter.ErrUnavailable, err)
	}
	got := copyfile.Hash(data)
	entry, recorded := st.Get(Tool, key)
	if (!recorded || got != entry.Applied) && (want == "" || got != copyfile.Hash([]byte(want))) {
		return "", fmt.Errorf("%w: antigravity: %s is foreign or locally edited; move it aside before applying", adapter.ErrOwnership, dst)
	}
	return got, nil
}

func (a *Adapter) expand(c *config.Config) error {
	if err := a.Expand(c); err != nil {
		return err
	}
	a.Commands = projectedCommands(a.Skills, a.Commands)
	return nil
}

// Antigravity exposes skills and plugin commands in the same namespace.
// Filter commands in place for both projection and doctor. Unlike an
// adapter's plan, doctor can see resources from several repositories.
func projectedCommands(skills, commands []config.NamedResource) []config.NamedResource {
	skillRepo := make(map[string]string, len(skills))
	for _, s := range skills {
		skillRepo[s.Name] = s.Repo
	}
	kept := commands[:0]
	for _, cmd := range commands {
		if repo, ok := skillRepo[cmd.Name]; !ok || repo != cmd.Repo {
			kept = append(kept, cmd)
		}
	}
	return kept
}

// Plan diffs the desired Antigravity files against disk and state.
func (a *Adapter) Plan(c *config.Config, st *state.State) (adapter.ChangeSet, error) {
	if err := a.expand(c); err != nil {
		return adapter.ChangeSet{}, fmt.Errorf("%w: %w", adapter.ErrInvalidPlan, err)
	}
	cs := adapter.ChangeSet{Tool: a.Name()}

	userDoc, err := jsonutil.Standardize(nil)
	if err != nil {
		return adapter.ChangeSet{}, fmt.Errorf("%w: %w", adapter.ErrUnavailable, err)
	}
	if a.global() {
		if userDoc, err = baseadapter.ReadStandardizedJSON(a.settingsFile()); err != nil {
			return adapter.ChangeSet{}, fmt.Errorf("%w: %w", adapter.ErrUnavailable, err)
		}
	}
	settings, codec := a.desiredSettings(c), a.settingsCodec(st)
	if err := codec.ExcludeUserSettings(userDoc, settings); err != nil {
		return adapter.ChangeSet{}, fmt.Errorf("%w: %w", adapter.ErrUnavailable, err)
	}
	settingChanges, err := structproj.Project(Tool, cliSetting, settings, userDoc, st, codec, settingDocPath)
	if err != nil {
		return adapter.ChangeSet{}, fmt.Errorf("%w: %w", adapter.ErrUnavailable, err)
	}
	cs.Changes = append(cs.Changes, settingChanges...)
	for _, k := range st.Keys(Tool) {
		if strings.HasPrefix(k, "setting.") {
			cs.Changes = append(cs.Changes, adapter.Change{Action: adapter.ActionDelete, Key: k, Old: adapter.SecretRedaction, Cause: adapter.CauseRemove})
		}
	}

	desiredPlugin := a.desiredPlugin(c)
	for k, want := range desiredPlugin {
		dst := pluginFilePath(a.ProjectRoot, k)
		wantHash := copyfile.Hash([]byte(want))
		entry, recorded := st.Get(Tool, k)
		got, err := a.pluginHash(st, k, want)
		if err != nil {
			return adapter.ChangeSet{}, err
		}
		switch {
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
		if !strings.HasPrefix(k, "projplugin.") {
			continue
		}
		if _, keep := desiredPlugin[k]; !keep {
			if _, err := a.pluginHash(st, k, ""); err != nil {
				return adapter.ChangeSet{}, err
			}
			cs.Changes = append(cs.Changes, adapter.Change{Action: adapter.ActionDelete, Key: k, Old: pluginFilePath(a.ProjectRoot, k), Cause: adapter.CauseRemove})
		}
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
			return adapter.ChangeSet{}, fmt.Errorf("%w: antigravity: %s exists and is not a homonto-managed copy-mode subagent; not overwriting", adapter.ErrOwnership, op.Dst)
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
		got, err := structproj.Observe(Tool, cliSetting, doc, st, a.settingsCodec(st), settingDocPath)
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
	if err := a.expand(cfg); err != nil {
		return err
	}
	desiredPlugin := a.desiredPlugin(cfg)
	pluginChanges := baseadapter.FilterChanges(cs.Changes, "projplugin.")
	for _, c := range pluginChanges {
		want := desiredPlugin[c.Key]
		if (c.Action == adapter.ActionDelete) != (want == "") {
			return fmt.Errorf("antigravity: stale plan for %s", c.Key)
		}
		got, err := a.pluginHash(st, c.Key, want)
		if err != nil {
			return err
		}
		if c.Action == adapter.ActionAdopt && got != copyfile.Hash([]byte(want)) {
			return fmt.Errorf("antigravity: %s changed before adoption", c.Key)
		}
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
		changes := baseadapter.FilterChanges(cs.Changes, prefix)
		deletedCommandDirs := map[string]bool{}
		if prefix == "command." {
			// A fallback path is only a guess. Clean up the directory only
			// when ApplyState is about to remove our SKILL.md from it.
			remember := func(dst string) {
				if filepath.Base(dst) == "SKILL.md" && link.IsManaged(dst, roots...) {
					deletedCommandDirs[filepath.Dir(dst)] = true
				}
			}
			for _, c := range changes {
				if c.Action != adapter.ActionDelete {
					continue
				}
				if e, ok := st.Get(Tool, c.Key); ok {
					if d, found := fileproj.RecordedDst(e.Desired); found {
						remember(d)
					}
				}
				name := strings.TrimPrefix(c.Key, prefix)
				remember(filepath.Join(dir("user"), name, "SKILL.md"))
				remember(filepath.Join(dir("project"), name, "SKILL.md"))
			}
		}
		if err := fileproj.ApplyState(Tool, changes, st, roots, func(k string) []string {
			name := strings.TrimPrefix(k, prefix)
			switch prefix {
			case "command.":
				name = filepath.Join(name, "SKILL.md")
			case "subagent.":
				name += ".md"
			}
			return []string{filepath.Join(dir("user"), name), filepath.Join(dir("project"), name)}
		}); err != nil {
			return err
		}
		for d := range deletedCommandDirs {
			if info, err := os.Lstat(d); err == nil && info.IsDir() {
				_ = os.Remove(d) // Only remove an empty directory.
			}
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
			return fmt.Errorf("%w: antigravity: %s exists and is not a homonto-managed copy-mode subagent; not overwriting", adapter.ErrOwnership, op.Dst)
		}
	}

	doc, changed, err := structproj.Apply(Tool, cliSetting, baseadapter.FilterChanges(cs.Changes, cliSetting), userDoc, a.settingsCodec(st), res, st, settingDocPath)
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

	// Retire legacy state only; neither settings file is ours to prune for it.
	for _, c := range baseadapter.FilterChanges(cs.Changes, "setting.") {
		if c.Action == adapter.ActionDelete {
			st.Delete(Tool, c.Key)
		}
	}
	for _, c := range pluginChanges {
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
	if err := a.expand(c); err != nil {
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
		add("setting", strings.TrimPrefix(k, cliSetting), k, a.settingsFile())
	}
	for k := range a.desiredPlugin(c) {
		add(adapter.ProjectPluginKind, strings.TrimPrefix(k, "projplugin."), k, pluginFilePath(a.ProjectRoot, k))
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
		key := "mcpServers." + RuntimeServer
		expected, _, expectedErr := codec.Get([]byte(want), key)
		got, present, err := codec.Get(doc, key)
		switch {
		case err != nil:
			out = append(out, fmt.Sprintf("warn: antigravity: runtime MCP server: %s: %v", path, err))
		case !present:
			out = append(out, fmt.Sprintf("warn: antigravity: runtime MCP server %q is not registered in %s (run `homonto apply`)", RuntimeServer, path))
		case expectedErr == nil && codec.Canonical(got) == codec.Canonical(expected):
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

func (a *Adapter) SnapshotEffect(key string) adapter.Effect {
	if strings.HasPrefix(key, cliSetting) {
		return adapter.StructuredEffect
	}
	if pluginFilePath(a.ProjectRoot, key) != "" {
		return adapter.FileEffect
	}
	return adapter.CommonEffect(key)
}
