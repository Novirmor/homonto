package antigravity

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

func TestRunHookCoordinatorOnlyAndWorkerPolicy(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "homonto.toml")
	agentsDir := filepath.Join(dir, "agents")
	if err := os.MkdirAll(agentsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	policy := agentfm.EncodeAntigravityPolicy(agentfm.AntigravityPolicy{
		ReadOnly: true,
		NoBash:   true,
	})
	if err := os.WriteFile(filepath.Join(agentsDir, "no-reviewer.md"), []byte("---\n"+agentfm.AntigravityPolicyKey+": \""+policy+"\"\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	deps := HookDeps{
		Snapshot: func(string) (string, error) { return `{}`, nil },
		Relay: func(string, hostruntime.HookEvent) (hostruntime.HookReply, error) {
			return hostruntime.HookReply{}, nil
		},
		AgentDirs:   []string{agentsDir},
		Coordinator: "homonto",
	}

	// Worker calling coordinator-only MCP tool is denied.
	var out bytes.Buffer
	in := `{"conversationId":"c1","hookEventName":"PreToolUse","agentId":"a1","agentType":"no-reviewer","toolCall":{"id":"t1","name":"homonto_status","args":{}}}`
	if err := RunHook(strings.NewReader(in), &out, cfgPath, deps); err != nil {
		t.Fatal(err)
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res["decision"] != "deny" {
		t.Fatalf("expected deny for worker calling homonto_status, got %v", res)
	}

	// Worker calling write_file is denied by policy.
	out.Reset()
	in = `{"conversationId":"c1","hookEventName":"PreToolUse","agentType":"no-reviewer","cwd":` + jsonString(dir) + `,"toolCall":{"id":"t2","name":"write_file","args":{"Path":"x.go"}}}`
	if err := RunHook(strings.NewReader(in), &out, cfgPath, deps); err != nil {
		t.Fatal(err)
	}
	res = nil
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res["decision"] != "deny" {
		t.Fatalf("expected deny for read-only worker calling write_file, got %v", res)
	}
}

func TestRunHookPreInvocationDebouncedAndTranscriptAnswers(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "homonto.toml")
	transcript := filepath.Join(dir, "transcript.jsonl")
	if err := os.WriteFile(transcript, []byte(`{"toolCallId":"tc-99","answers":{"Publish?":"Publish (d1)"}}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var relayed []hostruntime.HookEvent
	deps := HookDeps{
		Snapshot: func(string) (string, error) { return `{}`, nil },
		Relay: func(_ string, ev hostruntime.HookEvent) (hostruntime.HookReply, error) {
			relayed = append(relayed, ev)
			return hostruntime.HookReply{Refresh: ev.Event == "SessionStart"}, nil
		},
		Coordinator: "homonto",
	}

	// PreInvocation with invocationNum > 0 must NOT relay or inject.
	var out bytes.Buffer
	in := `{"conversationId":"c1","hookEventName":"PreInvocation","invocationNum":2}`
	if err := RunHook(strings.NewReader(in), &out, cfgPath, deps); err != nil {
		t.Fatal(err)
	}
	if len(relayed) != 0 {
		t.Fatalf("expected 0 relays on invocationNum=2, got %d", len(relayed))
	}
	if strings.TrimSpace(out.String()) != "{}" {
		t.Fatalf("expected empty JSON {}, got %s", out.String())
	}

	// PostToolUse on ask_question extracts answers from transcript.
	out.Reset()
	in = `{"conversationId":"c1","hookEventName":"PostToolUse","transcriptPath":` + jsonString(transcript) + `,"toolCall":{"id":"tc-99","name":"ask_question","args":{}}}`
	if err := RunHook(strings.NewReader(in), &out, cfgPath, deps); err != nil {
		t.Fatal(err)
	}
	if len(relayed) != 1 || !strings.Contains(string(relayed[0].Response), "Publish (d1)") {
		t.Fatalf("expected relayed transcript answer, got %+v", relayed)
	}
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestQuestionCorrelationRejectsAmbiguousEvidence(t *testing.T) {
	t.Parallel()
	tr := filepath.Join(t.TempDir(), "transcript.jsonl")
	const other = `{"toolCallId":"tc-990","answers":{"Publish?":"Publish (d1)"}}` + "\n"
	const yes = `{"toolCallId":"tc-99","answers":{"Publish?":"Publish (d1)"}}` + "\n"
	const no = `{"toolCallId":"tc-99","response":{"answers":{"Publish?":"Decline"}}}` + "\n"
	for _, tc := range []struct{ data, want string }{
		{other + no, "Decline"},
		{other, ""},
		{yes + no, ""},
		{yes + "{", ""},
		{`{"toolCallId":"tc-99","answers":{"Publish?":"Publish (d1)"},"response":{"answers":{"Publish?":"Decline"}}}`, ""},
	} {
		if err := os.WriteFile(tr, []byte(tc.data), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := readTranscriptAnswers(tr, "tc-99")["Publish?"]; got != tc.want {
			t.Errorf("%s: got %q want %q", tc.data, got, tc.want)
		}
	}
}

func TestNativeRootAndToolEnvelopes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	policy := agentfm.EncodeAntigravityPolicy(agentfm.AntigravityPolicy{Coordinator: true})
	if err := os.WriteFile(filepath.Join(dir, "homonto.md"), []byte("---\nhomonto_policy: "+policy+"\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var seen []hostruntime.HookEvent
	deps := HookDeps{AgentDirs: []string{dir}, Coordinator: "homonto", Relay: func(_ string, ev hostruntime.HookEvent) (hostruntime.HookReply, error) {
		seen = append(seen, ev)
		return hostruntime.HookReply{CallToken: "issued"}, nil
	}}
	run := func(conv, event, tool string, args map[string]any, result string) string {
		t.Helper()
		data, _ := json.Marshal(map[string]any{"rootConversationId": "root", "conversationId": conv, "hookEventName": event, "result": result, "toolCall": map[string]any{"id": "tc", "name": tool, "args": args}})
		var out bytes.Buffer
		if err := RunHook(bytes.NewReader(data), &out, filepath.Join(dir, "homonto.toml"), deps); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	for _, tc := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"call_mcp_tool", map[string]any{"ServerName": "homonto", "ToolName": "homonto_status", "Arguments": map[string]any{}}, `"overwrite":{"Arguments":{"homontoCallToken":"issued"}}`},
		{"mcp_homonto_homonto_status", map[string]any{}, `"overwrite":{"homontoCallToken":"issued"}`},
	} {
		if got := run("child", "PreToolUse", tc.tool, tc.args, ""); !strings.Contains(got, `"decision":"deny"`) {
			t.Fatalf("child accepted: %s", got)
		}
		if got := run("root", "PreToolUse", tc.tool, tc.args, ""); !strings.Contains(got, tc.want) {
			t.Fatalf("missing call binding: %s", got)
		}
	}
	if len(seen) != 2 || seen[0].ToolName != "homonto_status" || seen[1].ToolName != "homonto_status" {
		t.Fatal(seen)
	}
	const result = `{"answers":{"Publish?":"Decline"}}`
	run("root", "PostToolUse", "ask_question", map[string]any{}, result)
	if len(seen) != 3 || string(seen[2].Response) != result {
		t.Fatal(seen)
	}
	got := run("root", "PreToolUse", "mcp_homonto_homonto_github_publish", map[string]any{"draftID": "d1"}, "")
	if !strings.Contains(got, `"decision":"force_ask"`) || !strings.Contains(got, `"homontoCallToken":"issued"`) {
		t.Fatalf("publication must request native permission and bind to the session: %s", got)
	}
}
