package hostruntime

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSafeguardNativeClarification(t *testing.T) {
	for _, tc := range []struct {
		tool, harness string
		dialect       Dialect
	}{
		{"AskUserQuestion", "claude", DialectClaude},
		{"ask_question", "antigravity", DialectAntigravity},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "homonto.toml")
			newRuntime := func() *Server {
				t.Helper()
				s, err := NewServer(strings.NewReader(""), io.Discard, Options{
					ConfigPath: path, SessionID: "parent", Dialect: tc.dialect, Harness: tc.harness,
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

func TestCyberPolicySupersedesGenericFilter(t *testing.T) {
	h := NewHandback(16)
	h.Session("child", "parent", "worker")
	h.modelBlock("child", "msg", "fallback", "content-filter")
	h.modelBlock("child", "", "fallback", "cyber_policy")
	h.modelBlock("child", "msg", "fallback", "content-filter")
	got := h.takeModelBlocks("parent")
	if strings.Count(got, "cyber_policy") != 1 || strings.Contains(got, "content-filter") {
		t.Fatalf("ambiguous handback: %s", got)
	}
	h.modelBlock("child", "msg", "fallback", "cyber_policy")
	if h.takeModelBlocks("parent") != "" {
		t.Fatal("duplicate execution event repeated the policy stop")
	}
}

// Every safeguard takes one route: the original worker, a second attempt with
// added context, then a third with the user's clarification.
func TestEverySafeguardTakesTheSameRoute(t *testing.T) {
	for _, first := range []string{"automatic", "cyber_policy"} {
		t.Run(first, func(t *testing.T) {
			config := filepath.Join(t.TempDir(), "project.toml")
			s := &safeguard{configPath: config, harness: "opencode", worker: "fallback"}
			action := func(name string) (string, error) {
				return s.tool(&fakeCall{session: "owner"}, map[string]any{"action": name, "assignment": "to.issue-51.2.do"})
			}
			dispatch, reason := `"dispatchOnce":"fallback"`, `"reason":"`+reservationReason(first)+`"`
			if got, err := action(first); err != nil || !strings.Contains(got, dispatch) || !strings.Contains(got, reason) {
				t.Fatalf("second attempt not reserved: %s %v", got, err)
			}
			for _, repeat := range []string{"automatic", "cyber_policy"} {
				if _, err := action(repeat); err == nil {
					t.Fatalf("%s reserved another automatic attempt", repeat)
				}
			}
			result, err := action("ask")
			var q map[string]string
			if err != nil || json.Unmarshal([]byte(result), &q) != nil || q["questionPrefix"] == "" {
				t.Fatalf("ask: %q, %v", result, err)
			}
			s.asked("owner", "q1", q["questionPrefix"]+"Which inputs?")
			if _, err := action("clarified"); err == nil {
				t.Fatal("third attempt dispatched before the user answered")
			}
			s.answered("owner", "q1", "Only local fixtures")
			if got, err := action("clarified"); err != nil || !strings.Contains(got, dispatch) || !strings.Contains(got, reason) {
				t.Fatalf("third attempt lost its route: %s %v", got, err)
			}
			if _, err := action("ask"); err == nil {
				t.Fatal("a third attempt opened another clarification loop")
			}
			if got, err := action("done"); err != nil || !strings.Contains(got, `"phase":"done"`) || !strings.Contains(got, reason) {
				t.Fatalf("done: %s %v", got, err)
			}
			if s.pending("owner") != "" {
				t.Fatalf("finished case still pending: %s", s.pending("owner"))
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

func TestSafeguardBindRejectsDuplicateRequest(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := &safeguard{configPath: filepath.Join(dir, "homonto.toml"), harness: "opencode", worker: "safeguard_fallback"}
	session := "sess-1"
	for _, id := range []string{"task.1", "task.2"} {
		if _, err := s.update(session, id, "automatic", recoveryAttempt{}); err != nil {
			t.Fatal(err)
		}
	}
	a1, err := s.update(session, "task.1", "ask", recoveryAttempt{})
	if err != nil {
		t.Fatal(err)
	}
	a2, err := s.update(session, "task.2", "ask", recoveryAttempt{})
	if err != nil {
		t.Fatal(err)
	}
	digest := recoveryRequest("req-1")
	a1.Request = digest
	if _, err := s.update(session, "task.1", "bind", a1); err != nil {
		t.Fatal(err)
	}
	a2.Request = digest
	if _, err := s.update(session, "task.2", "bind", a2); err == nil {
		t.Fatal("expected duplicate request bind to fail")
	}
	ledger, err := s.load(session)
	if err != nil {
		t.Fatal(err)
	}
	if got := ledger["task.2"]; got.Phase != "waiting" || got.Request != "" {
		t.Fatalf("task.2 = %+v, want waiting with empty Request", got)
	}
}

func TestSafeguardStableOwnerAndLegacyLedger(t *testing.T) {
	for legacy, host := range []string{"claude", "opencode", "antigravity", "generic"} {
		root := t.TempDir()
		cfg := filepath.Join(root, "homonto.toml")
		open := func(owner string, d Dialect) *safeguard {
			srv, err := NewServer(strings.NewReader(""), io.Discard, Options{ConfigPath: cfg, SessionID: "s", Harness: owner, Dialect: d, Fallback: "backup"})
			if err != nil {
				t.Fatal(err)
			}
			return srv.wf.recovery
		}
		dir := filepath.Join(root, ".homonto", "safeguards")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		old := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d\x00s", cfg, legacy)))
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%x.json", old)), []byte(`{"job":{"phase":"automatic"}}`), 0o600); err != nil {
			t.Fatal(err)
		}
		s := open(host, DialectGeneric)
		if _, err := s.update("s", "job", "done", recoveryAttempt{}); err != nil {
			t.Fatalf("%s legacy state: %v", host, err)
		}
		if _, err := os.Stat(s.path("s")); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			owner, session string
			dialect        Dialect
			want           string
		}{{host, "s", DialectClaude, "done"}, {host, "other", DialectGeneric, ""}, {"another", "s", DialectGeneric, ""}} {
			ledger, err := open(tc.owner, tc.dialect).load(tc.session)
			if err != nil || ledger["job"].Phase != tc.want {
				t.Fatalf("%s: %+v: %v", host, ledger, err)
			}
		}
		if err := os.WriteFile(s.path("s"), []byte("{"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := s.load("s"); err == nil {
			t.Fatalf("%s: corrupt ledger fell back to the legacy record", host)
		}

	}
}

func TestSafeguardRequiresHarnessIdentity(t *testing.T) {
	_, err := NewServer(strings.NewReader(""), io.Discard, Options{ConfigPath: testConfig, SessionID: "s", Fallback: "backup"})
	if err == nil || !strings.Contains(err.Error(), "harness identity") {
		t.Fatalf("invalid owner: %v", err)
	}
}
