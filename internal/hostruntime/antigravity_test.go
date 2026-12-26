package hostruntime

import (
	"bytes"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func TestDialectAntigravityQuestionCorrelation(t *testing.T) {
	t.Parallel()
	svc, err := NewService(GitHub{}, DialectAntigravity, testConfig, func() int64 { return 1000 })
	if err != nil {
		t.Fatal(err)
	}
	draft := &draft{
		id:        "d1",
		sessionID: "conv-1",
		expiresAt: 60_000,
		items: []*Item{
			{ItemID: "i1", Status: "pending"},
		},
		question: questions{
			Questions: []question{
				{
					Header:   "Comment",
					Question: "Publish comment to #1?",
					Options: []option{
						{Label: "Publish (d1)", Description: "Post"},
						{Label: "Revise", Description: "Edit"},
						{Label: "Decline", Description: "Skip"},
					},
				},
			},
		},
	}
	draft.batches = DialectAntigravity.batchesOf(len(draft.items))
	svc.sessions["conv-1"] = &session{current: "d1"}
	svc.drafts = append(svc.drafts, draft)

	aq := antigravityQuestionsOf(draft)
	if len(aq.Questions) != 1 || len(aq.Questions[0].Options) != 3 {
		t.Fatalf("unexpected antigravity questions: %+v", aq)
	}

	// Tampered question text must not correlate.
	tampered := map[string]any{
		"questions": []any{
			map[string]any{
				"question": "Publish something else?",
				"options":  []string{"Publish (d1)", "Revise", "Decline"},
			},
		},
	}
	if err := svc.QuestionAsked("conv-1", "tc-bad", tampered); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if draft.batches[0].toolUseID != "" {
		t.Fatal("tampered question must not correlate")
	}

	// Exact match correlates and settles on QuestionAnswered.
	exactBytes, _ := json.Marshal(aq)
	var exact map[string]any
	_ = json.Unmarshal(exactBytes, &exact)
	if err := svc.QuestionAsked("conv-1", "tc-1", exact); err != nil {
		t.Fatalf("QuestionAsked failed: %v", err)
	}
	if draft.batches[0].toolUseID != "tc-1" {
		t.Fatalf("toolUseID = %q, want tc-1", draft.batches[0].toolUseID)
	}

	svc.QuestionAnswered("conv-1", "tc-1", map[string]any{
		"answers": map[string]any{
			"Publish comment to #1?": "Publish (d1)",
		},
	})
	if !draft.answered || draft.items[0].Status != "approved" {
		t.Fatalf("draft not settled approved: answered=%v status=%q", draft.answered, draft.items[0].Status)
	}
}

func TestServerMultiSessionConfigSocket(t *testing.T) {
	t.Parallel()
	cfg := filepath.Join(t.TempDir(), "homonto.toml")
	s, err := NewServer(strings.NewReader(""), io.Discard, Options{
		ConfigPath:   cfg,
		Hosts:        []string{"github"},
		Dialect:      DialectAntigravity,
		MultiSession: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	l, err := ListenConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	go s.acceptHooks(l)
	if second, err := ListenConfig(cfg); err == nil {
		_ = second.Close()
		t.Fatal("second server replaced live listener")
	}

	r1, err := RelayConfigSocket(cfg, HookEvent{
		Event:         "SessionStart",
		SessionID:     "conv-a",
		ContextDigest: "d1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !r1.Refresh {
		t.Fatal("first SessionStart for conv-a should refresh")
	}

	r2, err := RelayConfigSocket(cfg, HookEvent{
		Event:         "PreInvocation",
		SessionID:     "conv-a",
		ContextDigest: "d1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if r2.Refresh {
		t.Fatal("unchanged digest on PreInvocation for conv-a should not refresh")
	}

	r3, err := RelayConfigSocket(cfg, HookEvent{
		Event:         "PreInvocation",
		SessionID:     "conv-b",
		ContextDigest: "d1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !r3.Refresh {
		t.Fatal("new session conv-b should refresh independently of conv-a")
	}

	// Both integrations may be running against the same homonto.toml.
	generic, err := NewServer(strings.NewReader(""), io.Discard, Options{
		ConfigPath: cfg, Dialect: DialectGeneric, MultiSession: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	gl, err := ListenGeneric(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gl.Close() }()
	go generic.acceptHooks(gl)
	reply, err := RelayGenericSocket(cfg, HookEvent{Event: "PreInvocation", SessionID: "conv-a", ContextDigest: "d1"})
	if err != nil || !reply.Refresh {
		t.Fatalf("generic hook must reach its own server: %+v, %v", reply, err)
	}
}

func TestAntigravityCallBinding(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	s, err := NewServer(strings.NewReader(""), &out, Options{ConfigPath: testConfig, Hosts: []string{"github"}, Dialect: DialectAntigravity, MultiSession: true})
	if err != nil {
		t.Fatal(err)
	}
	const tool = "homonto_github_status"
	bind := func(session, id string) string {
		t.Helper()
		r := s.Hook(HookEvent{Event: "PreToolUse", SessionID: session, ToolName: tool, ToolUseID: id, ToolInput: json.RawMessage(`{"draftID":"same"}`)})
		if r.CallToken == "" {
			t.Fatalf("failed to bind: %+v", r)
		}
		return r.CallToken
	}
	run := func(token, draftID string) string {
		t.Helper()
		out.Reset()
		params, _ := json.Marshal(map[string]any{"name": tool, "arguments": map[string]any{"draftID": draftID, CallTokenKey: token}})
		s.prepareTool(message{ID: json.RawMessage("1"), Params: params})()
		return out.String()
	}
	abandoned := bind("a", "1")
	b := bind("b", "1")
	s.Hook(HookEvent{Event: "SessionEnd", SessionID: "a"})
	if got := run(b, "same"); !strings.Contains(got, "unknown draft for this session") {
		t.Fatalf("B routed to abandoned A: %s", got)
	}
	for _, token := range []string{"", b, abandoned} {
		if got := run(token, "same"); !strings.Contains(got, "invalid PreToolUse binding") {
			t.Fatalf("missing, replayed or abandoned call accepted: %s", got)
		}
	}
	if got := run(bind("b", "2"), "changed"); !strings.Contains(got, "invalid PreToolUse binding") {
		t.Fatalf("changed arguments accepted: %s", got)
	}
	one, two := bind("one", "1"), bind("two", "1")
	for _, tc := range []struct{ token, session string }{{two, "two"}, {one, "one"}} {
		if got := s.consumeCall(tool, map[string]any{CallTokenKey: tc.token, "draftID": "same"}); got != tc.session {
			t.Fatalf("out-of-order call: got %q want %q", got, tc.session)
		}
	}
}
