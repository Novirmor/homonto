package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// catalogSubagentTOML installs a builtin subagent whose rendered frontmatter is
// stamped from the per-agent override. %MODEL% is the model declared in
// [subagents.onto-reviewer.opencode].
//
// [settings.opencode].model is pinned explicitly so the projection plan stays
// empty across a model-only change — that is the case this file exists for:
// the projection plan comes out empty, and an empty plan is exactly what the
// CLI used to treat as "nothing to do".
const catalogSubagentTOML = `
[subagents.onto-reviewer]
source = "builtin:onto-reviewer"
scope = "project"
targets = ["opencode"]

[subagents.onto-reviewer.opencode]
model = "%MODEL%"

[settings.opencode]
model = "pinned/explicit-model"
`

func writeCatalogConfig(t *testing.T, repo, model string) string {
	t.Helper()
	cfg := filepath.Join(repo, "homonto.toml")
	body := strings.Replace(catalogSubagentTOML, "%MODEL%", model, 1)
	if err := os.WriteFile(cfg, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestSnapshotDoesNotSilentlyReplaceCopiedAgentOnCatalogRefresh(t *testing.T) {
	home, repo := t.TempDir(), t.TempDir()
	cfg := filepath.Join(repo, "homonto.toml")
	write := func(model string) {
		t.Helper()
		body := `harnesses = ["generic"]
[subagents.to-reviewer]
source = "builtin:to-reviewer"
mode = "copy"
[subagents.to-reviewer.generic]
model = "` + model + `"
`
		if err := os.WriteFile(cfg, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("first")
	if out, err := runCmd(t, home, "", "apply", "--yes", "--config", cfg); err != nil {
		t.Fatalf("first apply: %v\n%s", err, out)
	}
	write("second")
	out, err := runCmd(t, home, "", "apply", "--yes", "--snapshot", "--config", cfg)
	if err == nil || !strings.Contains(err.Error(), "catalog-only refresh") {
		t.Fatalf("expected refusal before any unjournaled change: %v\n%s", err, out)
	}
	data, err := os.ReadFile(filepath.Join(repo, ".agents", "agents", "to-reviewer.md"))
	if err != nil || !strings.Contains(string(data), `model: "first"`) {
		t.Fatalf("expected original agent after refusal: %v", err)
	}
}

func renderedVariant(t *testing.T, repo string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repo, ".homonto", "catalog", "subagents", "onto-reviewer.opencode.md"))
	if err != nil {
		t.Fatalf("read rendered variant: %v", err)
	}
	return string(data)
}

// TestApplyRematerializesCatalogWhenProjectionPlanIsEmpty guards the CLI-level
// half of the stale-render bug. A catalog file's symlink target is name-based,
// so re-rendering a subagent changes no projected value and the projection plan
// comes out EMPTY — and an empty plan used to skip apply entirely ("No changes.
// Everything up to date."), so the engine's materialize never ran and the agent
// stayed frozen at its old model. Deleting the rendered variant has the same
// shape: no plan change, no repair, a dangling link forever.
//
// Both cases must instead run apply, exactly as the HasRemoteResources carve-out
// already does for the identical name-based-target reason.
func TestApplyRematerializesCatalogWhenProjectionPlanIsEmpty(t *testing.T) {
	t.Run("stale render after a model override change", func(t *testing.T) {
		home := t.TempDir()
		repo := t.TempDir()
		cfg := writeCatalogConfig(t, repo, "first/model-a")
		if out, err := runCmd(t, home, "", "apply", "--yes", "--config", cfg); err != nil {
			t.Fatalf("first apply: %v\n%s", err, out)
		}
		if got := renderedVariant(t, repo); !strings.Contains(got, `model: "first/model-a"`) {
			t.Fatalf("first apply did not stamp the override:\n%s", got)
		}

		// Change ONLY the per-agent override. settings.opencode.model is pinned,
		// so no projected value moves: the plan is empty, and the CLI's
		// empty-plan branch alone decides whether apply — and thus the
		// re-render — runs.
		writeCatalogConfig(t, repo, "second/model-b")
		out, err := runCmd(t, home, "", "apply", "--yes", "--config", cfg)
		if err != nil {
			t.Fatalf("second apply: %v\n%s", err, out)
		}
		if strings.Contains(out, "setting.model") {
			t.Fatalf("precondition broken: the plan was not empty, so this no longer tests the empty-plan path:\n%s", out)
		}
		if got := renderedVariant(t, repo); !strings.Contains(got, `model: "second/model-b"`) {
			t.Fatalf("override change did not re-render the agent (CLI skipped apply on an empty plan):\n%s", got)
		}
	})

	t.Run("deleted rendered variant", func(t *testing.T) {
		home := t.TempDir()
		repo := t.TempDir()
		cfg := writeCatalogConfig(t, repo, "first/model-a")
		if out, err := runCmd(t, home, "", "apply", "--yes", "--config", cfg); err != nil {
			t.Fatalf("first apply: %v\n%s", err, out)
		}
		variant := filepath.Join(repo, ".homonto", "catalog", "subagents", "onto-reviewer.opencode.md")
		if err := os.Remove(variant); err != nil {
			t.Fatal(err)
		}
		if out, err := runCmd(t, home, "", "plan", "--config", cfg); err != nil ||
			!strings.Contains(out, "create .homonto/catalog/subagents/onto-reviewer.opencode.md") {
			t.Fatalf("plan must list the missing variant: %v\n%s", err, out)
		}

		out, err := runCmd(t, home, "", "apply", "--yes", "--config", cfg)
		if err != nil {
			t.Fatalf("repair apply: %v\n%s", err, out)
		}
		if _, err := os.Stat(variant); err != nil {
			t.Fatalf("apply left the projected link dangling — variant not restored: %v\n%s", err, out)
		}
	})

	t.Run("a genuinely settled workspace still reports no changes", func(t *testing.T) {
		home := t.TempDir()
		repo := t.TempDir()
		cfg := writeCatalogConfig(t, repo, "first/model-a")
		if out, err := runCmd(t, home, "", "apply", "--yes", "--config", cfg); err != nil {
			t.Fatalf("first apply: %v\n%s", err, out)
		}
		// Nothing changed: the carve-out must not fire, or every apply would
		// re-materialize and the no-op path would never be reachable.
		out, err := runCmd(t, home, "", "apply", "--yes", "--config", cfg)
		if err != nil {
			t.Fatalf("second apply: %v\n%s", err, out)
		}
		if !strings.Contains(out, "No changes. Everything up to date.") {
			t.Fatalf("a settled workspace must report no changes, got:\n%s", out)
		}
	})
}

// plan used to be blind to the empty-plan carve-outs apply acts on: after an
// override change that moves no projected value, plan said "No changes.
// Everything up to date." with exit 0 while apply re-materialized — automation
// gating apply on plan's exit code never repaired the stale catalog.
func TestPlanSurfacesPendingCatalogRematerialization(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	cfg := writeCatalogConfig(t, repo, "first/model-a")
	if out, err := runCmd(t, home, "", "apply", "--yes", "--config", cfg); err != nil {
		t.Fatalf("first apply: %v\n%s", err, out)
	}

	// Change ONLY the per-agent override (settings.opencode.model is pinned, so
	// no projected value moves — the plan is empty).
	writeCatalogConfig(t, repo, "second/model-b")
	out, err := runCmd(t, home, "", "plan", "--config", cfg)
	if err != nil {
		t.Fatalf("plan: %v\n%s", err, out)
	}
	for _, line := range []string{
		"catalog re-materialization pending",
		"update .homonto/catalog/subagents/onto-reviewer.opencode.md",
		`- model: "first/model-a"`, `+ model: "second/model-b"`,
	} {
		if !strings.Contains(out, line) {
			t.Errorf("plan missing %q:\n%s", line, out)
		}
	}
	if strings.Contains(out, "update .homonto/catalog/subagents/onto-reviewer.md") {
		t.Fatalf("plan included the unchanged anchor:\n%s", out)
	}
	if code := Execute([]string{"plan", "--exit-code", "--config", cfg}); code != 2 {
		t.Fatalf("plan --exit-code with a stale catalog = %d, want 2", code)
	}
	if got := renderedVariant(t, repo); !strings.Contains(got, `model: "first/model-a"`) {
		t.Fatalf("plan changed the on-disk variant:\n%s", got)
	}

	// After apply the catalog settles; plan must be quiet again.
	if out, err := runCmd(t, home, "", "apply", "--yes", "--config", cfg); err != nil {
		t.Fatalf("apply: %v\n%s", err, out)
	}
	if code := Execute([]string{"plan", "--exit-code", "--config", cfg}); code != 0 {
		t.Fatalf("plan --exit-code after settling = %d, want 0", code)
	}
}

func TestStatusReportsCatalogErrorsInsteadOfPending(t *testing.T) {
	home, repo := t.TempDir(), t.TempDir()
	cfg := writeCatalogConfig(t, repo, "first/model-a")
	if out, err := runCmd(t, home, "", "apply", "--yes", "--config", cfg); err != nil {
		t.Fatalf("first apply: %v\n%s", err, out)
	}
	dir := filepath.Join(repo, ".homonto", "catalog", "subagents")
	if err := os.Symlink("onto-reviewer.md", filepath.Join(dir, "foreign.md")); err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"text", "json"} {
		out, err := runCmd(t, home, "", "status", "--exit-code", "--output", format, "--config", cfg)
		if err == nil || !strings.Contains(err.Error(), "foreign.md") {
			t.Errorf("%s status must report the catalog conflict: %v\n%s", format, err, out)
		}
	}
}

func TestPlanShowsClaudeEffortChange(t *testing.T) {
	home, repo := t.TempDir(), t.TempDir()
	cfg := filepath.Join(repo, "homonto.toml")
	write := func(extra string) {
		t.Helper()
		if err := os.WriteFile(cfg, []byte(`
harnesses = ["claude"]
[subagents.homonto]
source = "builtin:homonto"
scope = "project"
[subagents.homonto.claude]
model = "sonnet"
`+extra), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("")
	if out, err := runCmd(t, home, "", "apply", "--yes", "--config", cfg); err != nil {
		t.Fatalf("first apply: %v\n%s", err, out)
	}
	write("effort = \"high\"\n")
	out, err := runCmd(t, home, "", "plan", "--config", cfg)
	const variant = ".homonto/catalog/subagents/homonto.claude.md"
	if err != nil || !strings.Contains(out, "update "+variant) || !strings.Contains(out, `+ effort: "high"`) {
		t.Fatalf("Claude plan: %v\n%s", err, out)
	}

	out, err = runCmd(t, home, "", "plan", "--output", "json", "--config", cfg)
	if err != nil {
		t.Fatalf("JSON plan: %v\n%s", err, out)
	}
	var plan struct {
		Changes []json.RawMessage `json:"changes"`
		Catalog struct {
			Pending   bool                `json:"pending"`
			Subagents []map[string]string `json:"subagents"`
		} `json:"catalog"`
	}
	if err := json.Unmarshal([]byte(out), &plan); err != nil {
		t.Fatal(err)
	}
	files := plan.Catalog.Subagents
	if len(plan.Changes) != 0 || !plan.Catalog.Pending || len(files) != 1 ||
		len(files[0]) != 2 || files[0]["action"] != "update" || files[0]["path"] != variant {
		t.Fatalf("wanted only a catalog file action in plan JSON:\n%s", out)
	}
	if code := Execute([]string{"status", "--exit-code", "--config", cfg}); code != 2 {
		t.Fatalf("status --exit-code with pending catalog changes = %d, want 2", code)
	}
}

func TestPlanShowsCatalogFilesAlongsideProjectionChanges(t *testing.T) {
	home, repo := t.TempDir(), t.TempDir()
	cfg := writeCatalogConfig(t, repo, "first/model-a")
	if out, err := runCmd(t, home, "", "apply", "--yes", "--config", cfg); err != nil {
		t.Fatalf("first apply: %v\n%s", err, out)
	}
	next := strings.ReplaceAll(catalogSubagentTOML, "onto-reviewer", "to-reviewer")
	next = strings.ReplaceAll(next, "%MODEL%", "first/model-a")
	if err := os.WriteFile(cfg, []byte(next), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runCmd(t, home, "", "plan", "--config", cfg)
	if err != nil {
		t.Fatalf("plan: %v\n%s", err, out)
	}
	for _, line := range []string{
		"subagent.to-reviewer",
		"create .homonto/catalog/subagents/to-reviewer.opencode.md",
		"delete .homonto/catalog/subagents/onto-reviewer.opencode.md",
	} {
		if !strings.Contains(out, line) {
			t.Errorf("plan missing %q:\n%s", line, out)
		}
	}
	_ = renderedVariant(t, repo)
}
