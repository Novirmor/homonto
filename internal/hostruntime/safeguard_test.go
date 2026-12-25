package hostruntime

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSafeguardNativeClarification(t *testing.T) {
	for _, tc := range []struct {
		tool    string
		dialect Dialect
	}{
		{"AskUserQuestion", DialectClaude},
		{"ask_question", DialectAntigravity},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "homonto.toml")
			newRuntime := func() *Server {
				t.Helper()
				s, err := NewServer(strings.NewReader(""), io.Discard, Options{
					ConfigPath: path, SessionID: "parent", Dialect: tc.dialect,
					MultiSession: tc.dialect == DialectAntigravity, Fallback: "second-opinion",
				})
				if err != nil {
					t.Fatal(err)
				}
				return s
			}
			s := newRuntime()
			run := func(action string, wantErr bool) map[string]string {
				t.Helper()
				body, err := s.handler("homonto_safeguard")(&fakeCall{session: "parent"},
					map[string]any{"action": action, "assignment": "to.issue-51.2.do"})
				if (err != nil) != wantErr {
					t.Fatalf("%s: %q, %v", action, body, err)
				}
				var response map[string]string
				if err == nil && json.Unmarshal([]byte(body), &response) != nil {
					t.Fatalf("invalid result %q", body)
				}
				return response
			}
			run("automatic", false)
			s = newRuntime()
			run("automatic", true)
			if got := run("status", false); got["phase"] != "automatic" || got["dispatchOnce"] != "" {
				t.Fatalf("restart replayed reservation: %v", got)
			}
			prefix := run("ask", false)["questionPrefix"]
			q := prefix + "Which inputs?"
			input, _ := json.Marshal(map[string]any{"questions": []any{map[string]any{"question": q}}})
			output, _ := json.Marshal(map[string]any{"answers": map[string]string{q: "Use local fixtures only"}})
			call := HookEvent{Event: "PreToolUse", SessionID: "parent", ToolName: tc.tool, ToolUseID: "ask1", ToolInput: input}
			s.Hook(call)
			s = newRuntime() // The native dialog can outlive the MCP process.
			call.Event, call.Response = "PostToolUse", output
			call.ToolUseID = "unrelated"
			s.Hook(call)
			run("clarified", true)
			call.ToolUseID, call.AgentID = "ask1", "child"
			s.Hook(call)
			run("clarified", true)
			call.AgentID = ""
			s.Hook(call)
			s = newRuntime()
			if got := run("clarified", false)["dispatchOnce"]; got != "second-opinion" {
				t.Fatalf("final worker = %q", got)
			}
			run("ask", true)
			run("stop", false)
			run("automatic", true)
			run("clarified", true)
			if got := s.wf.recovery.pending("parent"); got != "" {
				t.Fatalf("terminal case still active: %s", got)
			}
			data, err := os.ReadFile(s.wf.recovery.path("parent"))
			if err != nil || strings.Contains(string(data), "fixtures") || strings.Contains(string(data), "inputs") {
				t.Fatalf("ledger must omit dialog content: %q, %v", data, err)
			}
		})
	}
}

func TestSafeguardRelayIsolationAndCancellation(t *testing.T) {
	opts := RelayOptions{
		ConfigPath: filepath.Join(t.TempDir(), "project.toml"),
		Snapshot:   func() (string, error) { return "", errors.New("offline") },
	}
	open := func() *OpenCodeRelay {
		t.Helper()
		r, err := NewOpenCodeRelay(strings.NewReader(""), io.Discard, opts)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	disabled := open()
	if disabled.handler("homonto_safeguard") != nil {
		t.Fatal("recovery registered without a configured worker")
	}
	opts.Fallback = "fallback"
	r := open()
	event := map[string]any{"sessionID": "child", "assistantMessageID": "msg"}
	r.Event("worker.safeguard", event)
	r.Event("session.child", map[string]any{"sessionID": "child", "parentID": "owner", "agent": "fallback"})
	if strings.Contains(strings.Join(r.Context("owner"), ""), "content-filter") {
		t.Fatal("an unbound event should be dropped")
	}
	r.Event("worker.safeguard", event)
	r.Event("worker.safeguard", event)
	if strings.Contains(strings.Join(r.Context("another"), ""), "content-filter") {
		t.Fatal("handback crossed sessions")
	}
	if got := strings.Join(r.Context("owner"), ""); strings.Count(got, "continue the existing case") != 1 {
		t.Fatalf("expected one fallback handback even without snapshot: %s", got)
	}
	run := func(action string) (string, error) {
		return r.handler("homonto_safeguard")(&fakeCall{session: "owner"},
			map[string]any{"assignment": "h.review.211", "action": action})
	}
	if _, err := run("automatic"); err != nil {
		t.Fatal(err)
	}
	result, err := run("ask")
	var question map[string]string
	if err != nil || json.Unmarshal([]byte(result), &question) != nil {
		t.Fatalf("ask: %s %v", result, err)
	}
	if strings.Contains(r.Panel("another"), "h.review.211") || !strings.Contains(r.Panel("owner"), "h.review.211") {
		t.Fatal("panel must scope pending work to its session")
	}
	r.Event("question.asked", map[string]any{
		"sessionID": "owner", "id": "request",
		"questions": []any{map[string]any{"question": question["questionPrefix"] + "Which files?"}},
	})
	r.Event("question.rejected", map[string]any{"sessionID": "owner", "requestID": "request"})
	r.Event("question.replied", map[string]any{
		"sessionID": "owner", "requestID": "request",
		"answers": []any{[]any{"local files"}},
	})
	if _, err := run("clarified"); err == nil {
		t.Fatal("rejected question enabled dispatch")
	}
	if got, err := run("status"); err != nil || !strings.Contains(got, `"phase":"stopped"`) {
		t.Fatalf("rejected dialog: %s %v", got, err)
	}
	if err := os.WriteFile(r.wf.recovery.path("owner"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := run("automatic"); err == nil {
		t.Fatal("corrupt state reset the retry count")
	}
}
