package catalog

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Skills, agents and commands run on OpenCode and on Claude Code, so doctrine
// that names one harness's tool or projection path names the other's too
// (ADR 0082, ADR 0095). Harness integrations themselves are exempt.
func TestDoctrineNamesAllHarnesses(t *testing.T) {
	pairs := []struct{ opencode, claude, antigravity string }{
		{"built-in `question`", "AskUserQuestion", "ask_question"},
		{"OpenCode's `task`", "`Agent`", ""},
		{"`.opencode/` links", "`.claude/`", "`.agents/`"},
		{"links under `.opencode/`", "`.claude/`", "`.agents/`"},
	}
	root := filepath.Join("..", "..", "catalog")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "integrations" {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".md") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(data)
		for _, p := range pairs {
			if strings.Contains(text, p.opencode) && !strings.Contains(text, p.claude) {
				t.Errorf("%s names %q without Claude Code's %q", path, p.opencode, p.claude)
			}
			if p.antigravity != "" && strings.Contains(text, p.opencode) && !strings.Contains(text, p.antigravity) {
				t.Errorf("%s names %q without Antigravity's %q", path, p.opencode, p.antigravity)
			}
		}
		if strings.Contains(text, "Config/OpenCode") || strings.Contains(text, "OpenCode draft flow") {
			t.Errorf("%s names OpenCode where the harness is meant", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
