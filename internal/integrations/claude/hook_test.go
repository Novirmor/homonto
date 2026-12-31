package claude

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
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

func TestClaudeUnnamedMainThreadUsesInstalledPolicy(t *testing.T) {
	dir := t.TempDir()
	writePolicyAgent(t, dir, "lead", agentfm.ClaudePolicy{Bash: []agentfm.PolicyRule{
		{Pattern: "homonto *", Action: "allow"}, {Pattern: "homonto worktree remove*", Action: "ask"},
	}})
	deps := HookDeps{
		AgentDirs: []string{dir}, Coordinator: "lead",
		Relay: func(_, _ string, ev hostruntime.HookEvent) (hostruntime.HookReply, error) {
			return hostruntime.HookReply{}, nil
		},
	}
	for _, tc := range []struct{ id, name, command, want string }{
		{"", "", "homonto workflow snapshot --json", "allow"},
		{"", "", "homonto worktree remove w", "ask"},
		{"worker", "", "homonto workflow snapshot --json", ""},
		{"", "another", "homonto workflow snapshot --json", ""},
	} {
		var out bytes.Buffer
		in := hookInput(map[string]any{
			"hook_event_name": "PreToolUse", "agent_id": tc.id, "agent_type": tc.name,
			"tool_name": "Bash", "tool_input": map[string]string{"command": tc.command},
		})
		if err := RunHook(in, &out, testConfig, deps); err != nil {
			t.Fatal(err)
		}
		if tc.want == "" && out.Len() != 0 || tc.want != "" && !strings.Contains(out.String(), `"permissionDecision":"`+tc.want+`"`) {
			t.Errorf("%+v: %s", tc, out.String())
		}
	}
}

func TestClaudeHookPointsCoordinatorToWorkspaceScratch(t *testing.T) {
	root, external := t.TempDir(), t.TempDir()
	configPath := filepath.Join(root, "homonto.toml")
	scratchpad := filepath.Join(external, "claude-1000", "session", "scratchpad", "note.md")
	records := filepath.Join(external, "records")
	workspaceScratch := filepath.Join(root, "scratch", "notes")
	writePolicyAgent(t, root, "homonto", agentfm.ClaudePolicy{Scoped: true, ExternalDeny: []string{records}})
	t.Setenv("CLAUDE_PROJECT_DIR", root)
	deps := HookDeps{
		AgentDirs:   []string{root},
		Coordinator: "homonto",
		Relay: func(string, string, hostruntime.HookEvent) (hostruntime.HookReply, error) {
			return hostruntime.HookReply{}, nil
		},
	}
	for _, tc := range []struct {
		name, config, agentID, path, hint string
		denied                            bool
	}{
		{"configured", "[tmp]\ndir = 'scratch/notes'\n", "", scratchpad, strconv.Quote(workspaceScratch), true},
		{"default", "[tmp]\n", "", scratchpad, strconv.Quote(filepath.Join(root, ".tmp")), true},
		{"not configured", "", "", scratchpad, "declare [tmp]", true},
		{"worker", "[tmp]\n", "worker", scratchpad, "", true},
		{"records", "[tmp]\n", "", filepath.Join(records, "rules.md"), "", true},
		{"workspace scratch", "[tmp]\ndir = 'scratch/notes'\n", "", filepath.Join(workspaceScratch, "note.md"), "", false},
		{"invalid config", "[tmp]\ndir = '../outside'\n", "", scratchpad, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(configPath, []byte(tc.config), 0o644); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if err := RunHook(hookInput(map[string]any{
				"hook_event_name": "PreToolUse", "agent_id": tc.agentID, "agent_type": "homonto",
				"cwd": root, "tool_name": "Read", "tool_input": map[string]any{"file_path": tc.path},
			}), &out, configPath, deps); err != nil {
				t.Fatal(err)
			}
			if !tc.denied {
				if out.Len() != 0 {
					t.Fatalf("workspace scratch must remain up to Claude Code's permissions: %s", &out)
				}
				return
			}
			var got struct {
				Output struct {
					Decision string `json:"permissionDecision"`
					Reason   string `json:"permissionDecisionReason"`
				} `json:"hookSpecificOutput"`
			}
			if err := json.Unmarshal(out.Bytes(), &got); err != nil || got.Output.Decision != "deny" {
				t.Fatalf("expected a refusal: %v %s", err, &out)
			}
			reason := got.Output.Reason
			if tc.hint == "" {
				if strings.Contains(reason, "[tmp]") {
					t.Errorf("unexpected scratch guidance: %s", reason)
				}
			} else if !strings.Contains(reason, tc.hint) || !strings.Contains(reason, "homonto apply") {
				t.Errorf("missing scratch guidance %q: %s", tc.hint, reason)
			}
		})
	}
}

