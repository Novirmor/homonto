package generic

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/agentfm"
	"github.com/Novirmor/homonto/internal/hostruntime"
)

func TestRunHookEnforcesReadOnlyAndCoordinatorOnlyRuntimeTools(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	agentsDir := filepath.Join(dir, "agents")
	if err := os.MkdirAll(agentsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	workerMD, err := agentfm.Render("no-reviewer", []byte(`---
description: Reviewer
homonto:
  read_only: true
  bash: false
  network: false
  dialogs: false
  spawn: []
---
Body.
`), "generic", &agentfm.RenderContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agentsDir, "no-reviewer.md"), workerMD, 0o644); err != nil {
		t.Fatal(err)
	}

	deps := HookDeps{AgentDirs: []string{agentsDir}, Coordinator: "homonto"}

	var out bytes.Buffer
	in := `{"event":"PreToolUse","agent_type":"no-reviewer","tool_name":"write_file","tool_input":{"path":"a.go"},"cwd":"` + dir + `"}`
	if err := RunHook(strings.NewReader(in), &out, filepath.Join(dir, "homonto.toml"), deps); err != nil {
		t.Fatal(err)
	}
	var reply map[string]string
	if err := json.Unmarshal(out.Bytes(), &reply); err != nil {
		t.Fatalf("decode reply %q: %v", out.String(), err)
	}
	if reply["decision"] != "deny" {
		t.Fatalf("expected deny for read-only write_file, got %+v", reply)
	}

	out.Reset()
	in = `{"event":"PreToolUse","agent_type":"no-reviewer","tool_name":"homonto_status","tool_input":{},"cwd":"` + dir + `"}`
	if err := RunHook(strings.NewReader(in), &out, filepath.Join(dir, "homonto.toml"), deps); err != nil {
		t.Fatal(err)
	}
	reply = nil
	if err := json.Unmarshal(out.Bytes(), &reply); err != nil {
		t.Fatalf("decode reply %q: %v", out.String(), err)
	}
	if reply["decision"] != "deny" {
		t.Fatalf("expected deny for worker calling homonto_status, got %+v", reply)
	}
}

func hookReply(t *testing.T, in string, deps HookDeps) map[string]any {
	t.Helper()
	var out bytes.Buffer
	if err := RunHook(strings.NewReader(in), &out, filepath.Join(t.TempDir(), "homonto.toml"), deps); err != nil {
		t.Fatal(err)
	}
	reply := map[string]any{}
	if out.Len() > 0 {
		if err := json.Unmarshal(out.Bytes(), &reply); err != nil {
			t.Fatalf("decode reply %q: %v", out.String(), err)
		}
	}
	return reply
}

