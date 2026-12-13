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
		Snapshot:    func(string) (string, error) { return `{}`, nil },
		Relay:       func(string, hostruntime.HookEvent) (hostruntime.HookReply, error) { return hostruntime.HookReply{}, nil },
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
