//go:build compat

package compat

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// trust marks the repository as trusted, as the user does on first start;
// until then Claude Code keeps the project's MCP server pending.
func (h *harness) trust() {
	h.t.Helper()
	data, _ := json.Marshal(map[string]any{"projects": map[string]any{
		h.repo: map[string]any{"hasTrustDialogAccepted": true, "hasCompletedProjectOnboarding": true},
	}})
	if err := os.WriteFile(filepath.Join(h.home, ".claude.json"), data, 0o600); err != nil {
		h.t.Fatal(err)
	}
}

func TestClaudeCodeLoadsTheProjectionAndRuntime(t *testing.T) {
	const tool = "mcp__homonto__homonto_status"
	h := setup(t, "claude", statusCall(tool))
	h.trust()

	out := h.must("claude", "-p", "COMPAT: report the workflow status", "--output-format", "stream-json", "--verbose")
	var init struct {
		Agents        []string `json:"agents"`
		Skills        []string `json:"skills"`
		SlashCommands []string `json:"slash_commands"`
		MCPServers    []struct {
			Name, Status string
		} `json:"mcp_servers"`
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, `"subtype":"init"`) {
			if err := json.Unmarshal([]byte(line), &init); err != nil {
				t.Fatalf("init event: %v\n%s", err, line)
			}
		}
	}
	requireAll(t, "Claude Code's agents", init.Agents, "homonto", "to-implementer", "to-reviewer", "h-review")
	requireAll(t, "Claude Code's skills", init.Skills, "homonto", "to", "to-plan", "h-review-pr")
	requireAll(t, "Claude Code's commands", init.SlashCommands, "to", "to-plan", "h-review-pr")
	servers := map[string]string{}
	for _, s := range init.MCPServers {
		servers[s.Name] = s.Status
	}
	if servers["homonto"] != "connected" {
		t.Errorf("the homonto MCP server is %q, want connected: %v", servers["homonto"], init.MCPServers)
	}

	req := h.model.lastWithTool(tool)
	if req == nil {
		t.Fatalf("the runtime's tools never reached the model; output:\n%s", out)
	}
	requireAll(t, "the coordinator's tools", toolNames(req), tool, "mcp__homonto__homonto_handoff", "mcp__homonto__homonto_github_draft")
	body, _ := json.Marshal(req)
	if !strings.Contains(string(body), change) {
		t.Errorf("the hooks' workflow context did not reach the model: no %q in the request", change)
	}
	if result := h.model.toolResult(); !strings.Contains(result, change) {
		t.Errorf("homonto_status did not run in the MCP server: tool result %q\n%s", result, fmt.Sprint(out))
	}
}

// The coordinator dispatches a worker in the foreground; the worker's own
// requests never offer homonto's runtime tools, so it cannot call them (S7,
// ADR 0099; the hook refuses such a call as well).
func TestClaudeCodeKeepsTheRuntimeToolsFromWorkers(t *testing.T) {
	const marker = "COMPAT-WORKER"
	const tool = "mcp__homonto__homonto_status"
	h := setup(t, "claude", func(req map[string]any) answer {
		body, _ := json.Marshal(req["messages"])
		worker := strings.Contains(string(body), marker) && !strings.Contains(string(body), `"name":"Task"`) && !strings.Contains(string(body), `"name":"Agent"`)
		switch {
		case worker && hasToolResult(req):
			return answer{text: "worker done"}
		case worker && offers(req, tool):
			return answer{tool: tool, input: map[string]any{}}
		case worker:
			return answer{text: "worker done"}
		case hasToolResult(req):
			return answer{text: "DONE"}
		case offers(req, "Task"):
			return answer{tool: "Task", input: map[string]any{"subagent_type": "to-explorer", "description": "probe", "prompt": marker + ": look around", "run_in_background": false}}
		case offers(req, "Agent"):
			return answer{tool: "Agent", input: map[string]any{"subagent_type": "to-explorer", "description": "probe", "prompt": marker + ": look around", "run_in_background": false}}
		}
		return answer{text: "ok"}
	})
	h.trust()
	out := h.must("claude", "-p", "COMPAT: dispatch a worker", "--output-format", "stream-json", "--verbose")
	var workers int
	h.model.mu.Lock()
	requests := append([]map[string]any(nil), h.model.requests...)
	h.model.mu.Unlock()
	for _, req := range requests {
		body, _ := json.Marshal(req["messages"])
		if !strings.Contains(string(body), marker) || strings.Contains(string(body), `"name":"Task"`) || strings.Contains(string(body), `"name":"Agent"`) {
			continue // not the worker's own conversation
		}
		workers++
		for _, name := range toolNames(req) {
			if strings.HasPrefix(name, "mcp__homonto__") {
				t.Errorf("the worker was offered %s", name)
			}
		}
	}
	if workers == 0 {
		t.Fatalf("the worker never reached the model\n%s", out)
	}
	if result := h.model.toolResult(); strings.Contains(result, `\"changes\"`) {
		t.Fatalf("a worker ran homonto_status: %s", result)
	}
}
