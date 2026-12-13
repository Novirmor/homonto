package antigravity

import (
	"os"
	"path/filepath"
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
