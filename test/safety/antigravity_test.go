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
	for _, worker := range []string{"to-implementer", "to-reviewer", "to-skeptic", "h-review"} {
		agentDoc := w.read(t, ".agents/plugins/homonto/agents/"+worker+".md")
		if !strings.Contains(agentDoc, "enable_mcp_tools: false") {
			t.Errorf("%s must render enable_mcp_tools: false", worker)
		}
		if d := antigravityDecide(t, w, worker, true, "homonto_status", map[string]any{}); d != "deny" {
			t.Errorf("%s calling homonto_status = %q, want deny", worker, d)
		}
	}
}

func TestS8_AntigravityReadOnlyWorkersCannotEditOrRunShellOrAsk(t *testing.T) {
	t.Parallel()
	w := projectAntigravityAgents(t)
	for _, worker := range []string{"to-reviewer", "to-skeptic", "h-review"} {
		agentDoc := w.read(t, ".agents/plugins/homonto/agents/"+worker+".md")
		if !strings.Contains(agentDoc, "enable_write_tools: false") {
			t.Errorf("%s must render enable_write_tools: false", worker)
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
	if d := antigravityDecide(t, w, "homonto", false, "invoke_subagent", map[string]any{"TypeName": "to-implementer"}); d == "deny" {
		t.Errorf("coordinator dispatching declared worker was denied")
	}
	if d := antigravityDecide(t, w, "homonto", false, "invoke_subagent", map[string]any{"TypeName": "unlisted-agent"}); d != "deny" {
		t.Errorf("coordinator dispatching unlisted worker = %q, want deny", d)
	}
}
