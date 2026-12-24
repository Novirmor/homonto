package projection

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
