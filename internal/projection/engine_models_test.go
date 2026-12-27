package projection

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/test/ocpolicy"
)

func TestSharedEngineModelsProjectAndAllowOverrides(t *testing.T) {
	repo, home := t.TempDir(), t.TempDir()
	doc := `[engines.no]
source = "builtin:no"
scope = "project"
[engines.to]
source = "builtin:to"
scope = "project"
[engines.onto]
source = "builtin:onto"
scope = "project"
[workflows.h]
source = "builtin:h"
scope = "project"
[subagents.engine.explorer.opencode]
model = "provider/explore"
variant = "low"
[subagents.engine.implementer.opencode]
model = "provider/implement"
[subagents.engine.reviewer.opencode]
model = "provider/review"
[subagents.engine.skeptic.opencode]
model = "provider/skeptic"
[subagents.engine.to.explorer.opencode]
variant = "high"
[subagents.homonto.opencode]
model = "provider/coordinator"
[subagents.h-analyst.opencode]
model = "provider/workflow-analyst"
[subagents.h-review.opencode]
model = "provider/workflow-review"
[subagents.to-explorer.opencode]
model = "provider/override"
`
	if err := os.WriteFile(filepath.Join(repo, "homonto.toml"), []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	e := buildEngine(t, home, repo)
	if err := e.Apply(context.Background(), mustPlan(t, e)); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"no-explorer": "provider/explore#low", "no-implementer": "provider/implement",
		"no-reviewer": "provider/review", "no-skeptic": "provider/skeptic",
		"to-explorer": "provider/override#high", "to-implementer": "provider/implement",
		"to-reviewer": "provider/review", "to-skeptic": "provider/skeptic",
		"onto-explorer": "provider/explore#low", "onto-implementer": "provider/implement",
		"onto-reviewer": "provider/review", "onto-skeptic": "provider/skeptic",
		"homonto": "provider/coordinator", "h-analyst": "provider/workflow-analyst", "h-review": "provider/workflow-review",
	} {
		if got := renderedModel(t, e, name+".opencode.md"); got != want {
			t.Errorf("%s model = %q, want %q", name, got, want)
		}
	}
	updated := strings.Replace(doc, "variant = \"low\"", "variant = \"medium\"", 1)
	if err := os.WriteFile(filepath.Join(repo, "homonto.toml"), []byte(updated), 0o600); err != nil {
		t.Fatal(err)
	}
	e2 := buildEngine(t, home, repo)
	if err := e2.Apply(context.Background(), mustPlan(t, e2)); err != nil {
		t.Fatal(err)
	}
	if got := renderedModel(t, e2, "no-explorer.opencode.md"); got != "provider/explore#medium" {
		t.Errorf("updated shared variant = %q", got)
	}
	if got := renderedModel(t, e2, "to-explorer.opencode.md"); got != "provider/override#high" {
		t.Errorf("per-engine variant changed = %q", got)
	}
}

func TestSharedEngineRoleFallbacksProject(t *testing.T) {
	repo, home := t.TempDir(), t.TempDir()
	doc := `[engines.no]
source = "builtin:no"
scope = "project"
[engines.to]
source = "builtin:to"
scope = "project"
[engines.onto]
source = "builtin:onto"
scope = "project"
[subagents.engine.implementer.opencode]
model = "provider/writer"
[subagents.engine.reviewer.opencode]
model = "provider/reviewer"
[subagents.homonto.opencode]
model = "provider/coordinator"
[subagents.to-implementer.opencode]
model = "provider/to-writer"
[subagents.onto-skeptic.opencode]
model = "provider/onto-skeptic"
`
	if err := os.WriteFile(filepath.Join(repo, "homonto.toml"), []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	e := buildEngine(t, home, repo)
	if err := e.Apply(context.Background(), mustPlan(t, e)); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"no-explorer": "provider/writer", "no-skeptic": "provider/reviewer",
		"to-explorer": "provider/to-writer", "to-skeptic": "provider/reviewer",
		"onto-explorer": "provider/writer", "onto-skeptic": "provider/onto-skeptic",
	} {
		if got := renderedModel(t, e, name+".opencode.md"); got != want {
			t.Errorf("%s model = %q, want %q", name, got, want)
		}
	}
}

func TestEngineOnlyCoordinator(t *testing.T) {
	for _, engine := range []string{"to", "onto"} {
		t.Run(engine, func(t *testing.T) {
			root := t.TempDir()
			doc := `harnesses = ["opencode"]
[engines.` + engine + `]
source = "builtin:` + engine + `"
scope = "project"
[subagents.homonto.opencode]
model = "provider/main"
`
			for _, role := range []string{"explorer", "implementer", "reviewer", "skeptic"} {
				doc += "[subagents.engine." + role + ".opencode]\nmodel = 'provider/worker'\n"
			}
			e := expertApply(t, t.TempDir(), root, doc)
			prompt := expertRead(t, filepath.Join(e.SubagentDir(), "homonto.opencode.md"))
			dispatch := ocpolicy.Parse(t, []byte(prompt))["subagent"]
			for _, candidate := range []string{"to", "onto", "no"} {
				want := "deny"
				if candidate == engine {
					want = "allow"
				}
				for _, role := range []string{"explorer", "implementer", "reviewer", "skeptic"} {
					worker := candidate + "-" + role
					if got := dispatch.Match(worker); got != want {
						t.Errorf("dispatch %s: got %s, want %s", worker, got, want)
					}
				}
			}
			for _, absent := range []string{"h-analyst", "h-analysis/SKILL.md", "h-rca", "h-review", "h-resolve-"} {
				if strings.Contains(prompt, absent) {
					t.Errorf("uninstalled workflow reference: %s", absent)
				}
			}
		})
	}
}

func TestEngineWorkflowTargetMatrix(t *testing.T) {
	for _, engine := range []string{"no", "to", "onto"} {
		for _, target := range []string{"absent", "generic", "claude", "disabled"} {
			t.Run(engine+"/"+target, func(t *testing.T) {
				root := t.TempDir()
				doc := `harnesses = ["generic","claude"]
[engines.` + engine + `]
source = "builtin:` + engine + `"
scope = "project"
targets = ["generic"]
`
				host := target
				if target == "disabled" {
					host = "generic"
					doc += "[plugins.generic.homonto]\nenabled = false\n"
				}
				if target != "absent" {
					doc += `[workflows.h]
source = "builtin:h"
scope = "project"
targets = ["` + host + `"]
`
				}
				e := expertApply(t, t.TempDir(), root, doc)
				agents := filepath.Join(root, ".agents", "agents")
				for agent, want := range map[string]bool{engine + "-explorer": true, "h-analyst": host == "generic", "homonto": host == "generic" || engine != "no"} {
					_, err := os.Stat(filepath.Join(agents, agent+".md"))
					if (err == nil) != want || (err != nil && !os.IsNotExist(err)) {
						t.Errorf("%s: want installed=%t, err=%v", agent, want, err)
					}
				}
				mcp, err := os.ReadFile(filepath.Join(root, e.Cfg.GenericLayout().MCPFile))
				if err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
				if strings.Contains(string(mcp), "github") != (target == "generic") {
					t.Errorf("wrong provider selection: %s", mcp)
				}
			})
		}
	}
}
