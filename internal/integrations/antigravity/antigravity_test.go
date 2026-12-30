package antigravity

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/adapter"
	"github.com/Novirmor/homonto/internal/config"
	"github.com/Novirmor/homonto/internal/secret"
	"github.com/Novirmor/homonto/internal/state"
)

func TestAdapterPlanApplyIdempotentAndPrunesPlugin(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	proj := filepath.Join(root, "proj")
	content := filepath.Join(root, "content")
	subCat := filepath.Join(root, "subcat")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(subCat, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subCat, "homonto.antigravity.md"), []byte("---\ndescription: Coord\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{
		Harnesses: []string{config.HarnessAntigravity},
		Packages: map[string]config.Resource{
			"h": {Source: "builtin:h", Scope: "project", Targets: []string{config.HarnessAntigravity}},
		},
		Settings: config.Settings{
			Antigravity: map[string]any{"theme": "dark"},
		},
	}

	a := New(home, content).
		WithProjectRoot(proj).
		WithSubagentCatalogRoot(subCat).
		WithConfigPath(filepath.Join(proj, "homonto.toml"))
	st := &state.State{Managed: map[string]map[string]state.Entry{}}
	res := secret.NewResolver()

	cs, err := a.Plan(cfg, st)
	if err != nil {
		t.Fatal(err)
	}
	if len(cs.Changes) == 0 {
		t.Fatal("expected planned changes")
	}
	if err := a.Apply(cfg, cs, res, st); err != nil {
		t.Fatal(err)
	}

	for _, rel := range []string{
		".agents/plugins/homonto/plugin.json",
		".agents/plugins/homonto/hooks.json",
		".agents/plugins/homonto/mcp_config.json",
		".agents/plugins/homonto/rules/AGENTS.md",
	} {
		if _, err := os.Stat(filepath.Join(proj, rel)); err != nil {
			t.Fatalf("missing projected plugin file %s: %v", rel, err)
		}
	}
	hooksData, err := os.ReadFile(filepath.Join(proj, ".agents/plugins/homonto/hooks.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(hooksData), "--harness antigravity") {
		t.Fatalf("hooks.json missing --harness antigravity:\n%s", hooksData)
	}
	rules, err := os.ReadFile(filepath.Join(proj, ".agents/plugins/homonto/rules/AGENTS.md"))
	if err != nil || !strings.Contains(string(rules), "call `ask_question`") ||
		!strings.Contains(string(rules), "single clarification") || !strings.Contains(string(rules), "`question` object unchanged") {
		t.Fatalf("missing coordinator dialog instructions: %v\n%s", err, rules)
	}

	// Second Plan must have no non-noop changes.
	cs2, err := a.Plan(cfg, st)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cs2.Changes {
		if c.Action != adapter.ActionNoop {
			t.Fatalf("expected idempotent plan, got non-noop %+v", c)
		}
	}

	// Disabling runtime prunes mcp_config.json and rules/AGENTS.md.
	cfg.Plugins.Antigravity = map[string]config.Plugin{
		"homonto": {Source: "homonto", Enabled: boolPtr(false)},
	}
	cs3, err := a.Plan(cfg, st)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Apply(cfg, cs3, res, st); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(proj, ".agents/plugins/homonto/mcp_config.json")); !os.IsNotExist(err) {
		t.Fatalf("expected mcp_config.json to be pruned, got err=%v", err)
	}
}

func boolPtr(v bool) *bool { return &v }