func TestRunHookFailsClosedForUnidentifiedWorkersAndEvents(t *testing.T) {
	t.Parallel()
	agents := t.TempDir()
	if err := os.WriteFile(filepath.Join(agents, "mine.md"), []byte("---\ndescription: x\n---\nBody.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	deps := HookDeps{AgentDirs: []string{agents}, Coordinator: "homonto"}
	for name, tc := range map[string]struct {
		in   string
		want any
	}{
		"hook_event_name":      {`{"hook_event_name":"PreToolUse","agent_type":"gone","tool_name":"write","tool_input":{"path":"a"}}`, "deny"},
		"missing event":        {`{"tool_name":"write","tool_input":{"path":"a"}}`, "deny"},
		"unknown event":        {`{"event":"BeforeTool","tool_name":"write","tool_input":{"path":"a"}}`, "deny"},
		"agent without policy": {`{"event":"PreToolUse","agent_type":"mine","tool_name":"read","tool_input":{"path":"a"}}`, "deny"},
		"id only, bash":        {`{"event":"PreToolUse","agent_id":"c1","tool_name":"bash","tool_input":{"command":"git push"}}`, "deny"},
		"camel id only, write": {`{"event":"PreToolUse","agentId":"c1","tool_name":"write","tool_input":{"path":"a"}}`, "deny"},
		"id only, read":        {`{"event":"PreToolUse","agent_id":"c1","tool_name":"read","tool_input":{"path":"a"}}`, nil},
		"worker as homonto":    {`{"event":"PreToolUse","agent_id":"c1","agent_type":"homonto","tool_name":"read","tool_input":{"path":"a"}}`, "deny"},
		"invalid input":        {`{"event":"PreToolUse","tool_name":"write","tool_input":"a"}`, "deny"},
		"main session":         {`{"event":"PreToolUse","tool_name":"write","tool_input":{"path":"a"}}`, nil},
	} {
		if got := hookReply(t, tc.in, deps)["decision"]; got != tc.want {
			t.Errorf("%s: decision = %v, want %v", name, got, tc.want)
		}
	}
}

func TestRunHookBindsRuntimeCalls(t *testing.T) {
	t.Parallel()
	var got hostruntime.HookEvent
	deps := HookDeps{Coordinator: "homonto", Relay: func(_ string, ev hostruntime.HookEvent) (hostruntime.HookReply, error) {
		got = ev
		return hostruntime.HookReply{CallToken: "tok"}, nil
	}}
	for tool, decision := range map[string]string{
		"homonto_status":                "allow",
		"mcp__homonto__homonto_status":  "allow",
		"homonto_github_review_publish": "ask",
	} {
		reply := hookReply(t, `{"hook_event_name":"PreToolUse","session_id":"s","tool_use_id":"u","tool_name":"`+tool+`"}`, deps)
		overwrite, _ := reply["overwrite"].(map[string]any)
		if reply["decision"] != decision || overwrite[hostruntime.CallTokenKey] != "tok" {
			t.Errorf("%s: reply = %v, want %s with the call token", tool, reply, decision)
		}
		if strings.HasPrefix(got.ToolName, "mcp__") || string(got.ToolInput) != "{}" {
			t.Errorf("%s: relayed %q with input %s", tool, got.ToolName, got.ToolInput)
		}
	}
	deps.Relay = nil
	if reply := hookReply(t, `{"event":"PreToolUse","tool_name":"homonto_status"}`, deps); reply["decision"] != "deny" {
		t.Errorf("without a runtime: reply = %v, want deny", reply)
	}
}

func TestCamelCaseHookPreservesQuestionAndAnswer(t *testing.T) {
	t.Parallel()
	var got hostruntime.HookEvent
	deps := HookDeps{Relay: func(_ string, ev hostruntime.HookEvent) (hostruntime.HookReply, error) {
		got = ev
		return hostruntime.HookReply{}, nil
	}}
	for _, event := range []string{"PreToolUse", "PostToolUse", "PostToolUseFailure"} {
		in := `{"hookEventName":"` + event + `","sessionId":"s","toolName":"question","toolUseId":"u","toolInput":{"questions":[]},"toolResponse":{"answers":{}}}`
		if reply := hookReply(t, in, deps); len(reply) != 0 {
			t.Fatalf("%s: unexpected reply %v", event, reply)
		}
		if got.Event != event || got.ToolName != "ask_question" || got.SessionID != "s" || got.ToolUseID != "u" ||
			string(got.ToolInput) != `{"questions":[]}` || string(got.Response) != `{"answers":{}}` {
			t.Fatalf("%s lost question correlation: %+v", event, got)
		}
	}
	if reply := hookReply(t, `{"event":"PreToolUse","agentId":"worker","toolName":"read","toolInput":{"path":"a.go"}}`, deps); len(reply) != 0 {
		t.Fatalf("worker read: %v", reply)
	}
}

func TestSessionContextOnlyRefreshesForCoordinator(t *testing.T) {
	t.Parallel()
	deps := HookDeps{
		Snapshot: func(string) (string, error) { return `{"raw":"not a workflow snapshot"}`, nil },
		Relay: func(_ string, ev hostruntime.HookEvent) (hostruntime.HookReply, error) {
			if ev.AgentID == "" && ev.ContextDigest == "" {
				t.Error("missing workflow context digest")
			}
			return hostruntime.HookReply{Drafts: []string{"pending draft"}}, nil
		},
	}
	start := hookReply(t, `{"event":"SessionStart"}`, deps)
	msg, _ := start["systemMessage"].(string)
	if !strings.Contains(msg, "pending draft") || !strings.Contains(msg, HarnessNotice) || strings.Contains(msg, `"raw"`) {
		t.Fatalf("unexpected session context %q", msg)
	}
	for _, in := range []string{`{"event":"PreInvocation"}`, `{"event":"SessionStart","agentId":"worker"}`} {
		if reply := hookReply(t, in, deps); len(reply) != 0 {
			t.Errorf("%s: unexpected context %v", in, reply)
		}
	}
}
