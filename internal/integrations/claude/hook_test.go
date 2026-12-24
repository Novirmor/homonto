package claude

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/agentfm"
	"github.com/Novirmor/homonto/internal/hostruntime"
)

const testConfig = "/ws/homonto.toml"

func hookInput(fields map[string]any) *bytes.Reader {
	if _, ok := fields["session_id"]; !ok {
		fields["session_id"] = "ses"
	}
	b, _ := json.Marshal(fields)
	return bytes.NewReader(b)
}

func TestClaudeHookInjectsContextAndGuardsTools(t *testing.T) {
	snap, _ := json.Marshal(hostruntime.WorkflowSnapshot{ConfigPath: testConfig, Changes: []hostruntime.SnapshotChange{{Identity: "id-one", Status: "active", Path: "docs/changes/one", Workflow: "onto", Name: "one", Phase: "build", TasksCompleted: 1, TasksTotal: 2, Pending: []string{"verify"}}}, Findings: []hostruntime.SnapshotFinding{}})
	var relayed []hostruntime.HookEvent
	deps := HookDeps{
		Snapshot: func(string) (string, error) { return string(snap), nil },
		Relay: func(_, session string, ev hostruntime.HookEvent) (hostruntime.HookReply, error) {
			relayed = append(relayed, ev)
			if ev.Event == "SessionStart" {
				return hostruntime.HookReply{Context: "## Homonto worker permission blocks\n- worker"}, nil
			}
			if ev.ToolName == "AskUserQuestion" {
				return hostruntime.HookReply{Deny: "[question_preanswered] no"}, nil
			}
			return hostruntime.HookReply{}, nil
		},
	}
	var out bytes.Buffer
	if err := RunHook(hookInput(map[string]any{"hook_event_name": "SessionStart", "source": "compact"}), &out, testConfig, deps); err != nil {
		t.Fatal(err)
	}
	var got struct {
		HookSpecificOutput struct {
			HookEventName      string `json:"hookEventName"`
			AdditionalContext  string `json:"additionalContext"`
			PermissionDecision string `json:"permissionDecision"`
			Reason             string `json:"permissionDecisionReason"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	ctx := got.HookSpecificOutput.AdditionalContext
	if got.HookSpecificOutput.HookEventName != "SessionStart" || !strings.HasPrefix(ctx, HarnessNotice+"\n\n"+hostruntime.ContinuationPolicy) ||
		!strings.Contains(ctx, "## Homonto workflow context") || !strings.HasSuffix(ctx, "- worker") || len(ctx) > ContextLimit {
		t.Fatalf("session start context: %q", ctx)
	}

	out.Reset()
	deps.Snapshot = func(string) (string, error) { return "", errors.New("no") }
	_ = RunHook(hookInput(map[string]any{"hook_event_name": "SessionStart", "source": "startup"}), &out, testConfig, deps)
	if !strings.Contains(out.String(), "Workflow observation unavailable") || strings.Contains(out.String(), "execution continuity") {
		t.Fatalf("unavailable snapshot: %s", out.String())
	}

	out.Reset()
	before := len(relayed)
	_ = RunHook(hookInput(map[string]any{
		"hook_event_name": "PreToolUse", "agent_id": "a1", "agent_type": "onto-skeptic",
		"tool_name": "mcp__homonto__homonto_status",
	}), &out, testConfig, deps)
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || got.HookSpecificOutput.PermissionDecision != "deny" ||
		!strings.Contains(got.HookSpecificOutput.Reason, "[wrong_agent]") || len(relayed) != before {
		t.Fatalf("worker reached a coordinator tool: %s", out.String())
	}

	out.Reset()
	_ = RunHook(hookInput(map[string]any{"hook_event_name": "PreToolUse", "tool_name": "AskUserQuestion", "tool_use_id": "t"}), &out, testConfig, deps)
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || got.HookSpecificOutput.PermissionDecision != "deny" {
		t.Fatalf("core denial not applied: %s", out.String())
	}

	out.Reset()
	deps.Relay = func(string, string, hostruntime.HookEvent) (hostruntime.HookReply, error) {
		return hostruntime.HookReply{}, errors.New("no server")
	}
	if err := RunHook(hookInput(map[string]any{"hook_event_name": "PostToolUse", "tool_name": "Bash"}), &out, testConfig, deps); err != nil || out.Len() != 0 {
		t.Fatalf("an unavailable core must not block the harness: %v %q", err, out.String())
	}
	if err := RunHook(strings.NewReader("{}"), &out, testConfig, deps); err == nil {
		t.Fatal("hook without a session accepted")
	}
}

func TestClaudeHookEnforcesTheRunningAgentsPolicy(t *testing.T) {
	dir := t.TempDir()
	policy := agentfm.EncodeClaudePolicy(agentfm.ClaudePolicy{Bash: []agentfm.PolicyRule{{Pattern: "*", Action: "ask"}, {Pattern: "go test*", Action: "allow"}, {Pattern: "git push*", Action: "deny"}}})
	if err := os.WriteFile(filepath.Join(dir, "onto-implementer.md"), []byte("---\nname: onto-implementer\nhomonto_policy: \""+policy+"\"\n---\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	deps := HookDeps{
		AgentDirs: []string{dir}, Snapshot: func(string) (string, error) { return "", errors.New("unused") },
		Relay: func(string, string, hostruntime.HookEvent) (hostruntime.HookReply, error) {
			return hostruntime.HookReply{}, nil
		},
	}
	decide := func(agent, command string) string {
		var out bytes.Buffer
		in, _ := json.Marshal(map[string]any{
			"session_id": "s", "hook_event_name": "PreToolUse", "agent_id": "a", "agent_type": agent,
			"tool_name": "Bash", "tool_input": map[string]any{"command": command},
		})
		if err := RunHook(bytes.NewReader(in), &out, testConfig, deps); err != nil {
			t.Fatal(err)
		}
		var got struct {
			HookSpecificOutput struct {
				PermissionDecision string `json:"permissionDecision"`
			} `json:"hookSpecificOutput"`
		}
		_ = json.Unmarshal(out.Bytes(), &got)
		return got.HookSpecificOutput.PermissionDecision
	}
	for cmd, want := range map[string]string{"go test ./...": "allow", "git push origin": "deny", "make": "ask"} {
		if got := decide("onto-implementer", cmd); got != want {
			t.Errorf("%q: %q, want %q", cmd, got, want)
		}
	}
	if got := decide("someone-else", "git push origin"); got != "" {
		t.Errorf("an agent homonto did not render has no policy: %q", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken.md"), []byte("---\nhomonto_policy: \"%%%\"\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := decide("broken", "ls"); got != "deny" {
		t.Errorf("an unreadable policy must fail closed: %q", got)
	}
}

func TestClaudeHookKeepsRuntimeToolsWithTheCoordinator(t *testing.T) {
	deps := HookDeps{
		Coordinator: "homonto", Snapshot: func(string) (string, error) { return "", errors.New("unused") },
		Relay: func(string, string, hostruntime.HookEvent) (hostruntime.HookReply, error) {
			return hostruntime.HookReply{}, nil
		},
	}
	for agent, denied := range map[string]bool{"homonto": false, "": false, "general-purpose": true} {
		var out bytes.Buffer
		in, _ := json.Marshal(map[string]any{"session_id": "s", "hook_event_name": "PreToolUse", "agent_type": agent, "tool_name": "mcp__homonto__homonto_status"})
		if err := RunHook(bytes.NewReader(in), &out, testConfig, deps); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(out.String(), "wrong_agent"); got != denied {
			t.Errorf("main agent %q: denied=%v (%s)", agent, got, out.String())
		}
	}
}

func TestHookRefreshesPromptContextAndShowsIdleNotices(t *testing.T) {
	snap := `{"configPath":"/ws/homonto.toml","changes":[],"findings":[{"workflow":"to","message":"m"}]}`
	var reply hostruntime.HookReply
	var seen []hostruntime.HookEvent
	deps := HookDeps{
		Snapshot: func(string) (string, error) { return snap, nil },
		Relay: func(_, _ string, ev hostruntime.HookEvent) (hostruntime.HookReply, error) {
			seen = append(seen, ev)
			return reply, nil
		},
	}
	run := func(fields map[string]any) string {
		var out bytes.Buffer
		if err := RunHook(hookInput(fields), &out, testConfig, deps); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	if out := run(map[string]any{"hook_event_name": "UserPromptSubmit"}); out != "" || seen[0].ContextDigest == "" {
		t.Fatalf("an unchanged prompt must inject nothing: %q %+v", out, seen)
	}
	reply = hostruntime.HookReply{Refresh: true, Drafts: []string{`{"drafts":[{"draftID":"d","items":[]}]}`}}
	out := run(map[string]any{"hook_event_name": "UserPromptSubmit"})
	if !strings.Contains(out, "Health findings (1)") || !strings.Contains(out, `\"draftID\":\"d\"`) || strings.Contains(out, "Homonto on Claude Code") {
		t.Fatalf("refreshed prompt context: %s", out)
	}
	reply = hostruntime.HookReply{Notice: []string{"to: fix is active at do"}}
	if out := run(map[string]any{"hook_event_name": "Stop"}); !strings.Contains(out, `"systemMessage":"homonto: to: fix is active at do"`) || string(seen[len(seen)-1].Snapshot) != snap {
		t.Fatalf("stop notice: %s", out)
	}
}

func TestHookShowsSuggestionsAlongsideContext(t *testing.T) {
	deps := HookDeps{
		Coordinator: "homonto",
		Snapshot:    func(string) (string, error) { return "", errors.New("unused") },
		Relay: func(string, string, hostruntime.HookEvent) (hostruntime.HookReply, error) {
			return hostruntime.HookReply{Suggest: "make check", Context: "## Homonto worker permission blocks"}, nil
		},
		Suggest: func(agent, command string) string { return agent + ": " + command },
	}
	var out bytes.Buffer
	if err := RunHook(hookInput(map[string]any{"hook_event_name": "PostToolUse", "tool_name": "Agent"}), &out, testConfig, deps); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"systemMessage":"homonto: make check"`) || !strings.Contains(out.String(), "worker permission blocks") {
		t.Fatalf("output: %s", out.String())
	}
}
