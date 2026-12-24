package hostruntime

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"testing/iotest"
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

func TestServerCancelsQueuedCall(t *testing.T) {
	t.Parallel()
	in, send := io.Pipe()
	recv, out := io.Pipe()
	s, err := NewServer(in, out, Options{ConfigPath: testConfig, SessionID: "ses"})
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = s.Serve(nil); _ = out.Close() }()
	defer send.Close()
	defer recv.Close()
	p := peer{t, send, bufio.NewScanner(recv)}
	// Hold the core until the reader has processed the cancellation.
	s.mu.Lock()
	p.send(map[string]any{"method": "tools/call", "id": 1, "params": map[string]any{"name": "homonto_status"}})
	p.send(map[string]any{"method": "notifications/cancelled", "params": map[string]any{"requestId": 1}})
	p.send(map[string]any{"method": "ping", "id": 2})
	pong := p.next()
	s.mu.Unlock()
	got := p.next()
	if pong["id"] != float64(2) || got["id"] != float64(1) ||
		got["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"] != errCancelled.Error() {
		t.Fatalf("queued request was not cancelled: %v, %v", pong, got)
	}
}

func TestServerCancelsOnInputFailure(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	s, err := NewServer(iotest.ErrReader(io.ErrUnexpectedEOF), &out, Options{ConfigPath: testConfig, SessionID: "ses"})
	if err != nil {
		t.Fatal(err)
	}
	run := s.prepareTool(message{ID: json.RawMessage("1"), Params: json.RawMessage(`{"name":"homonto_status"}`)})
	if err := s.Serve(nil); err != io.ErrUnexpectedEOF {
		t.Fatalf("read failure: %v", err)
	}
	run()
	if !strings.Contains(out.String(), errCancelled.Error()) {
		t.Fatalf("queued request outlived input: %s", out.String())
	}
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
		tools[2].(map[string]any)["inputSchema"].(map[string]any)["properties"].(map[string]any)["items"].(map[string]any)["maxItems"] != float64(10) {
		t.Fatalf("tools: %v", tools)
	}
	p.send(map[string]any{"id": 3, "method": "tools/call", "params": map[string]any{"name": "homonto_handoff", "arguments": map[string]any{"workflow": "onto"}}})
	if m := p.next(); m["result"].(map[string]any)["isError"] != true {
		t.Fatalf("bad handoff arguments: %v", m)
	}
	reply, err := RelaySocket(testConfig, "ses", HookEvent{
		Event: "PreToolUse", ToolName: "AskUserQuestion", ToolUseID: "t",
		ToolInput: json.RawMessage(`{"questions":[],"answers":{"q":"a"}}`),
	})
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

func TestServerRefreshesContextOnlyWhenItChanged(t *testing.T) {
	s, err := NewServer(strings.NewReader(""), &bytes.Buffer{}, Options{ConfigPath: testConfig, SessionID: "ses", Hosts: []string{"github"}})
	if err != nil {
		t.Fatal(err)
	}
	start := s.Hook(HookEvent{Event: "SessionStart", ContextDigest: "a"})
	if !start.Refresh || len(start.Drafts) != 1 || start.Drafts[0] != `{"drafts":[]}` {
		t.Fatalf("session start: %+v", start)
	}
	if again := s.Hook(HookEvent{Event: "UserPromptSubmit", ContextDigest: "a"}); again.Refresh {
		t.Fatal("an unchanged context was injected again")
	}
	if changed := s.Hook(HookEvent{Event: "UserPromptSubmit", ContextDigest: "b"}); !changed.Refresh {
		t.Fatal("a changed context was not refreshed")
	}
	if worker := s.Hook(HookEvent{Event: "UserPromptSubmit", AgentID: "w", ContextDigest: "c"}); worker.Refresh || len(worker.Drafts) != 0 {
		t.Fatalf("a worker event must not consume the coordinator's context: %+v", worker)
	}
}

func TestNotifierReportsWhatMovedOnce(t *testing.T) {
	var n Notifier
	change := SnapshotChange{Identity: "i1", Status: "active", Path: "p", Workflow: "to", Name: "fix", Phase: "do", TasksCompleted: 1, TasksTotal: 3, Pending: []string{"done"}}
	done := SnapshotChange{Identity: "i0", Status: "completed", Path: "p", Workflow: "to", Name: "old", Phase: "done", Pending: []string{}}
	snap := WorkflowSnapshot{ConfigPath: testConfig, Changes: []SnapshotChange{change, done}, Findings: []SnapshotFinding{}}
	if got := Lines(n.Observe(&snap)); len(got) != 1 || got[0] != "to: fix is active at do; 1/3 tasks; pending: done" {
		t.Fatalf("first observation: %q", got)
	}
	if got := Lines(n.Observe(&snap)); len(got) != 0 {
		t.Fatalf("nothing moved: %q", got)
	}
	snap.Changes[0].TasksCompleted = 2
	snap.Findings = []SnapshotFinding{{Workflow: "to", Change: "fix", Message: "m"}}
	got := Lines(n.Observe(&snap))
	if len(got) != 2 || got[0] != "error: to: fix is active at do; 2/3 tasks; pending: done" || got[1] != "error: Workflow health: 1 finding(s)" {
		t.Fatalf("progress with a finding: %q", got)
	}
	snap.Changes = snap.Changes[1:]
	if got := Lines(n.Observe(&snap)); len(got) != 1 || !strings.Contains(got[0], "fix is no longer observable") {
		t.Fatalf("vanished change: %q", got)
	}
	if got := Lines(n.Observe(nil)); len(got) != 1 || !strings.Contains(got[0], "unavailable") {
		t.Fatalf("unreadable snapshot: %q", got)
	}
}

func TestArchiveNoticeDoesNotClaimDelivery(t *testing.T) {
	var n Notifier
	snap := WorkflowSnapshot{Changes: []SnapshotChange{
		{Workflow: "to", Identity: "i1", Name: "fix", Status: "active"},
		{Workflow: "onto", Identity: "i2", Name: "other", Status: "active"},
	}}
	n.Observe(&snap)
	snap.Changes[0].Status = "completed"
	snap.Changes[1].Status = "completed"
	snap.Findings = []SnapshotFinding{{Workflow: "onto", Message: "verification missing"}}
	got := n.Observe(&snap)
	if len(got) != 3 || got[0] != (Notice{"to: fix archived; delivery unknown", "info"}) || got[1].Variant != "error" {
		t.Fatalf("archive and unhealthy completion: %+v", got)
	}
}

func TestServerSuggestsTwiceApprovedCommandsOnly(t *testing.T) {
	s, err := NewServer(strings.NewReader(""), &bytes.Buffer{}, Options{ConfigPath: testConfig, SessionID: "ses", Suggest: true})
	if err != nil {
		t.Fatal(err)
	}
	run := func(agent, command, outcome string) string {
		input := json.RawMessage(`{"command":` + jsonText(command) + `}`)
		s.Hook(HookEvent{Event: "PermissionRequest", AgentID: agent, ToolName: "Bash", ToolInput: input})
		switch outcome {
		case "ran":
			return s.Hook(HookEvent{Event: "PostToolUse", AgentID: agent, ToolName: "Bash", ToolInput: input}).Suggest
		case "refused":
			s.Hook(HookEvent{Event: "PostToolUseFailure", AgentID: agent, ToolName: "Bash", ToolInput: input, Error: "The user doesn't want to proceed"})
		case "failed":
			return s.Hook(HookEvent{Event: "PostToolUseFailure", AgentID: agent, ToolName: "Bash", ToolInput: input, Error: "exit status 1"}).Suggest
		}
		return ""
	}
	if got := run("", "make check", "ran"); got != "" {
		t.Fatalf("one approval suggested %q", got)
	}
	if got := run("", "make check", "ran"); got != "make check" {
		t.Fatalf("second approval: %q", got)
	}
	if got := run("", "make check", "ran"); got != "" {
		t.Fatal("a command is suggested once")
	}
	run("w1", "go test ./...", "ran")
	run("w1", "go test ./...", "refused")
	if got := run("w1", "go test ./...", "ran"); got != "" {
		t.Fatal("a refused command must never be suggested")
	}
	run("w1", "make test", "ran")
	if got := run("w1", "make test", "failed"); got != "make test" {
		t.Fatalf("an approved command still counts when it exits nonzero, got %q", got)
	}
	run("w2", "npm test", "ran")
	run("w2", "npm test", "pending")
	s.Hook(HookEvent{Event: "SubagentStop", AgentID: "w2"})
	if got := run("w2", "npm test", "ran"); got != "" {
		t.Fatal("a prompt left open when the worker stopped counts as refused")
	}
	// Without the option nothing is counted.
	off, _ := NewServer(strings.NewReader(""), &bytes.Buffer{}, Options{ConfigPath: testConfig, SessionID: "ses"})
	input := json.RawMessage(`{"command":"make"}`)
	for range 3 {
		off.Hook(HookEvent{Event: "PermissionRequest", ToolName: "Bash", ToolInput: input})
		if got := off.Hook(HookEvent{Event: "PostToolUse", ToolName: "Bash", ToolInput: input}).Suggest; got != "" {
			t.Fatal("suggestions are opt-in")
		}
	}
}
