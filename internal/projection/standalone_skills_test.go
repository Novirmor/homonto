package projection

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/plan"
)

func TestStandaloneSkillsInstallWithoutWorkflow(t *testing.T) {
	ctx := context.Background()
	home, repo := t.TempDir(), t.TempDir()
	cfgPath := filepath.Join(repo, "homonto.toml")
	const cfg = `
[skills.handoff]
source = "builtin:handoff"
scope = "project"
[skills.grilling]
source = "builtin:grilling"
scope = "project"
`
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	// The convention is user-authored context, not a managed resource.
	userContext := map[string]string{
		"AGENTS.md":                    "Project context: docs/agents/issue-tracker.md\n",
		"docs/agents/issue-tracker.md": "Tickets live under tickets/ as Markdown files.\n",
		"docs/agents/domain.md":        "Use the project glossary.\n",
		"docs/agents/triage-labels.md": "Labels: ready, needs-input.\n",
	}
	for name, body := range userContext {
		path := filepath.Join(repo, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	build := func() *Projector {
		t.Helper()
		p, err := Build(ctx, cfgPath, home, "homonto")
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := build()
	if len(p.Cfg.Packages) != 0 || p.Cfg.WorkflowContextEnabled() {
		t.Fatal("standalone skills enabled a package or workflow context")
	}
	if err := p.Apply(ctx, mustPlan(t, p)); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"handoff", "grilling"} {
		data, err := os.ReadFile(filepath.Join(repo, ".opencode", "skills", name, "SKILL.md"))
		if err != nil {
			t.Fatalf("skill %s not installed: %v", name, err)
		}
		for _, reference := range []string{"docs/agents/domain.md", "docs/agents/issue-tracker.md"} {
			if !strings.Contains(string(data), reference) {
				t.Errorf("skill %s lacks portable context reference %s", name, reference)
			}
		}
	}
	for _, path := range []string{
		filepath.Join(repo, ".opencode", "skills", "homonto"),
		filepath.Join(repo, ".opencode", "agent", "homonto.md"),
		p.workflowContext().Destination(),
	} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("unexpected workflow dependency at %s: %v", path, err)
		}
	}
	if next := mustPlan(t, build()); plan.HasChanges(next) {
		t.Fatalf("standalone installation did not converge: %s", plan.Render(next))
	}
	if err := os.WriteFile(cfgPath, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	p = build()
	if err := p.Apply(ctx, mustPlan(t, p)); err != nil {
		t.Fatal(err)
	}
	for name, want := range userContext {
		if data, err := os.ReadFile(filepath.Join(repo, name)); err != nil || string(data) != want {
			t.Errorf("user context %s was modified or removed: %v", name, err)
		}
	}
}
