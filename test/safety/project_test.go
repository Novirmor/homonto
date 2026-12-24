package safety

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Novirmor/homonto/internal/projection"
)

// workspace is a project and home that a config was applied to.
type workspace struct {
	repo, home, config string
}

// opencodeModels gives every builtin agent the OpenCode model it requires.
const opencodeModels = `
[subagents.homonto.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.to-explorer.opencode]
model = "anthropic/claude-haiku-5-5"
[subagents.to-implementer.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.to-reviewer.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.to-skeptic.opencode]
model = "anthropic/claude-opus-5-5"
[subagents.h-analyst.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.h-review.opencode]
model = "anthropic/claude-opus-5-5"
`

// bothHarnesses installs to and h for OpenCode and Claude Code.
const bothHarnesses = `
harnesses = ["opencode", "claude"]

[engines.to]
source = "builtin:to"
scope = "project"

[workflows.h]
source = "builtin:h"
scope = "project"
` + opencodeModels

// apply writes files (relative to the repo, or to home with prefix "~/"),
// then applies body as the project's homonto.toml.
func apply(t *testing.T, body string, files map[string]string) workspace {
	t.Helper()
	return applyIn(t, t.TempDir(), body, files)
}

// applyIn is apply with the project at repo.
func applyIn(t *testing.T, repo, body string, files map[string]string) workspace {
	t.Helper()
	w := workspace{repo: repo, home: t.TempDir()}
	w.config = filepath.Join(w.repo, "homonto.toml")
	files["homonto.toml"] = body
	for rel, content := range files {
		path := filepath.Join(w.repo, rel)
		if len(rel) > 2 && rel[:2] == "~/" {
			path = filepath.Join(w.home, rel[2:])
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := applyErr(w); err != nil {
		t.Fatalf("apply: %v", err)
	}
	return w
}

func projectionBuild(w workspace) (*projection.Projector, error) {
	return projection.Build(context.Background(), w.config, w.home, "homonto")
}

func applyErr(w workspace) error {
	p, err := projectionBuild(w)
	if err != nil {
		return err
	}
	sets, err := p.Plan()
	if err != nil {
		return err
	}
	return p.Apply(context.Background(), sets)
}

func (w workspace) read(t *testing.T, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(w.repo, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
