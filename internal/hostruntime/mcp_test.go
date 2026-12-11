package hostruntime

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

type peer struct {
	t   *testing.T
	in  *io.PipeWriter
	out *bufio.Scanner
}

func (p *peer) send(v map[string]any) {
	v["jsonrpc"] = "2.0"
	b, _ := json.Marshal(v)
	if _, err := p.in.Write(append(b, '\n')); err != nil {
		p.t.Fatal(err)
	}
}

func (p *peer) next() map[string]any {
	p.t.Helper()
	if !p.out.Scan() {
		p.t.Fatalf("server closed: %v", p.out.Err())
	}
	var m map[string]any
	if err := json.Unmarshal(p.out.Bytes(), &m); err != nil {
		p.t.Fatal(err)
	}
	return m
}

func TestServerHandsBackWorkerRefusals(t *testing.T) {
	s, err := NewServer(strings.NewReader(""), &bytes.Buffer{}, Options{ConfigPath: testConfig, SessionID: "ses"})
	if err != nil {
		t.Fatal(err)
	}
	input := json.RawMessage(`{"command":"git push origin main"}`)
	s.Hook(HookEvent{Event: "PermissionRequest", AgentID: "a1", AgentType: "to-implementer", ToolName: "Bash", ToolInput: input})
	s.Hook(HookEvent{Event: "PermissionRequest", AgentID: "a1", AgentType: "to-implementer", ToolName: "Bash", ToolInput: json.RawMessage(`{"command":"go test ./..."}`)})
	s.Hook(HookEvent{Event: "PostToolUse", AgentID: "a1", ToolName: "Bash", ToolInput: json.RawMessage(`{"command":"go test ./..."}`)})
	s.Hook(HookEvent{Event: "SubagentStop", AgentID: "a1", AgentType: "to-implementer"})
	reply := s.Hook(HookEvent{Event: "PostToolUse", ToolName: "Agent"})
	if !strings.Contains(reply.Context, `- worker "to-implementer" session "a1": "Bash" refused for "git push origin main"`) ||
		strings.Contains(reply.Context, "go test") {
		t.Fatalf("handback: %q", reply.Context)
	}
	if again := s.Hook(HookEvent{Event: "UserPromptSubmit"}); again.Context != "" {
		t.Fatalf("handback delivered twice: %q", again.Context)
	}
	if names := s.Tools(); len(names) != 2 {
		t.Fatalf("workflow-only server tools: %v", names)
	}
}

func TestServerSpeaksMCPAndRelaysHooksOverItsSocket(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	s, err := NewServer(inR, outW, Options{ConfigPath: testConfig, SessionID: "ses", Hosts: []string{"github"}, Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	l, err := Listen(testConfig, "ses")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Serve(l); _ = outW.Close() }()
	sc := bufio.NewScanner(outR)
	sc.Buffer(make([]byte, 1024*1024), maxMessage)
	p := &peer{t, inW, sc}
	p.send(map[string]any{"id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": ProtocolVersion}})
	if m := p.next(); m["result"].(map[string]any)["serverInfo"].(map[string]any)["name"] != "homonto" {
		t.Fatalf("initialize: %v", m)
	}
	p.send(map[string]any{"method": "notifications/initialized"})
	p.send(map[string]any{"id": 2, "method": "tools/list"})
	tools := p.next()["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 5 || tools[2].(map[string]any)["name"] != "homonto_github_draft" ||
		tools[2].(map[string]any)["inputSchema"].(map[string]any)["properties"].(map[string]any)["items"].(map[string]any)["maxItems"] != float64(4) {
		t.Fatalf("tools: %v", tools)
	}
	p.send(map[string]any{"id": 3, "method": "tools/call", "params": map[string]any{"name": "homonto_handoff", "arguments": map[string]any{"workflow": "onto"}}})
	if m := p.next(); m["result"].(map[string]any)["isError"] != true {
		t.Fatalf("bad handoff arguments: %v", m)
	}
	reply, err := RelaySocket(testConfig, "ses", HookEvent{Event: "PreToolUse", ToolName: "AskUserQuestion", ToolUseID: "t",
		ToolInput: json.RawMessage(`{"questions":[],"answers":{"q":"a"}}`)})
	if err != nil || !strings.Contains(reply.Deny, "question_preanswered") {
		t.Fatalf("relay: %+v %v", reply, err)
	}
	_ = inW.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := RelaySocket(testConfig, "ses", HookEvent{Event: "Stop"}); err == nil {
		t.Fatal("socket outlived the server")
	}
}
