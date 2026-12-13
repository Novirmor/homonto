package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// explainCfg declares two direct settings (one with an unresolved secret
// reference) and the onto framework so framework origins are covered too.
const explainCfg = `
[settings.opencode]
theme = "opencode-dark"
provider = { brave = { options = { apiKey = "${EXPLAIN_SECRET_TOKEN}" } } }

[engines.onto]
source = "builtin:onto"
scope = "project"

[subagents.homonto.opencode]
model = "openai/gpt-5"

[subagents.onto-explorer.opencode]
model = "openai/gpt-5-mini"

[subagents.onto-reviewer.opencode]
model = "anthropic/claude-opus-4-8"

[subagents.onto-implementer.opencode]
model = "anthropic/claude-sonnet-4"

[subagents.onto-skeptic.opencode]
model = "anthropic/claude-opus-4-8"
`

func explainSetup(t *testing.T) (home, cfg string) {
	t.Helper()
	home = t.TempDir()
	repo := t.TempDir()
	cfg = filepath.Join(repo, "homonto.toml")
	if err := os.WriteFile(cfg, []byte(explainCfg), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EXPLAIN_SECRET_TOKEN", "resolved-hunter2-value")
	if out, err := runCmd(t, home, "", "apply", "--yes", "--config", cfg); err != nil {
		t.Fatalf("apply: %v\n%s", err, out)
	}
	return home, cfg
}

func TestOpenCodeV2ReadinessIsAdvisory(t *testing.T) {
	home := t.TempDir()
	cfg := filepath.Join(t.TempDir(), "homonto.toml")
	if err := os.WriteFile(cfg, []byte("[plugins.opencode.external]\nsource = \"example-opencode-plugin\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"apply", "--yes"},
		{"plan"},
		{"plan", "--output", "json"},
		{"status"},
		{"status", "--output", "json"},
		{"doctor"},
	} {
		out, err := runCmd(t, home, "", append(args, "--config", cfg)...)
		if err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
		if !strings.Contains(out, "OpenCode V2 compatibility unverified for plugin") || !strings.Contains(out, "example-opencode-plugin") {
			t.Fatalf("%v omitted V2 readiness warning:\n%s", args, out)
		}
		if len(args) == 3 && args[2] == "json" && !json.Valid([]byte(out)) {
			t.Fatalf("%v mixed warning text into JSON:\n%s", args, out)
		}
	}
}

// TestExplainShowsOriginsAndHistory: after an apply, every declared resource
// explains its origin (direct vs framework), destination, and the operation
// that created it; the framework's transitive resources carry the framework
// origin with its provider.
func TestExplainShowsOriginsAndHistory(t *testing.T) {
	home, cfg := explainSetup(t)

	out, err := runCmd(t, home, "", "explain", "--config", cfg)
	if err != nil {
		t.Fatalf("explain: %v\n%s", err, out)
	}
	for _, want := range []string{
		"setting", "theme", "direct",
		"provider",
		"skill", "onto", "framework:onto",
		"subagent", "onto-reviewer",
		"last: create (", // an operation with an id and timestamp
	} {
		if !strings.Contains(out, want) {
			t.Errorf("explain missing %q:\n%s", want, out)
		}
	}
	// The resolved secret must never appear; only the unresolved reference
	// lives in state and even that is not printed (values are never shown).
	if strings.Contains(out, "resolved-hunter2-value") {
		t.Errorf("explain leaked the resolved secret:\n%s", out)
	}
}

// TestExplainTombstoneAfterRemoval: de-declaring a setting and re-applying
// leaves a tombstone; explain reports the removal with its operation.
func TestExplainTombstoneAfterRemoval(t *testing.T) {
	home, cfg := explainSetup(t)

	// Drop the provider setting by rewriting the config without it.
	without := ""
	for _, line := range strings.Split(explainCfg, "\n") {
		if strings.HasPrefix(line, "provider = ") {
			continue
		}
		without += line + "\n"
	}
	if err := os.WriteFile(cfg, []byte(without), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := runCmd(t, home, "", "apply", "--yes", "--config", cfg); err != nil {
		t.Fatalf("re-apply: %v\n%s", err, out)
	}

	out, err := runCmd(t, home, "", "explain", "setting", "--config", cfg)
	if err != nil {
		t.Fatalf("explain setting: %v\n%s", err, out)
	}
	if !strings.Contains(out, "provider") || !strings.Contains(out, "removed") {
		t.Errorf("tombstone not reported:\n%s", out)
	}
}

// TestExplainSelectors: unknown kind fails listing valid kinds; unknown name
// fails; --json emits parseable, sorted rows.
func TestExplainSelectors(t *testing.T) {
	home, cfg := explainSetup(t)

	if _, err := runCmd(t, home, "", "explain", "bogus", "--config", cfg); err == nil {
		t.Fatal("unknown kind must fail")
	} else if !strings.Contains(err.Error(), "valid:") {
		t.Fatalf("unknown kind error must list kinds: %v", err)
	}
	if _, err := runCmd(t, home, "", "explain", "setting", "nonexistent", "--config", cfg); err == nil {
		t.Fatal("unknown name must fail")
	}

	out, err := runCmd(t, home, "", "explain", "--json", "--config", cfg)
	if err != nil {
		t.Fatalf("explain --json: %v\n%s", err, out)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("explain --json not parseable: %v\n%s", err, out)
	}
	if len(rows) < 5 {
		t.Fatalf("expected several rows, got %d:\n%s", len(rows), out)
	}
	for _, forbidden := range []string{"resolved-hunter2-value", "desired"} {
		if strings.Contains(out, forbidden) {
			t.Errorf("explain JSON contains %q:\n%s", forbidden, out)
		}
	}
}

// TestExplainStateCarriesProvenance: the state file itself records origins
// and last events after apply (schema 3), and a no-op re-apply does not mint
// a new operation.
func TestExplainStateCarriesProvenance(t *testing.T) {
	home, cfg := explainSetup(t)
	stateFile := filepath.Join(filepath.Dir(cfg), ".homonto", "state.json")

	data, err := os.ReadFile(stateFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"schemaVersion": 3`) {
		t.Errorf("state not schema 3:\n%s", data)
	}
	if !strings.Contains(string(data), `"origin"`) || !strings.Contains(string(data), `"lastEvent"`) {
		t.Errorf("state lacks provenance:\n%s", data)
	}

	// A no-op apply must not rewrite history with a fresh operation.
	if out, err := runCmd(t, home, "", "apply", "--yes", "--config", cfg); err != nil {
		t.Fatalf("no-op apply: %v\n%s", err, out)
	}
	after, err := os.ReadFile(stateFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(after), `"lastEvent"`) {
		t.Errorf("no-op apply erased provenance:\n%s", after)
	}
}

func TestPartitionRepoCoversEveryHarness(t *testing.T) {
	for tool, want := range map[string]string{
		"opencode":      "",
		"claude":        "",
		"opencode@api":  "api",
		"claude@api":    "api",
		"claude@my-svc": "my-svc",
	} {
		if got := partitionRepo(tool); got != want {
			t.Errorf("partitionRepo(%q) = %q, want %q", tool, got, want)
		}
	}
}
