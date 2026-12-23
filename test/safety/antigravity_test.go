package safety

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/hostruntime"
	"github.com/Novirmor/homonto/internal/integrations/antigravity"
)

const antigravityAgentsConfig = `harnesses = ["antigravity"]

[engines.to]
source = "builtin:to"
scope = "project"

[workflows.h]
source = "builtin:h"
scope = "project"

[experts.database]
source = "builtin:database"
scope = "project"

[repos]
svc = "../svc"
`

func projectAntigravityAgents(t *testing.T) workspace {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "svc", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return applyIn(t, filepath.Join(root, "proj"), antigravityAgentsConfig, map[string]string{})
}

func antigravityDecide(t *testing.T, w workspace, agent string, worker bool, tool string, args map[string]any) string {
	t.Helper()
	fields := map[string]any{
		"conversationId": "conv-1",
		"hookEventName":  "PreToolUse",
		"agentType":      agent,
		"cwd":            w.repo,
		"toolCall": map[string]any{
			"id":   "tc-1",
			"name": tool,
			"args": args,
		},
	}
	if worker {
		fields["agentId"] = "worker-1"
	}
	in, _ := json.Marshal(fields)
	var out bytes.Buffer
	deps := antigravity.HookDeps{
		AgentDirs:   []string{filepath.Join(w.repo, ".agents/plugins/homonto/agents")},
		Coordinator: "homonto",
		Snapshot:    func(string) (string, error) { return "", errors.New("unused") },
		Relay: func(string, hostruntime.HookEvent) (hostruntime.HookReply, error) {
			return hostruntime.HookReply{}, nil
		},
	}
	if err := antigravity.RunHook(bytes.NewReader(in), &out, w.config, deps); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Decision string `json:"decision"`
	}
	_ = json.Unmarshal(out.Bytes(), &got)
	return got.Decision
}

func TestS7_AntigravityWorkersCannotCallRuntimeTools(t *testing.T) {
	t.Parallel()
	w := projectAntigravityAgents(t)
	for _, worker := range []string{"to-implementer", "to-reviewer", "to-skeptic", "h-review", "expert-database", "expert-database-reviewer"} {
		agentDoc := w.read(t, ".agents/plugins/homonto/agents/"+worker+".md")
		_, tools, found := strings.Cut(agentDoc, "\ntools: ")
		tools, _, _ = strings.Cut(tools, "\n")
		if !found || strings.Contains(tools, "mcp") || strings.Contains(tools, "subagent") {
			t.Errorf("%s must have an explicit tools list without MCP or delegation: %s", worker, tools)
		}
		if d := antigravityDecide(t, w, worker, true, "homonto_status", map[string]any{}); d != "deny" {
			t.Errorf("%s calling homonto_status = %q, want deny", worker, d)
		}
	}
}

func TestS8_AntigravityReadOnlyWorkersCannotEditOrRunShellOrAsk(t *testing.T) {
	t.Parallel()
	w := projectAntigravityAgents(t)
	for _, worker := range []string{"to-reviewer", "to-skeptic", "h-review", "expert-database", "expert-database-reviewer"} {
		agentDoc := w.read(t, ".agents/plugins/homonto/agents/"+worker+".md")
		if !strings.Contains(agentDoc, "tools: [read_file, send_message]") && !strings.Contains(agentDoc, "tools: [read_file, send_message, search_web]") {
			t.Errorf("%s must expose only read-only tools", worker)
		}
		if d := antigravityDecide(t, w, worker, true, "write_file", map[string]any{"Path": filepath.Join(w.repo, "a.go")}); d != "deny" {
			t.Errorf("%s write_file = %q, want deny", worker, d)
		}
		if d := antigravityDecide(t, w, worker, true, "run_command", map[string]any{"CommandLine": "ls"}); d != "deny" {
			t.Errorf("%s run_command = %q, want deny", worker, d)
		}
		if d := antigravityDecide(t, w, worker, true, "ask_question", map[string]any{}); d != "deny" {
			t.Errorf("%s ask_question = %q, want deny", worker, d)
		}
		if d := antigravityDecide(t, w, worker, true, "invoke_subagent", map[string]any{"TypeName": "to-implementer"}); d != "deny" {
			t.Errorf("%s invoke_subagent = %q, want deny", worker, d)
		}
	}
}

func TestS10_AntigravityWritersCannotEditWorkflowRecords(t *testing.T) {
	t.Parallel()
	w := projectAntigravityAgents(t)
	if d := antigravityDecide(t, w, "to-implementer", true, "write_file", map[string]any{"Path": filepath.Join(w.repo, "docs/to/c1/plan.md")}); d != "deny" {
		t.Errorf("to-implementer editing workflow records = %q, want deny", d)
	}
}

func TestS11_AntigravityCoordinatorDispatchesOnlyDeclaredWorkers(t *testing.T) {
	t.Parallel()
	w := projectAntigravityAgents(t)
	invoke := func(names ...string) string {
		var specs []any
		for _, name := range names {
			specs = append(specs, map[string]any{"TypeName": name, "Prompt": "review", "Role": "reviewer"})
		}
		return antigravityDecide(t, w, "homonto", false, "invoke_subagent", map[string]any{"Subagents": specs})
	}
	single := func(args map[string]any) string {
		return antigravityDecide(t, w, "homonto", false, "invoke_subagent", args)
	}
	if d := single(map[string]any{"TypeName": "to-reviewer", "Prompt": "review"}); d != "allow" {
		t.Errorf("installed single worker: %q", d)
	}
	for _, args := range []map[string]any{
		{"TypeName": "unlisted-agent"},
		{"TypeName": "", "Role": "to-reviewer"},
		{"TypeName": "to-reviewer", "Subagents": nil},
		{"TypeName": "unlisted-agent", "Subagents": []any{map[string]any{"TypeName": "to-reviewer"}}},
		{"TypeName": "to-reviewer", "Subagents": []any{map[string]any{"TypeName": "unlisted-agent"}}},
	} {
		if d := single(args); d != "deny" {
			t.Errorf("invalid dispatch %v: %q", args, d)
		}
	}
	if d := invoke("to-implementer", "expert-database"); d != "allow" {
		t.Errorf("installed workers: %q", d)
	}
	for _, name := range []string{"", "unlisted-agent", "expert-security"} {
		if d := invoke("to-reviewer", name); d != "deny" {
			t.Errorf("mixed batch with %q: %q", name, d)
		}
	}
	if d := antigravityDecide(t, w, "homonto", false, "define_subagent", map[string]any{"name": "to-reviewer", "enable_write_tools": true, "enable_mcp_tools": true}); d != "deny" {
		t.Fatal("allowed redefinition of installed worker")
	}
	for _, worker := range []string{"", "missing-worker", "homonto"} {
		if d := antigravityDecide(t, w, worker, true, "run_command", map[string]any{"CommandLine": "ls"}); d != "deny" {
			t.Errorf("worker %q without valid worker policy ran shell", worker)
		}
	}
}
