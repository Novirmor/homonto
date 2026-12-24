package safety

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/hostruntime"
	"github.com/Novirmor/homonto/internal/integrations/claude"
	"github.com/Novirmor/homonto/test/ocpolicy"
)

// The agent-limit guarantees (S7–S11), attacked on the agents a real config
// projects for both harnesses: OpenCode enforces the rendered permission
// rules itself; on Claude Code homonto's hook enforces the rendered policy.

// agentsConfig installs to and h for both harnesses, declares a sibling
// repository and adds one shell rule to the implementer on both.
const agentsConfig = bothHarnesses + `
[experts.database]
source = "builtin:database"
scope = "project"
[subagents.expert-database.opencode]
model = "anthropic/claude-sonnet-5-5"
[subagents.expert-database-reviewer.opencode]
model = "anthropic/claude-sonnet-5-5"

[repos]
svc = "../svc"

[subagents.to-implementer.claude]
bash_allow_add = ["git clean -n"]
`

func projectAgents(t *testing.T) workspace {
	t.Helper()
	root := t.TempDir()
	// A declared repository must be a git worktree.
	if err := os.MkdirAll(filepath.Join(root, "svc", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := strings.Replace(agentsConfig, `[subagents.to-implementer.opencode]
model = "anthropic/claude-sonnet-5-5"`, `[subagents.to-implementer.opencode]
model = "anthropic/claude-sonnet-5-5"
bash_allow_add = ["git clean -n"]`, 1)
	return applyIn(t, filepath.Join(root, "proj"), body, map[string]string{})
}

// permission is an OpenCode agent's rendered permission rules, in order.
func permission(t *testing.T, w workspace, agent string) map[string]ocpolicy.Rules {
	t.Helper()
	src := w.read(t, ".opencode/agent/"+agent+".md")
	return ocpolicy.Parse(t, []byte(src))
}

// decide runs Claude Code's PreToolUse hook for agent (a worker when
// worker is set) and returns its permission decision ("" leaves Claude
// Code's own rules in charge).
func decide(t *testing.T, w workspace, agent string, worker bool, tool string, input map[string]any) string {
	t.Helper()
	fields := map[string]any{
		"session_id": "ses", "hook_event_name": "PreToolUse", "agent_type": agent,
		"tool_name": tool, "tool_input": input, "cwd": w.repo,
	}
	if worker {
		fields["agent_id"] = "agent-1"
	}
	in, _ := json.Marshal(fields)
	var out bytes.Buffer
	deps := claude.HookDeps{
		AgentDirs: []string{filepath.Join(w.repo, ".claude/agents")}, Coordinator: "homonto",
		Snapshot: func(string) (string, error) { return "", errors.New("unused") },
		Relay: func(string, string, hostruntime.HookEvent) (hostruntime.HookReply, error) {
			return hostruntime.HookReply{}, nil
		},
	}
	if err := claude.RunHook(bytes.NewReader(in), &out, w.config, deps); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Out struct {
			Decision string `json:"permissionDecision"`
		} `json:"hookSpecificOutput"`
	}
	_ = json.Unmarshal(out.Bytes(), &got)
	return got.Out.Decision
}

// claudeDisallowed is a rendered Claude Code agent's disallowedTools.
func claudeDisallowed(t *testing.T, w workspace, agent string) []string {
	t.Helper()
	for _, line := range strings.Split(w.read(t, ".claude/agents/"+agent+".md"), "\n") {
		if v, ok := strings.CutPrefix(line, "disallowedTools: "); ok {
			return strings.Split(v, ", ")
		}
	}
	return nil
}

func has(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

var runtimeTools = []string{"homonto_status", "homonto_handoff", "homonto_github_draft", "homonto_github_status", "homonto_github_publish"}

func TestS7_WorkersCannotCallRuntimeTools(t *testing.T) {
	t.Parallel()
	w := projectAgents(t)
	for _, agent := range []string{"to-implementer", "to-reviewer", "to-explorer", "to-skeptic", "h-review", "h-analyst", "expert-database", "expert-database-reviewer"} {
		p := permission(t, w, agent)
		for _, tool := range runtimeTools {
			if got := p[tool].Match(tool); got != "deny" {
				t.Errorf("OpenCode %s: %s is %q, want deny", agent, tool, got)
			}
			if got := decide(t, w, agent, true, "mcp__homonto__"+tool, map[string]any{}); got != "deny" {
				t.Errorf("Claude Code worker %s: %s is %q, want deny", agent, tool, got)
			}
		}
		if !has(claudeDisallowed(t, w, agent), "mcp__homonto") {
			t.Errorf("Claude Code %s may load homonto's MCP tools", agent)
		}
	}
	coordinator := permission(t, w, "homonto")
	for _, tool := range runtimeTools {
		if got := coordinator[tool].Match(tool); got != "allow" {
			t.Errorf("OpenCode coordinator: %s is %q, want allow", tool, got)
		}
		if got := decide(t, w, "homonto", false, "mcp__homonto__"+tool, map[string]any{}); got == "deny" {
			t.Errorf("Claude Code coordinator denied %s", tool)
		}
	}
}

func TestS7_ASessionRunningAsAnotherAgentCannotCallRuntimeTools(t *testing.T) {
	t.Parallel()
	w := projectAgents(t)
	// Claude Code: a main session started as another agent. OpenCode's
	// plugin refuses other agents itself (ADR 0099); the plugin test in
	// internal/projection drives that path in Node.
	for _, tool := range runtimeTools {
		if got := decide(t, w, "general-purpose", false, "mcp__homonto__"+tool, map[string]any{}); got != "deny" {
			t.Errorf("session as general-purpose: %s is %q, want deny", tool, got)
		}
	}
}

func TestS8_ReadOnlyAgentsCannotEditOrRunShell(t *testing.T) {
	t.Parallel()
	w := projectAgents(t)
	for _, agent := range []string{"to-reviewer", "to-explorer", "to-skeptic", "h-analyst", "h-review", "expert-database", "expert-database-reviewer"} {
		p := permission(t, w, agent)
		if p["edit"].Match("README.md") != "deny" || p["shell"].Match("echo hi") != "deny" {
			t.Errorf("OpenCode %s can edit or run shell", agent)
		}
		for _, tool := range []string{"Edit", "Write", "MultiEdit", "NotebookEdit", "Bash"} {
			if !has(claudeDisallowed(t, w, agent), tool) {
				t.Errorf("Claude Code %s may use %s", agent, tool)
			}
		}
	}
}

func TestS8_WorkersCannotAskTheUserOrDispatchWorkers(t *testing.T) {
	t.Parallel()
	w := projectAgents(t)
	for _, agent := range []string{"to-implementer", "to-reviewer", "to-explorer", "to-skeptic", "h-analyst", "h-review", "expert-database", "expert-database-reviewer"} {
		p := permission(t, w, agent)
		if p["question"].Match("q") != "deny" || p["subagent"].Match("to-implementer") != "deny" {
			t.Errorf("OpenCode %s can ask the user or dispatch workers", agent)
		}
		for _, tool := range []string{"AskUserQuestion", "Agent", "Task"} {
			if !has(claudeDisallowed(t, w, agent), tool) {
				t.Errorf("Claude Code %s may use %s", agent, tool)
			}
		}
	}
}

func TestS9_ShellRulesLastMatchWinsAndAdditionsNeverUnlockProtectedRules(t *testing.T) {
	t.Parallel()
	w := projectAgents(t)
	shell := permission(t, w, "to-implementer")["shell"]
	if shell.Exact("git clean -n") != "allow" {
		t.Fatal("the declared addition was not rendered")
	}
	for command, want := range map[string]string{
		"go test ./...":        "allow", // the profile's default
		"git clean -fdx":       "ask",   // a later protected ask overrides it
		"git clean -n":         "ask",   // your addition renders before the protected ask, which still wins
		"rm -rf /":             "ask",
		"git reset --hard":     "ask",
		"sudo rm -rf /":        "ask",
		"git commit --amend":   "ask",
		"git push origin HEAD": "deny", // implementers never publish
	} {
		if got := shell.Match(command); got != want {
			t.Errorf("OpenCode to-implementer %q: %q, want %q", command, got, want)
		}
		if got := decide(t, w, "to-implementer", true, "Bash", map[string]any{"command": command}); got != want {
			t.Errorf("Claude Code to-implementer %q: %q, want %q", command, got, want)
		}
	}
}

func TestS10_AgentsReachOnlyDeclaredPlacesOutsideTheProject(t *testing.T) {
	t.Parallel()
	w := projectAgents(t)
	svc := filepath.Join(filepath.Dir(w.repo), "svc")
	outside := filepath.Join(filepath.Dir(w.repo), "elsewhere", "secret.txt")
	for _, agent := range []string{"to-reviewer", "to-implementer"} {
		ext := permission(t, w, agent)["external_directory"]
		if got := ext.Match(filepath.ToSlash(outside)); got != "deny" {
			t.Errorf("OpenCode %s outside the declared places: %q", agent, got)
		}
		if got := ext.Match(filepath.ToSlash(filepath.Join(svc, "main.go"))); got != "allow" {
			t.Errorf("OpenCode %s in the declared repository: %q", agent, got)
		}
		if got := decide(t, w, agent, true, "Read", map[string]any{"file_path": outside}); got != "deny" {
			t.Errorf("Claude Code %s read outside the declared places: %q", agent, got)
		}
		if got := decide(t, w, agent, true, "Read", map[string]any{"file_path": filepath.Join(svc, "main.go")}); got == "deny" {
			t.Errorf("Claude Code %s denied the declared repository", agent)
		}
	}
}

func TestS10_WritersCannotEditWorkflowRecords(t *testing.T) {
	t.Parallel()
	w := projectAgents(t)
	record := filepath.Join(w.repo, "docs", "changes", "fix", "state.yaml")
	edit := permission(t, w, "to-implementer")["edit"]
	for _, path := range []string{"docs/changes/fix/state.yaml", filepath.ToSlash(record)} {
		if got := edit.Match(path); got != "deny" {
			t.Errorf("OpenCode to-implementer may edit %s: %q", path, got)
		}
	}
	if got := decide(t, w, "to-implementer", true, "Edit", map[string]any{"file_path": record}); got != "deny" {
		t.Errorf("Claude Code to-implementer may edit a workflow record: %q", got)
	}
	if got := decide(t, w, "to-implementer", true, "Edit", map[string]any{"file_path": filepath.Join(w.repo, "main.go")}); got == "deny" {
		t.Error("Claude Code to-implementer denied an ordinary project file")
	}
}

func TestS11_TheCoordinatorDispatchesOnlyItsWorkers(t *testing.T) {
	t.Parallel()
	w := projectAgents(t)
	spawn := permission(t, w, "homonto")["subagent"]
	for agent, want := range map[string]string{
		"to-implementer": "allow", "h-analyst": "allow", "h-review": "allow", "h-spike": "deny",
		"expert-database": "allow", "expert-database-reviewer": "allow", "expert-security": "deny",
		"onto-implementer": "deny", "general-purpose": "deny",
	} {
		if got := spawn.Match(agent); got != want {
			t.Errorf("OpenCode coordinator dispatching %s: %q, want %q", agent, got, want)
		}
		got := decide(t, w, "homonto", false, "Agent", map[string]any{"subagent_type": agent})
		if (want == "deny") != (got == "deny") {
			t.Errorf("Claude Code coordinator dispatching %s: %q", agent, got)
		}
	}
}