func TestCLIPermissionsMergeAndRetireLegacyOwnership(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	a := New(home, t.TempDir())
	st := &state.State{Managed: map[string]map[string]state.Entry{}}
	cli := filepath.Join(home, ".gemini", "antigravity-cli", "settings.json")
	legacy := filepath.Join(home, ".gemini", "config", "config.json")
	const old = `{"theme":"old"}`
	const shared = "mcp(homonto_homonto/homonto_status)"
	const added = "mcp(homonto_homonto/homonto_handoff)"
	for path, data := range map[string]string{
		legacy: old,
		cli:    `{"theme":"mine","permissions":{"allow":["command(make)","` + shared + `"],"ask":["command(git push)"],"deny":["command(rm)"]}}`,
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	st.Set(Tool, "setting.theme", `"old"`, secret.Hash(`"old"`))
	cfg := &config.Config{Settings: config.Settings{Antigravity: map[string]any{
		"permissions": map[string]any{"allow": []any{shared, added}},
	}}}
	apply := func(want ...string) {
		t.Helper()
		cs, err := a.Plan(cfg, st)
		if err != nil {
			t.Fatal(err)
		}
		if err := a.Apply(cfg, cs, secret.NewResolver(), st); err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Theme       string
			Permissions map[string][]string
		}
		data, err := os.ReadFile(cli)
		if err != nil || json.Unmarshal(data, &doc) != nil || doc.Theme != "mine" ||
			!slices.Equal(doc.Permissions["allow"], want) || !slices.Equal(doc.Permissions["ask"], []string{"command(git push)"}) ||
			!slices.Equal(doc.Permissions["deny"], []string{"command(rm)"}) {
			t.Fatalf("unexpected CLI settings: %s (%v)", data, err)
		}
	}
	apply("command(make)", shared, added)
	if _, ok := st.Get(Tool, "setting.theme"); ok {
		t.Fatal("legacy settings state retained")
	}
	if data, err := os.ReadFile(legacy); err != nil || string(data) != old {
		t.Fatalf("legacy file changed: %s (%v)", data, err)
	}
	observed, err := a.ObserveHashes(st)
	entry, ok := st.Get(Tool, "clisetting.permissions.allow")
	if err != nil || !ok || observed["clisetting.permissions.allow"] != entry.Applied || strings.Contains(entry.Desired, shared) {
		t.Fatalf("incorrect permission ownership: %+v %+v %v", entry, observed, err)
	}
	apply("command(make)", shared, added)
	cfg.Settings.Antigravity = nil
	apply("command(make)", shared)
}

