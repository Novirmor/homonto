//go:build compat

package compat

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/test/harness"
)

const plugin = ".agents/plugins/homonto"

func antigravityFixture(t *testing.T) *lane {
	t.Helper()
	h := &lane{Home: harness.New(t, "")}
	applyFixture(h, "antigravity")
	return h
}

func TestAntigravityValidatesPlugin(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("agy"); err != nil {
		t.Skip("agy binary not on PATH; skipping Antigravity live compat check")
	}
	h := antigravityFixture(t)
	t.Log(h.Must("agy", "--version"))
	report := h.Must("agy", "plugin", "validate", plugin, "--json")
	var checked struct {
		Components map[string]int
		Findings   []struct{ Severity, Message string }
	}
	if err := json.Unmarshal([]byte(report), &checked); err != nil {
		t.Fatal(err)
	}
	for key, min := range map[string]int{"agents": len(agents), "skills": 1, "hooks": 2, "mcpServers": 1, "rules": 1} {
		if checked.Components[key] < min {
			t.Fatalf("agy did not load %s: %s", key, report)
		}
	}
	for _, finding := range checked.Findings {
		// Command Markdown inherits its skill name from the directory.
		if finding.Severity != "note" && !strings.HasPrefix(finding.Message, "no name in the frontmatter:") {
			t.Fatalf("agy: %s", finding.Message)
		}
	}
	if _, err := os.Stat(filepath.Join(h.Repo, ".agents/skills/expert-database/SKILL.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(h.Repo, plugin, "skills/to-bypass/SKILL.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(h.Repo, plugin, "skills/to/SKILL.md")); !os.IsNotExist(err) {
		t.Fatalf("expected shadowed command skill to/SKILL.md to be omitted, got err=%v", err)
	}
}

// Exercise the projected commands even on machines without the agy CLI.
func TestAntigravityRelaysStatus(t *testing.T) {
	t.Parallel()
	h := antigravityFixture(t)
	var config struct {
		MCPServers map[string]struct {
			Command string
			Args    []string
		}
	}
	if err := json.Unmarshal([]byte(h.Read(plugin+"/mcp_config.json")), &config); err != nil {
		t.Fatal(err)
	}
	mcp := config.MCPServers["homonto"]
	cmd := exec.CommandContext(t.Context(), filepath.Join(harness.Binaries(t), mcp.Command), mcp.Args...)
	cmd.Dir, cmd.Env = h.Repo, h.Env
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = in.Close(); _ = cmd.Wait() }()
	sc := bufio.NewScanner(out)
	send := func(id int, method string, params any) string {
		t.Helper()
		if err := json.NewEncoder(in).Encode(map[string]any{"id": id, "jsonrpc": "2.0", "method": method, "params": params}); err != nil {
			t.Fatal(err)
		}
		if !sc.Scan() {
			t.Fatalf("missing MCP reply: %v", sc.Err())
		}
		return sc.Text()
	}
	if got := send(1, "tools/list", map[string]any{}); !strings.Contains(got, "homonto_status") {
		t.Fatal(got)
	}
	var hooks map[string]struct {
		PreToolUse []struct{ Hooks []struct{ Command string } }
	}
	if err := json.Unmarshal([]byte(h.Read(plugin+"/hooks.json")), &hooks); err != nil {
		t.Fatal(err)
	}
	hook := exec.CommandContext(t.Context(), "sh", "-c", hooks["homonto-policy"].PreToolUse[0].Hooks[0].Command)
	hook.Dir, hook.Env = h.Repo, h.Env
	hook.Stdin = strings.NewReader(`{"conversationId":"c","rootConversationId":"c","hookEventName":"PreToolUse","toolCall":{"id":"tc","name":"call_mcp_tool","args":{"ServerName":"homonto","ToolName":"homonto_status","Arguments":{}}}}`)
	reply, err := hook.CombinedOutput()
	if err != nil {
		t.Fatalf("hook: %v: %s", err, reply)
	}
	var decision struct {
		Decision  string
		Overwrite struct{ Arguments map[string]any }
	}
	if err := json.Unmarshal(reply, &decision); err != nil || decision.Decision != "allow" {
		t.Fatalf("hook: %v: %s", err, reply)
	}
	if got := send(2, "tools/call", map[string]any{"name": "homonto_status", "arguments": decision.Overwrite.Arguments}); !strings.Contains(got, change) {
		t.Fatalf("status: %s", got)
	}
}
