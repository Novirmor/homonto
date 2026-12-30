package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Exercise the probes shipped to the harness, including the command-only
// fallback. A catalog-only change doesn't add adapter changes in plan JSON.
func TestHomontoTestProjectedProbes(t *testing.T) {
	home, repo := t.TempDir(), t.TempDir()
	defer setExitCode(exitCode)
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	cfg := filepath.Join(repo, "homonto.toml")
	const config = `
[commands.homonto-test]
source = "builtin:homonto-test"
scope = "project"
[skills.homonto-test]
source = "builtin:homonto-test"
scope = "project"
`
	if err := os.WriteFile(cfg, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := runCmd(t, home, "", "apply", "--yes", "--config", cfg); err != nil {
		t.Fatalf("apply: %v: %s", err, out)
	}
	if err := os.WriteFile(cfg, []byte(config+"\n[tooling]\nshell_proxy = 'rtk'\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	probe := regexp.MustCompile("`homonto (status|doctor|plan|workspace inspect)\\b([^`]*)`")
	for path, required := range map[string][]string{
		"command/homonto-test.md":                       {"status", "doctor", "plan", "workspace inspect"},
		"skills/homonto-test/references/integration.md": {"status", "doctor", "plan"},
		"skills/homonto-test/references/release.md":     {"plan"},
		"skills/homonto-test/references/evals.md":       {"workspace inspect"},
	} {
		data, err := os.ReadFile(filepath.Join(repo, ".opencode", path))
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]bool{}
		for _, match := range probe.FindAllStringSubmatch(string(data), -1) {
			seen[match[1]] = true
			args := append(strings.Fields(match[1]+match[2]), "--config", cfg)
			setExitCode(0)
			out, err := runCmd(t, home, "", args...)
			if err != nil || !json.Valid([]byte(out)) {
				t.Errorf("%s: %s: expected JSON, got %q (%v)", path, match[0], out, err)
				continue
			}
			if match[1] == "plan" && exitCode != 2 {
				t.Errorf("%s: %s exit %d, want 2 for pending catalog regeneration", path, match[0], exitCode)
			}
		}
		for _, name := range required {
			if !seen[name] {
				t.Errorf("%s: missing %s probe", path, name)
			}
		}
	}
}