func TestPluginOwnershipAndRuntimeDiagnostics(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	a := New(t.TempDir(), t.TempDir()).WithProjectRoot(root).WithSubagentCatalogRoot(t.TempDir())
	cfg := &config.Config{Packages: map[string]config.Resource{"to": {Source: "builtin:to", Scope: "project", Targets: []string{Tool}}}}
	st := &state.State{Managed: map[string]map[string]state.Entry{}}
	res := secret.NewResolver()
	plan := func() adapter.ChangeSet {
		t.Helper()
		cs, err := a.Plan(cfg, st)
		if err != nil {
			t.Fatal(err)
		}
		return cs
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	hooks := pluginFilePath(root, "projplugin.hooks")
	create := plan()
	const mine = `{"local":true}`
	write(hooks, mine)
	assertConflict := func(cs adapter.ChangeSet) {
		t.Helper()
		if _, err := a.Plan(cfg, st); err == nil || !strings.Contains(err.Error(), hooks) {
			t.Fatalf("expected conflict at %s: %v", hooks, err)
		}
		if err := a.Apply(cfg, cs, res, st); err == nil {
			t.Fatal("applied stale plan")
		}
		if b, err := os.ReadFile(hooks); err != nil || string(b) != mine {
			t.Fatalf("lost local edit: %q, %v", b, err)
		}
	}
	assertConflict(create)
	if err := os.Remove(hooks); err != nil {
		t.Fatal(err)
	}
	if err := a.Apply(cfg, plan(), res, st); err != nil {
		t.Fatal(err)
	}
	look := func(string) (string, error) { return "/bin/homonto", nil }
	if got := a.RuntimeFindings(cfg, look); len(got) != 1 || !strings.HasPrefix(got[0], "ok:") {
		t.Fatal(got)
	}
	mcp := pluginFilePath(root, "projplugin.mcp")
	write(mcp, `{"mcpServers":{"homonto":{"command":"false"}}}`)
	if got := a.RuntimeFindings(cfg, look); len(got) != 1 || !strings.Contains(got[0], "differs") {
		t.Fatal(got)
	}
	write(mcp, a.desiredPlugin(cfg)["projplugin.mcp"])
	cfg.Packages = nil
	prune := plan()
	write(hooks, mine)
	assertConflict(prune)
	if _, ok := st.Get(Tool, "projplugin.hooks"); !ok {
		t.Fatal("lost ownership record on conflict")
	}
}

func TestAntigravityDeduplicatesCommandsShadowedBySkills(t *testing.T) {
	t.Parallel()
	proj := t.TempDir()
	content := t.TempDir()
	cmdCat := t.TempDir()
	for _, name := range []string{"onto", "onto-bypass"} {
		if err := os.WriteFile(filepath.Join(cmdCat, name+".md"), []byte("---\ndescription: "+name+"\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Simulate an older apply that already projected command.onto on disk.
	oldCmdLink := filepath.Join(proj, ".agents", "plugins", "homonto", "skills", "onto", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(oldCmdLink), 0o755); err != nil {
		t.Fatal(err)
	}
	oldTarget := filepath.Join(cmdCat, "onto.md")
	if err := os.Symlink(oldTarget, oldCmdLink); err != nil {
		t.Fatal(err)
	}

	a := New(t.TempDir(), content).WithProjectRoot(proj).WithCatalogRoot(content).WithCommandCatalogRoot(cmdCat).WithSubagentCatalogRoot(t.TempDir())
	st := &state.State{Managed: map[string]map[string]state.Entry{}}
	st.Set(Tool, "command.onto", oldCmdLink+" -> "+oldTarget, "h")
	// A fallback at the other scope can be unrelated user content.
	userFile := filepath.Join(a.CommandsDir("user"), "onto")
	if err := os.MkdirAll(filepath.Dir(userFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(userFile, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(filepath.Join(content, "onto"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(content, "onto", "SKILL.md"), []byte("---\nname: onto\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{
		Skills: map[string]config.Resource{
			"onto": {Source: "builtin:onto", Scope: "project", Targets: []string{Tool}},
		},
		Commands: map[string]config.Resource{
			"onto":        {Source: "builtin:onto", Scope: "project", Targets: []string{Tool}},
			"onto-bypass": {Source: "builtin:onto-bypass", Scope: "project", Targets: []string{Tool}},
		},
	}
	res := secret.NewResolver()
	cs, err := a.Plan(cfg, st)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Apply(cfg, cs, res, st); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Lstat(filepath.Join(proj, ".agents", "skills", "onto")); err != nil {
		t.Fatalf("expected .agents/skills/onto to exist: %v", err)
	}
	cmdLink := filepath.Join(proj, ".agents", "plugins", "homonto", "skills", "onto-bypass", "SKILL.md")
	if _, err := os.Lstat(cmdLink); err != nil {
		t.Fatalf("expected onto-bypass command skill to exist: %v", err)
	}
	if _, err := os.Lstat(filepath.Dir(oldCmdLink)); !os.IsNotExist(err) {
		t.Fatalf("expected shadowed command dir %s to be pruned, got err=%v", filepath.Dir(oldCmdLink), err)
	}
	if data, err := os.ReadFile(userFile); err != nil || string(data) != "mine" {
		t.Fatalf("shadowed command cleanup changed unrelated user file: %q, %v", data, err)
	}
	if _, ok := st.Get(Tool, "command.onto"); ok {
		t.Fatal("expected command.onto to be removed from state")
	}
	for _, r := range a.Describe(cfg) {
		if r.Key == "command.onto" {
			t.Fatalf("expected command.onto to be omitted from Describe: %+v", r)
		}
	}

	ctx := ProjectionContext{adapter.ProjectionContext{
		Cfg: cfg, Home: a.Home, ContentDir: content, ProjectRoot: proj,
		CatalogRoot: content, CommandCatalogRoot: cmdCat,
	}}
	got := strings.Join(ctx.ResourceDiagnostics(), "\n")
	want := "ok: skill \"onto\" linked (antigravity)\nok: command \"onto-bypass\" linked (antigravity)"
	if got != want {
		t.Fatalf("doctor should check only projected resources, got:\n%s", got)
	}
	if err := os.Remove(cmdLink); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(ctx.ResourceDiagnostics(), "\n"); !strings.Contains(got, `warn: command "onto-bypass" content present, not linked for antigravity`) {
		t.Fatalf("doctor did not report the missing command link:\n%s", got)
	}

	// A skill in a different repo does not replace the command here.
	skill := cfg.Skills["onto"]
	skill.Repo = "other"
	cfg.Skills["onto"] = skill
	if got := strings.Join(ctx.ResourceDiagnostics(), "\n"); !strings.Contains(got, `warn: command "onto" content present, not linked for antigravity`) {
		t.Fatalf("doctor hid a command belonging to a different repo:\n%s", got)
	}
}

func TestPluginReadErrorIsHostLocal(t *testing.T) {
	root := t.TempDir()
	// A non-directory ancestor makes Lstat fail even when running as root.
	if err := os.WriteFile(filepath.Join(root, ".agents"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	a := New(t.TempDir(), "content").WithProjectRoot(root)
	if _, err := a.pluginHash(&state.State{}, "projplugin.hooks", ""); !errors.Is(err, adapter.ErrUnavailable) {
		t.Fatalf("plugin I/O failure: %v", err)
	}
}