func TestClaudeHookJudgesMonitorByTheShellRules(t *testing.T) {
	if !slices.Contains(strings.Split(PolicyMatcher, "|"), "Monitor") {
		t.Fatalf("the policy hook does not see Monitor: %s", PolicyMatcher)
	}
	dir := t.TempDir()
	writePolicyAgent(t, dir, "worker", agentfm.ClaudePolicy{Bash: []agentfm.PolicyRule{{Pattern: "*", Action: "allow"}, {Pattern: "make*", Action: "ask"}, {Pattern: "git push*", Action: "deny"}}})
	for _, tc := range []struct {
		input map[string]any
		want  string
	}{
		{map[string]any{"command": "go test ./..."}, "allow"},
		{map[string]any{"command": "make"}, "ask"},
		{map[string]any{"command": "git push origin"}, "deny"},
		{map[string]any{"ws": map[string]any{"url": "wss://example.com"}}, ""},
	} {
		if got := preToolDecision(t, []string{dir}, "worker", "Monitor", tc.input); got != tc.want {
			t.Errorf("%v: %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestClaudeHookWebFetchExemptionIsForTheBuiltinAgentOnly(t *testing.T) {
	// Each case: the agent's policy, whether an agent file named web-fetch
	// shadows the built-in, and the dispatch the hook must refuse or leave be.
	spawn := []string{"onto-reviewer"}
	listed := []string{"onto-reviewer", "web-fetch"}
	for _, tc := range []struct {
		name     string
		policy   agentfm.ClaudePolicy
		shadow   bool
		dispatch string
		want     string
	}{
		{"built-in", agentfm.ClaudePolicy{Spawn: &spawn, WebFetch: true}, false, "web-fetch", ""},
		{"network denied", agentfm.ClaudePolicy{Spawn: &spawn}, false, "web-fetch", "deny"},
		{"shadowed", agentfm.ClaudePolicy{Spawn: &spawn, WebFetch: true}, true, "web-fetch", "deny"},
		{"shadowed but listed", agentfm.ClaudePolicy{Spawn: &listed, WebFetch: true}, true, "web-fetch", ""},
		{"other target", agentfm.ClaudePolicy{Spawn: &spawn, WebFetch: true}, false, "general-purpose", "deny"},
	} {
		// The shadowing file may sit in any searched directory.
		project, user := t.TempDir(), t.TempDir()
		writePolicyAgent(t, project, "worker", tc.policy)
		if tc.shadow {
			if err := os.WriteFile(filepath.Join(user, "web-fetch.md"), []byte("---\nname: web-fetch\n---\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		input := map[string]any{"subagent_type": tc.dispatch}
		if got := preToolDecision(t, []string{project, user}, "worker", "Agent", input); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	// A directory that cannot be searched counts as shadowing.
	project := t.TempDir()
	writePolicyAgent(t, project, "worker", agentfm.ClaudePolicy{Spawn: &spawn, WebFetch: true})
	notADir := filepath.Join(project, "worker.md")
	if got := preToolDecision(t, []string{project, notADir}, "worker", "Agent", map[string]any{"subagent_type": "web-fetch"}); got != "deny" {
		t.Errorf("an unanswerable stat must fail closed: %q", got)
	}
}

func writePolicyAgent(t *testing.T, dir, name string, p agentfm.ClaudePolicy) {
	t.Helper()
	data := "---\nname: " + name + "\nhomonto_policy: \"" + agentfm.EncodeClaudePolicy(p) + "\"\n---\nbody\n"
	if err := os.WriteFile(filepath.Join(dir, name+".md"), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// preToolDecision runs one worker tool call through the hook and returns its
// permission decision, "" when the hook leaves it to Claude Code.
func preToolDecision(t *testing.T, dirs []string, agent, tool string, input map[string]any) string {
	t.Helper()
	deps := HookDeps{
		AgentDirs: dirs, Snapshot: func(string) (string, error) { return "", errors.New("unused") },
		Relay: func(string, string, hostruntime.HookEvent) (hostruntime.HookReply, error) {
			return hostruntime.HookReply{}, nil
		},
	}
	var out bytes.Buffer
	in, err := json.Marshal(map[string]any{
		"session_id": "s", "hook_event_name": "PreToolUse", "agent_id": "a", "agent_type": agent,
		"tool_name": tool, "tool_input": input,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := RunHook(bytes.NewReader(in), &out, testConfig, deps); err != nil {
		t.Fatal(err)
	}
	var got struct {
		HookSpecificOutput struct {
			PermissionDecision string `json:"permissionDecision"`
		} `json:"hookSpecificOutput"`
	}
	if out.Len() > 0 {
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
	}
	return got.HookSpecificOutput.PermissionDecision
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
		Coordinator: "homonto",
		Snapshot:    func(string) (string, error) { return snap, nil },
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
	if !strings.Contains(out, "Health findings (1)") || !strings.Contains(out, `\"draftID\":\"d\"`) || strings.Contains(out, "Homonto on Claude Code") ||
		!strings.Contains(out, "call `AskUserQuestion`") || !strings.Contains(out, "single clarification") {
		t.Fatalf("refreshed prompt context: %s", out)
	}
	if out := run(map[string]any{"hook_event_name": "UserPromptSubmit", "agent_id": "worker"}); out != "" {
		t.Fatalf("worker received coordinator prompt: %s", out)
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
