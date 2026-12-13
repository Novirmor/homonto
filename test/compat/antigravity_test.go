//go:build compat

package compat

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestAntigravityLoadsProjectionAndRuntime(t *testing.T) {
	if _, err := exec.LookPath("agy"); err != nil {
		t.Skip("agy binary not on PATH; skipping Antigravity live compat check")
	}
	h := setup(t, "antigravity", statusCall("homonto_status"))
	for _, rel := range []string{
		".agents/plugins/homonto/plugin.json",
		".agents/plugins/homonto/hooks.json",
		".agents/plugins/homonto/mcp_config.json",
		".agents/plugins/homonto/rules/AGENTS.md",
		".agents/skills/homonto",
	} {
		if _, err := os.Stat(filepath.Join(h.repo, rel)); err != nil {
			t.Fatalf("missing projected Antigravity file %s: %v", rel, err)
		}
	}
}
