package projection

import (
	"context"
	"os"
	"path/filepath"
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
		if _, err := os.ReadFile(filepath.Join(repo, ".opencode", "skills", name, "SKILL.md")); err != nil {
			t.Fatalf("skill %s not installed: %v", name, err)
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
}
