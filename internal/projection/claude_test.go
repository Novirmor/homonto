package projection

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/agentfm"
)

func writeClaudeConfig(t *testing.T, repo, body string) string {
	t.Helper()
	cfgPath := filepath.Join(repo, "homonto.toml")
	if err := os.WriteFile(cfgPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return cfgPath
}

func readJSONFile(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return v
}

// A config that targets Claude Code alone projects the engine's skills,
// commands and rendered agents into .claude/, binds the runtime (hooks,
// coordinator permissions, the homonto MCP server), and leaves OpenCode's
// files untouched.
func TestClaudeProjectsEngineAndRuntime(t *testing.T) {
	ctx := context.Background()
	home, repo := t.TempDir(), t.TempDir()
	cfgPath := writeClaudeConfig(t, repo, `
harnesses = ["claude"]

[workflows.h]
source = "builtin:h"
scope = "project"

[engines.to]
source = "builtin:to"
scope = "project"

[settings.claude]
model = "sonnet"

[subagents.to-reviewer.claude]
model = "opus"
`)
	p, err := Build(ctx, cfgPath, home, "homonto")
	if err != nil {
		t.Fatal(err)
	}
	if names := p.adapterTools(); !slices.Equal(names, []string{"claude"}) {
		t.Fatalf("active harnesses = %v, want only claude", names)
	}
	if err := p.Apply(ctx, mustPlan(t, p)); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		".claude/skills/to/SKILL.md", ".claude/skills/homonto/SKILL.md", ".claude/skills/h-review-pr/SKILL.md",
		".claude/commands/to.md", ".claude/commands/h-review-pr.md",
		".claude/agents/homonto.md", ".claude/agents/to-reviewer.md", ".claude/agents/to-implementer.md",
	} {
		if _, err := os.Stat(filepath.Join(repo, rel)); err != nil {
			t.Errorf("missing %s: %v", rel, err)
		}
	}
	if _, err := os.Stat(filepath.Join(repo, ".opencode")); !os.IsNotExist(err) {
		t.Fatalf("a Claude-only config must not touch .opencode: %v", err)
	}

	reviewer, err := os.ReadFile(filepath.Join(repo, ".claude/agents/to-reviewer.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(reviewer), `model: "opus"`) || !strings.Contains(string(reviewer), "mcp__homonto") || strings.Contains(string(reviewer), "permission:") {
		t.Fatalf("reviewer not rendered for Claude Code:\n%s", reviewer)
	}
	implementer, err := os.ReadFile(filepath.Join(repo, ".claude/agents/to-implementer.md"))
	if err != nil {
		t.Fatal(err)
	}
	policy, ok, err := agentfm.ClaudePolicyOf(implementer)
	if err != nil || !ok || len(policy.EditDeny) == 0 || !strings.HasPrefix(policy.EditDeny[0], repo) {
		t.Fatalf("a writer must carry its record edit denies: %+v ok=%v err=%v\n%s", policy, ok, err, implementer)
	}

	if got := readJSONFile(t, filepath.Join(home, ".claude", "settings.json"))["model"]; got != "sonnet" {
		t.Fatalf("user settings model = %v", got)
	}
	settings := readJSONFile(t, filepath.Join(repo, ".claude", "settings.json"))
	if settings["agent"] != "homonto" {
		t.Fatalf("the session must run as the coordinator: %v", settings["agent"])
	}
	hooks, _ := settings["hooks"].(map[string]any)
	for _, event := range []string{"PreToolUse", "SessionStart", "PostToolUse", "PermissionRequest", "SubagentStop", "SessionEnd"} {
		if hooks[event] == nil {
			t.Errorf("hook %s missing", event)
		}
	}
	pre, _ := json.Marshal(hooks["PreToolUse"])
	if !strings.Contains(string(pre), "homonto runtime hook --config '"+cfgPath+"'") || !strings.Contains(string(pre), "--coordinator 'homonto'") {
		t.Fatalf("PreToolUse hook command: %s", pre)
	}
	perms, _ := json.Marshal(settings["permissions"])
	for _, want := range []string{"mcp__homonto__homonto_status", "mcp__homonto__homonto_github_draft", "mcp__homonto__homonto_github_publish", "Bash(homonto runtime:*)"} {
		if !strings.Contains(string(perms), want) {
			t.Errorf("permissions lack %s: %s", want, perms)
		}
	}
	mcp := readJSONFile(t, filepath.Join(repo, ".mcp.json"))
	server, _ := json.Marshal(mcp["mcpServers"].(map[string]any)["homonto"])
	if !strings.Contains(string(server), `"runtime","mcp","--config","`+cfgPath+`","--host","github"`) {
		t.Fatalf("runtime MCP server entry: %s", server)
	}

	// A second plan is clean, and the user's own MCP server survives.
	doc := readJSONFile(t, filepath.Join(repo, ".mcp.json"))
	doc["mcpServers"].(map[string]any)["mine"] = map[string]any{"command": "mine"}
	data, _ := json.Marshal(doc)
	if err := os.WriteFile(filepath.Join(repo, ".mcp.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	p2, err := Build(ctx, cfgPath, home, "homonto")
	if err != nil {
		t.Fatal(err)
	}
	for _, cs := range mustPlan(t, p2) {
		for _, c := range cs.Changes {
			if c.Action != "noop" {
				t.Errorf("second plan not clean: %s %s %s", cs.Tool, c.Action, c.Key)
			}
		}
	}
	if err := p2.Apply(ctx, mustPlan(t, p2)); err != nil {
		t.Fatal(err)
	}
	if readJSONFile(t, filepath.Join(repo, ".mcp.json"))["mcpServers"].(map[string]any)["mine"] == nil {
		t.Fatal("the user's own MCP server was removed")
	}
}

// Dropping Claude Code from the harness list prunes what homonto wrote there.
func TestClaudeRemovalPrunes(t *testing.T) {
	ctx := context.Background()
	home, repo := t.TempDir(), t.TempDir()
	cfgPath := writeClaudeConfig(t, repo, "harnesses = [\"claude\"]\n[engines.to]\nsource = \"builtin:to\"\nscope = \"project\"\n")
	p, err := Build(ctx, cfgPath, home, "homonto")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Apply(ctx, mustPlan(t, p)); err != nil {
		t.Fatal(err)
	}
	writeClaudeConfig(t, repo, "[skills.handoff]\nsource = \"builtin:handoff\"\nscope = \"project\"\n")
	p2, err := Build(ctx, cfgPath, home, "homonto")
	if err != nil {
		t.Fatal(err)
	}
	if names := p2.adapterTools(); !slices.Contains(names, "claude") {
		t.Fatalf("recorded Claude Code state must keep its adapter active for pruning: %v", names)
	}
	if err := p2.Apply(ctx, mustPlan(t, p2)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(repo, ".claude", "agents", "homonto.md")); !os.IsNotExist(err) {
		t.Fatalf("coordinator agent not pruned: %v", err)
	}
	settings := readJSONFile(t, filepath.Join(repo, ".claude", "settings.json"))
	if settings["hooks"] != nil && len(settings["hooks"].(map[string]any)) != 0 || settings["agent"] != nil {
		t.Fatalf("runtime keys not pruned: %v", settings)
	}
	if _, err := os.Stat(filepath.Join(repo, ".opencode", "skills", "handoff")); err != nil {
		t.Fatalf("OpenCode projection: %v", err)
	}
}

func TestClaudeDoctorReportsTheRuntimeServer(t *testing.T) {
	ctx := context.Background()
	home, repo := t.TempDir(), t.TempDir()
	cfgPath := writeClaudeConfig(t, repo, "harnesses = [\"claude\"]\n[engines.to]\nsource = \"builtin:to\"\nscope = \"project\"\n")
	p, err := Build(ctx, cfgPath, home, "homonto")
	if err != nil {
		t.Fatal(err)
	}
	has := func(lines []string, want string) bool {
		for _, l := range lines {
			if strings.Contains(l, want) {
				return true
			}
		}
		return false
	}
	if diag := p.harnessContext().ConfigDiagnostics(); !has(diag, `runtime MCP server "homonto" is not registered`) {
		t.Fatalf("doctor before apply: %v", diag)
	}
	if err := p.Apply(ctx, mustPlan(t, p)); err != nil {
		t.Fatal(err)
	}
	if diag := p.harnessContext().ConfigDiagnostics(); !has(diag, `ok: claude: runtime MCP server "homonto" registered`) {
		t.Fatalf("doctor after apply: %v", diag)
	}
	if w := p.harnessContext().Warnings(); has(w, "experimental") {
		t.Fatalf("Claude Code is no longer experimental (ADR 0097): %v", w)
	}
}

func TestClaudeOwnPlugins(t *testing.T) {
	ctx := context.Background()
	home, repo := t.TempDir(), t.TempDir()
	cfgPath := writeClaudeConfig(t, repo, `harnesses = ["claude"]
[engines.to]
source = "builtin:to"
scope = "project"
[plugins.claude.homonto]
config = { status_line = true, permission_suggestions = true }
[plugins.claude.hud]
`)
	p, err := Build(ctx, cfgPath, home, "homonto")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Apply(ctx, mustPlan(t, p)); err != nil {
		t.Fatal(err)
	}
	settings := readJSONFile(t, filepath.Join(repo, ".claude", "settings.json"))
	if line, _ := json.Marshal(settings["statusLine"]); !strings.Contains(string(line), "homonto runtime statusline") ||
		!strings.Contains(string(line), "--workflow") || !strings.Contains(string(line), "--hud") {
		t.Fatalf("status line: %s", line)
	}
	server, _ := json.Marshal(readJSONFile(t, filepath.Join(repo, ".mcp.json"))["mcpServers"])
	if !strings.Contains(string(server), "--suggest-permissions") {
		t.Fatalf("suggestions not enabled: %s", server)
	}

	writeClaudeConfig(t, repo, "harnesses = [\"claude\"]\n[engines.to]\nsource = \"builtin:to\"\nscope = \"project\"\n[plugins.claude.homonto]\nenabled = false\n")
	p2, err := Build(ctx, cfgPath, home, "homonto")
	if err != nil {
		t.Fatal(err)
	}
	if err := p2.Apply(ctx, mustPlan(t, p2)); err != nil {
		t.Fatal(err)
	}
	settings = readJSONFile(t, filepath.Join(repo, ".claude", "settings.json"))
	hooks, _ := settings["hooks"].(map[string]any)
	if settings["agent"] != nil || settings["statusLine"] != nil || hooks["SessionStart"] != nil || hooks["PreToolUse"] == nil {
		t.Fatalf("a disabled homonto plugin keeps only the policy hook: %v", settings)
	}
	if servers, _ := readJSONFile(t, filepath.Join(repo, ".mcp.json"))["mcpServers"].(map[string]any); servers["homonto"] != nil {
		t.Fatal("a disabled homonto plugin must remove the runtime server")
	}

	// The HUD alone, without any package: only its status line row.
	writeClaudeConfig(t, repo, "harnesses = [\"claude\"]\n[plugins.claude.hud]\n")
	p3, err := Build(ctx, cfgPath, home, "homonto")
	if err != nil {
		t.Fatal(err)
	}
	if err := p3.Apply(ctx, mustPlan(t, p3)); err != nil {
		t.Fatal(err)
	}
	settings = readJSONFile(t, filepath.Join(repo, ".claude", "settings.json"))
	line, _ := json.Marshal(settings["statusLine"])
	if hooks, _ := settings["hooks"].(map[string]any); !strings.Contains(string(line), "--hud") || strings.Contains(string(line), "--workflow") || len(hooks) > 0 {
		t.Fatalf("hud-only settings: %v", settings)
	}
}

func TestClaudeNoSkepticInheritsReviewerModelAndEffort(t *testing.T) {
	root := t.TempDir()
	cfg := writeClaudeConfig(t, root, "harnesses = [\"claude\"]\n[engines.no]\nsource = \"builtin:no\"\nscope = \"project\"\n[subagents.no-reviewer.claude]\nmodel = \"opus\"\neffort = \"high\"\n")
	p, err := Build(context.Background(), cfg, t.TempDir(), "homonto")
	if err != nil {
		t.Fatal(err)
	}
	got := mustSubagentRenderContext(t, p)["claude"].Overrides["no-skeptic"]
	if got.Model != "opus" || got.Effort != "high" {
		t.Fatalf("no-skeptic = %+v", got)
	}
}
