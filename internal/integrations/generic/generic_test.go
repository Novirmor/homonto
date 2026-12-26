package generic

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/adapter"
	"github.com/Novirmor/homonto/internal/config"
	"github.com/Novirmor/homonto/internal/state"
)

func TestGenericRulesFollowUserScope(t *testing.T) {
	t.Parallel()
	home, root := t.TempDir(), t.TempDir()
	path := filepath.Join(root, "homonto.toml")
	if err := os.WriteFile(path, []byte(`harnesses = ["generic"]
[settings.generic]
preset = "pi"
[engines.to]
source = "builtin:to"
scope = "user"
`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	catalog := filepath.Join(root, ".homonto", "catalog")
	a := New(home, filepath.Join(root, ".homonto", "content")).WithProjectRoot(root).
		WithCatalogRoot(filepath.Join(catalog, "skills")).
		WithCommandCatalogRoot(filepath.Join(catalog, "commands")).
		WithSubagentCatalogRoot(filepath.Join(catalog, "subagents"))
	st := &state.State{Managed: map[string]map[string]state.Entry{}}
	cs, err := a.Plan(cfg, st)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Apply(cfg, cs, nil, st); err != nil {
		t.Fatal(err)
	}
	rules, err := os.ReadFile(filepath.Join(root, ".pi", "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"agents/homonto.md", "commands", "skills"} {
		want := filepath.ToSlash(filepath.Join(home, ".config", "homonto", "generic", path))
		if !strings.Contains(string(rules), "`"+want+"`") {
			t.Errorf("missing installed path %q in %s", want, rules)
		}
	}
}

func TestGenericAdapterPiPresetAndIdempotency(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	root := t.TempDir()
	catRoot := filepath.Join(root, ".homonto", "catalog", "skills")
	if err := os.MkdirAll(filepath.Join(catRoot, "handoff"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(catRoot, "handoff", "SKILL.md"), []byte("---\nname: handoff\ndescription: Handoff\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfgPath := filepath.Join(root, "homonto.toml")
	cfgData := `
harnesses = ["generic"]

[settings.generic]
preset = "pi"

[skills.handoff]
source = "builtin:handoff"
scope = "project"

[engines.to]
source = "builtin:to"
scope = "project"
`
	if err := os.WriteFile(cfgPath, []byte(cfgData), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}

	a := New(home, filepath.Join(root, ".homonto", "content")).WithProjectRoot(root).WithCatalogRoot(catRoot).
		WithCommandCatalogRoot(filepath.Join(root, ".homonto", "catalog", "commands")).
		WithSubagentCatalogRoot(filepath.Join(root, ".homonto", "catalog", "subagents")).WithConfigPath(cfgPath)
	st := &state.State{Managed: map[string]map[string]state.Entry{}}
	cs, err := a.Plan(cfg, st)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Apply(cfg, cs, nil, st); err != nil {
		t.Fatal(err)
	}

	for _, rel := range []string{
		".pi/skills/handoff/SKILL.md",
		".pi/mcp.json",
		".pi/hooks.json",
		".pi/AGENTS.md",
	} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("expected projected file %s: %v", rel, err)
		}
	}
	mcpData, err := os.ReadFile(filepath.Join(root, ".pi", "mcp.json"))
	if err != nil || !strings.Contains(string(mcpData), `"--harness",`) || !strings.Contains(string(mcpData), `"generic"`) {
		t.Fatalf("unexpected mcp.json:\n%s (%v)", mcpData, err)
	}

	cs2, err := a.Plan(cfg, st)
	if err != nil {
		t.Fatal(err)
	}
	if len(cs2.Changes) != 0 {
		t.Fatalf("expected clean second plan, got %+v", cs2.Changes)
	}

	cfg.Settings.Generic = nil
	oldHooks := filepath.Join(root, ".pi", "hooks.json")
	original, err := os.ReadFile(oldHooks)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldHooks, []byte("user edit"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Plan(cfg, st); err == nil {
		t.Error("moving the layout must surface edits at the previous destination")
	}
	if err := os.WriteFile(oldHooks, original, 0o644); err != nil {
		t.Fatal(err)
	}
	move, err := a.Plan(cfg, st)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Apply(cfg, move, nil, st); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"skills/handoff", "mcp.json", "hooks.json", "AGENTS.md", "agents/homonto.md", "prompts/to.md"} {
		if _, err := os.Lstat(filepath.Join(root, ".pi", rel)); !os.IsNotExist(err) {
			t.Errorf("stale .pi/%s: %v", rel, err)
		}
		if _, err := os.Lstat(filepath.Join(root, ".agents", strings.Replace(rel, "prompts/", "commands/", 1))); err != nil {
			t.Error(err)
		}
	}
	if again, err := a.Plan(cfg, st); err != nil || len(again.Changes) != 0 {
		t.Fatalf("plan after move: %+v, %v", again, err)
	}
}

func TestGenericAdapterProtectsForeignFiles(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".agents", "mcp.json"), []byte(`{"user":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(root, "homonto.toml")
	if err := os.WriteFile(cfgPath, []byte("harnesses = [\"generic\"]\n\n[engines.to]\nsource = \"builtin:to\"\nscope = \"project\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	a := New(home, filepath.Join(root, "content")).WithProjectRoot(root).WithConfigPath(cfgPath)
	if _, err := a.Plan(cfg, &state.State{}); err == nil || !strings.Contains(err.Error(), "foreign or locally edited") {
		t.Fatalf("expected foreign file protection error, got %v", err)
	}
	var _ adapter.Adapter = a
}
