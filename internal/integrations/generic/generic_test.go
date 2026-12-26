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

	a := New(home, filepath.Join(root, ".homonto", "content")).WithProjectRoot(root).WithCatalogRoot(catRoot).WithConfigPath(cfgPath)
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
