package projection

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/catalog"
)

const ontoProjectTOML = `
[engines.onto]
source = "builtin:onto"
scope = "project"
targets = ["opencode"]
` + ontoFrameworkModels

func writeToolingConfig(t *testing.T, repo, tooling string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(repo, "homonto.toml"), []byte(ontoProjectTOML+tooling), 0o644); err != nil {
		t.Fatal(err)
	}
}

func dispatcherSidecar(e *Projector) string {
	return filepath.Join(e.CatalogRoot, "onto", filepath.FromSlash(catalog.ToolingReferencePath))
}

// Editing [tooling] leaves the catalog version and every resource byte
// untouched, so without the tooling fingerprint the gate would report "up to
// date" and serve the previous providers forever.
func TestApplyRerendersWhenToolingChanges(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	writeToolingConfig(t, repo, "\n[tooling]\ncode_intel = \"graphify\"\n")

	e := buildEngine(t, home, repo)
	if err := e.Apply(context.Background(), mustPlan(t, e)); err != nil {
		t.Fatalf("first apply: %v", err)
	}
	body, err := os.ReadFile(dispatcherSidecar(e))
	if err != nil {
		t.Fatalf("sidecar missing after first apply: %v", err)
	}
	if !strings.Contains(string(body), "graphify") {
		t.Fatalf("first apply did not render graphify:\n%s", body)
	}

	writeToolingConfig(t, repo, "\n[tooling]\ncode_intel = \"okf\"\n")
	e2 := buildEngine(t, home, repo)
	if err := e2.Apply(context.Background(), mustPlan(t, e2)); err != nil {
		t.Fatalf("second apply: %v", err)
	}
	body, err = os.ReadFile(dispatcherSidecar(e2))
	if err != nil {
		t.Fatalf("sidecar missing after second apply: %v", err)
	}
	if strings.Contains(string(body), "graphify") {
		t.Errorf("stale provider survived a [tooling] edit:\n%s", body)
	}
	if !strings.Contains(string(body), "okf") {
		t.Errorf("second apply did not render okf:\n%s", body)
	}
}

// The directory existing is not enough: a hand-deleted reference would
// otherwise stay missing behind an up-to-date fingerprint.
func TestApplyRestoresDeletedToolingSidecar(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	writeToolingConfig(t, repo, "\n[tooling]\nshell_proxy = \"rtk\"\n")

	e := buildEngine(t, home, repo)
	if err := e.Apply(context.Background(), mustPlan(t, e)); err != nil {
		t.Fatalf("first apply: %v", err)
	}
	sidecar := dispatcherSidecar(e)
	if err := os.Remove(sidecar); err != nil {
		t.Fatalf("remove sidecar: %v", err)
	}

	e2 := buildEngine(t, home, repo)
	if err := e2.Apply(context.Background(), mustPlan(t, e2)); err != nil {
		t.Fatalf("second apply: %v", err)
	}
	if _, err := os.Stat(sidecar); err != nil {
		t.Errorf("deleted tooling reference was not restored: %v", err)
	}
}

// A config with no [tooling] table still gets a reference — one that names no
// provider — so the dispatcher never points at a file that is not there.
func TestApplyWritesSidecarWhenToolingAbsent(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	writeToolingConfig(t, repo, "")

	e := buildEngine(t, home, repo)
	if err := e.Apply(context.Background(), mustPlan(t, e)); err != nil {
		t.Fatalf("apply: %v", err)
	}
	body, err := os.ReadFile(dispatcherSidecar(e))
	if err != nil {
		t.Fatalf("sidecar missing with no [tooling] table: %v", err)
	}
	for _, absent := range []string{"rtk", "graphify", "okf"} {
		if strings.Contains(string(body), absent) {
			t.Errorf("default reference must name no provider, found %q:\n%s", absent, body)
		}
	}
}

func TestApplyWritesToolingSidecarAcrossAllHarnesses(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	cfg := `
harnesses = ["opencode", "claude", "antigravity"]

[engines.onto]
source = "builtin:onto"
scope = "project"

[tooling]
shell_proxy = "rtk"
code_intel = "graphify"
` + ontoFrameworkModels
	if err := os.WriteFile(filepath.Join(repo, "homonto.toml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	e := buildEngine(t, home, repo)
	if err := e.Apply(context.Background(), mustPlan(t, e)); err != nil {
		t.Fatalf("apply: %v", err)
	}

	for _, rel := range []string{
		".opencode/skills/onto/references/tooling.md",
		".claude/skills/onto/references/tooling.md",
		".agents/skills/onto/references/tooling.md",
	} {
		data, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("%s missing: %v", rel, err)
		}
		text := string(data)
		if !strings.Contains(text, "rtk --version") || !strings.Contains(text, "graphify") {
			t.Errorf("%s did not render declared providers:\n%s", rel, text)
		}
	}
}
