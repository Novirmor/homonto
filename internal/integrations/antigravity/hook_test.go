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
	policy := agentfm.EncodeAntigravityPolicy(agentfm.AntigravityPolicy{
		Coordinator: true,
		Bash:        []agentfm.PolicyRule{{Pattern: "*", Action: "allow"}, {Pattern: "homonto snapshot undo*", Action: "ask"}, {Pattern: "to bypass*", Action: "deny"}},
	})
	if err := os.WriteFile(filepath.Join(dir, "homonto.md"), []byte("---\nhomonto_policy: "+policy+"\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var seen []hostruntime.HookEvent
	token := "issued"
	deps := HookDeps{AgentDirs: []string{dir}, Coordinator: "homonto", Relay: func(_ string, ev hostruntime.HookEvent) (hostruntime.HookReply, error) {
		seen = append(seen, ev)
		return hostruntime.HookReply{CallToken: token}, nil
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
		{"call_mcp_tool", map[string]any{"ServerName": "homonto_homonto", "ToolName": "homonto_status", "Arguments": map[string]any{}}, `"overwrite":{"Arguments":{"homontoCallToken":"issued"}}`},
		{"mcp_homonto_homonto_status", map[string]any{}, `"overwrite":{"homontoCallToken":"issued"}`},
		{"mcp_homonto_homonto_homonto_status", map[string]any{}, `"overwrite":{"homontoCallToken":"issued"}`},
		{"mcp__homonto_homonto__homonto_status", map[string]any{}, `"overwrite":{"homontoCallToken":"issued"}`},
	} {
		if got := run("child", "PreToolUse", tc.tool, tc.args, ""); !strings.Contains(got, `"decision":"deny"`) {
			t.Fatalf("child accepted: %s", got)
		}
		if got := run("root", "PreToolUse", tc.tool, tc.args, ""); !strings.Contains(got, tc.want) || !strings.Contains(got, `"decision":"auto_approve"`) {
			t.Fatalf("expected bound and approved status call: %s", got)
		}
	}
	if len(seen) != 5 {
		t.Fatalf("expected 5 relayed tool calls, got %d: %+v", len(seen), seen)
	}
	for i, ev := range seen {
		if ev.ToolName != "homonto_status" {
			t.Fatalf("seen[%d].ToolName = %q, want homonto_status", i, ev.ToolName)
		}
	}
	const result = `{"answers":{"Publish?":"Decline"}}`
	run("root", "PostToolUse", "ask_question", map[string]any{}, result)
	if len(seen) != 6 || string(seen[5].Response) != result {
		t.Fatal(seen)
	}
	got := run("root", "PreToolUse", "mcp_homonto_homonto_github_publish", map[string]any{"draftID": "d1"}, "")
	if !strings.Contains(got, `"decision":"force_ask"`) || !strings.Contains(got, `"homontoCallToken":"issued"`) {
		t.Fatalf("publication must request native permission and bind to the session: %s", got)
	}
	for _, name := range []string{"homonto_status", "homonto_handoff", "homonto_safeguard", "homonto_scope", "homonto_github_draft", "homonto_github_status"} {
		if got := run("root", "PreToolUse", name, map[string]any{}, ""); !strings.Contains(got, `"decision":"auto_approve"`) {
			t.Errorf("%s: %s", name, got)
		}
	}
	other := map[string]any{"ServerName": "other", "ToolName": "homonto_status", "Arguments": "{}"}
	if got := run("root", "PreToolUse", "call_mcp_tool", other, ""); strings.Contains(got, "auto_approve") || strings.Contains(got, "overwrite") {
		t.Errorf("unrelated server gained approval: %s", got)
	}
	token = ""
	if got := run("root", "PreToolUse", "homonto_status", map[string]any{}, ""); !strings.Contains(got, `"decision":"deny"`) {
		t.Fatalf("unbound call accepted: %s", got)
	}
	for _, tc := range []struct {
		cmd    string
		bypass bool
		want   string
	}{
		{"homonto workflow snapshot --json", false, "auto_approve"},
		{"onto status", false, "auto_approve"},
		{"to status", false, "auto_approve"},
		{"homonto snapshot undo foo", false, "ask"},
		{"to bypass", false, "deny"},
		{"homonto status", true, "allow"},
		{"homonto runtime hook", false, "allow"},
		{"homonto status && make", false, "allow"},
		{"make", false, "allow"},
	} {
		got := run("root", "PreToolUse", "run_command", map[string]any{"CommandLine": tc.cmd, "BypassSandbox": tc.bypass}, "")
		if !strings.Contains(got, `"decision":"`+tc.want+`"`) {
			t.Errorf("%q: got %s, want %s", tc.cmd, got, tc.want)
		}
	}
}

func TestQuestionReminderIsForCoordinatorRefreshesOnly(t *testing.T) {
	t.Parallel()
	deps := HookDeps{
		Coordinator: "homonto",
		Snapshot:    func(string) (string, error) { return `{}`, nil },
		Relay: func(_ string, ev hostruntime.HookEvent) (hostruntime.HookReply, error) {
			return hostruntime.HookReply{Refresh: true}, nil
		},
	}
	for _, event := range []string{"SessionStart", "PreInvocation"} {
		for _, id := range []string{"root", "child"} {
			var out bytes.Buffer
			in := `{"rootConversationId":"root","conversationId":"` + id + `","hookEventName":"` + event + `"}`
			if err := RunHook(strings.NewReader(in), &out, "/ws/homonto.toml", deps); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(out.String(), "call `ask_question`") != (id == "root") {
				t.Errorf("%s %s: %s", id, event, out.String())
			}
		}
	}
}

func TestRunHookAntigravityRuntimePaths(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	proj := filepath.Join(base, "proj")
	records := filepath.Join(base, "workflow-records")
	agentsDir := filepath.Join(base, "agents")
	appData := filepath.Join(base, "antigravity-cli")
	convArtifacts := filepath.Join(appData, "brain", "conv-1")
	otherArtifacts := filepath.Join(appData, "brain", "conv-2")
	mcpSchema := filepath.Join(appData, "mcp", "homonto_homonto", "homonto_status.json")
	builtinSkill := filepath.Join(appData, "builtin", "skills", "agy-customizations", "SKILL.md")
	for _, dir := range []string{proj, records, agentsDir, convArtifacts, otherArtifacts, filepath.Dir(mcpSchema), filepath.Dir(builtinSkill)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	coordPol := agentfm.EncodeAntigravityPolicy(agentfm.AntigravityPolicy{Coordinator: true, Scoped: true})
	explorerPol := agentfm.EncodeAntigravityPolicy(agentfm.AntigravityPolicy{ReadOnly: true, NoBash: true, Scoped: true})
	implPol := agentfm.EncodeAntigravityPolicy(agentfm.AntigravityPolicy{Scoped: true, EditDeny: []string{records}, ExternalDeny: []string{records}})
	for name, pol := range map[string]string{
		"homonto.md":        coordPol,
		"to-explorer.md":    explorerPol,
		"to-implementer.md": implPol,
	} {
		if err := os.WriteFile(filepath.Join(agentsDir, name), []byte("---\nhomonto_policy: "+pol+"\n---\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	deps := HookDeps{
		Snapshot: func(string) (string, error) { return `{}`, nil },
		Relay: func(string, hostruntime.HookEvent) (hostruntime.HookReply, error) {
			return hostruntime.HookReply{}, nil
		},
		AgentDirs:   []string{agentsDir},
		Coordinator: "homonto",
	}
	cfgPath := filepath.Join(proj, "homonto.toml")

	run := func(conv, agentType, artifactDir, tool, path string) string {
		t.Helper()
		payload := map[string]any{
			"rootConversationId":    "conv-1",
			"conversationId":        conv,
			"hookEventName":         "PreToolUse",
			"cwd":                   proj,
			"artifactDirectoryPath": artifactDir,
			"toolCall": map[string]any{
				"id":   "tc",
				"name": tool,
				"args": map[string]any{"Path": path},
			},
		}
		if agentType != "" {
			payload["agentType"] = agentType
		}
		data, _ := json.Marshal(payload)
		var out bytes.Buffer
		if err := RunHook(bytes.NewReader(data), &out, cfgPath, deps); err != nil {
			t.Fatal(err)
		}
		var res map[string]any
		if err := json.Unmarshal(out.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
		decision, _ := res["decision"].(string)
		return decision
	}

	cases := []struct {
		name        string
		conv        string
		agentType   string
		artifactDir string
		tool        string
		path        string
		want        string
	}{
		{"coordinator reads mcp schema", "conv-1", "", convArtifacts, "read_file", mcpSchema, "allow"},
		{"coordinator reads builtin skill", "conv-1", "", convArtifacts, "read_file", builtinSkill, "allow"},
		{"coordinator reads conv artifact", "conv-1", "", convArtifacts, "read_file", filepath.Join(convArtifacts, "plan.md"), "allow"},
		{"coordinator writes conv artifact", "conv-1", "", convArtifacts, "write_file", filepath.Join(convArtifacts, "plan.md"), "allow"},
		{"coordinator edits conv artifact", "conv-1", "", convArtifacts, "edit_file", filepath.Join(convArtifacts, "plan.md"), "allow"},
		{"coordinator cannot write mcp dir", "conv-1", "", convArtifacts, "write_file", filepath.Join(appData, "mcp", "x.json"), "deny"},
		{"coordinator cannot write builtin skill", "conv-1", "", convArtifacts, "write_file", filepath.Join(appData, "builtin", "skills", "x.md"), "deny"},
		{"coordinator cannot read other conv", "conv-1", "", convArtifacts, "read_file", filepath.Join(otherArtifacts, "other.md"), "deny"},
		{"worker reads conv truncated output", "child-1", "to-explorer", convArtifacts, "read_file", filepath.Join(convArtifacts, ".system_generated", "steps", "1", "output.txt"), "allow"},
		{"worker reads builtin skill", "child-1", "to-explorer", convArtifacts, "read_file", builtinSkill, "allow"},
		{"worker cannot read mcp schema", "child-1", "to-explorer", convArtifacts, "read_file", mcpSchema, "deny"},
		{"writable worker cannot write conv artifact", "child-2", "to-implementer", convArtifacts, "write_file", filepath.Join(convArtifacts, "x.md"), "deny"},
		{"unnamed worker reads builtin skill", "child-3", "", convArtifacts, "read_file", builtinSkill, "allow"},
		{"externalDeny wins over spoofed artifactDirectoryPath", "child-2", "to-implementer", records, "read_file", filepath.Join(records, "state.yaml"), "deny"},
	}
	for _, tc := range cases {
		if got := run(tc.conv, tc.agentType, tc.artifactDir, tc.tool, tc.path); got != tc.want {
			t.Errorf("%s: got %q want %q", tc.name, got, tc.want)
		}
	}
}
