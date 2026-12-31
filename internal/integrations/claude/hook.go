package claude

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Novirmor/homonto/internal/agentfm"
	"github.com/Novirmor/homonto/internal/config"
	"github.com/Novirmor/homonto/internal/hostruntime"
)

// maxHookInput bounds one hook's stdin (a tool input or response).
const maxHookInput = 16 * 1024 * 1024

// ContextLimit is Claude Code's cap on one additionalContext string
// (10,000 characters); bytes bound characters from above.
const ContextLimit = 10000

const questionRule = "Whenever you need the user's answer, call `AskUserQuestion`. " + hostruntime.QuestionRule

// HarnessNotice opens every injected session context on Claude Code. The
// shared doctrine names OpenCode's tools; this maps them to Claude Code's and
// names what Claude Code does differently (ADR 0095).
const HarnessNotice = `## Homonto on Claude Code
- ` + questionRule + `
This session runs in Claude Code. The homonto skills and agents name OpenCode's tools; use the Claude Code equivalent:
- OpenCode's built-in ` + "`question`" + ` tool or the native question dialog: AskUserQuestion (one to four questions per call, unavailable in claude -p). A tool permission prompt is not a publication approval.
- Dispatching a worker (OpenCode's task tool): the Agent tool with subagent_type set to the worker's name.
- OpenCode's webfetch: WebFetch. In a session without it, the Agent tool with subagent_type ` + "`web-fetch`" + `.
- homonto_status, homonto_handoff, homonto_scope, homonto_github_draft, homonto_github_status, homonto_github_publish: the same tools under the mcp__homonto__ prefix. Pass each entry of a draft's questionBatches unchanged to its own AskUserQuestion call, in order (a draft above four items has several batches; the first is also its question value).
- OpenCode permission prompts: Claude Code permission prompts. homonto's hook enforces each agent's shell rules, spawn list and record edit denies.
Workflow context is re-added when it changes; call homonto_status for the full current state.`

// HookInput is the subset of a Claude Code hook's stdin the hook reads.
type HookInput struct {
	SessionID    string          `json:"session_id"`
	Event        string          `json:"hook_event_name"`
	AgentID      string          `json:"agent_id"`
	AgentType    string          `json:"agent_type"`
	ToolName     string          `json:"tool_name"`
	ToolUseID    string          `json:"tool_use_id"`
	ToolInput    json.RawMessage `json:"tool_input"`
	ToolResponse json.RawMessage `json:"tool_response"`
	Cwd          string          `json:"cwd"`
	Reason       string          `json:"reason"`
	Error        string          `json:"error"`
}

// HookDeps are the effects a hook needs, injectable for tests.
type HookDeps struct {
	// Snapshot reads the bound workflow snapshot as JSON.
	Snapshot func(configPath string) (string, error)
	// Relay sends an event to the session's runtime server; it fails when
	// no server is listening.
	Relay func(configPath, sessionID string, ev hostruntime.HookEvent) (hostruntime.HookReply, error)
	// AgentDirs are where rendered agents live, searched in order for the
	// running agent's homonto policy.
	AgentDirs []string
	// Coordinator is the agent the runtime tools belong to; empty accepts
	// any main-thread agent.
	Coordinator string
	// Suggest renders a reviewed bash_allow_add snippet for an agent's
	// twice-approved command; nil shows none.
	Suggest func(agent, command string) string
}

// agentPolicy finds the running agent's rendered policy. An agent homonto did
// not render has none; a rendered agent whose file cannot be read or parsed
// fails closed.
func agentPolicy(dirs []string, agent string) (agentfm.ClaudePolicy, bool, error) {
	if agent == "" || strings.ContainsAny(agent, `/\`) || agent == "." || agent == ".." {
		return agentfm.ClaudePolicy{}, false, nil
	}
	for _, dir := range dirs {
		data, err := os.ReadFile(filepath.Join(dir, agent+".md"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return agentfm.ClaudePolicy{}, false, err
		}
		return agentfm.ClaudePolicyOf(data)
	}
	return agentfm.ClaudePolicy{}, false, nil
}

// hasAgentFile reports whether a user or project agent of this name exists.
// A stat that fails for another reason counts as existing: fail closed.
func hasAgentFile(dirs []string, agent string) bool {
	return slices.ContainsFunc(dirs, func(dir string) bool {
		_, err := os.Stat(filepath.Join(dir, agent+".md"))
		return !errors.Is(err, os.ErrNotExist)
	})
}

// projectDir is the project the session runs in: Claude Code's project
// directory, or the config root.
func projectDir(configPath string) string {
	if dir := os.Getenv("CLAUDE_PROJECT_DIR"); filepath.IsAbs(dir) {
		return dir
	}
	return filepath.Dir(configPath)
}

// coordinatorTool names the MCP tools only the coordinator may call.
func coordinatorTool(tool string) bool { return strings.HasPrefix(tool, "mcp__homonto__") }

// RunHook handles one Claude Code hook invocation: it reads the hook input,
// enforces the coordinator-only runtime tools and the running agent's
// policy, relays the event to the session's runtime server, and writes the
// hook output. It never blocks the harness on an unavailable runtime;
// anything that needs it then fails closed in the runtime's own tools.
func RunHook(in io.Reader, out io.Writer, configPath string, deps HookDeps) error {
	if !filepath.IsAbs(configPath) || filepath.Clean(configPath) != configPath {
		return errors.New("hook: bound absolute config path required")
	}
	var input HookInput
	if err := json.NewDecoder(io.LimitReader(in, maxHookInput)).Decode(&input); err != nil {
		return errors.New("hook: invalid hook input")
	}
	if input.SessionID == "" || len(input.SessionID) > 256 {
		return errors.New("hook: missing session id")
	}
	// A main-thread event may omit agent_type. Use the same projected
	// coordinator for its policy as for runtime access, never for a child.
	if input.AgentID == "" && input.AgentType == "" {
		input.AgentType = deps.Coordinator
	}
	ev := hostruntime.HookEvent{
		Event: input.Event, AgentID: input.AgentID, AgentType: input.AgentType, ToolName: input.ToolName,
		ToolUseID: input.ToolUseID, ToolInput: input.ToolInput, Response: input.ToolResponse, Reason: input.Reason, Error: input.Error,
	}

	// Coordinator-only tool access (ADR 0047): a worker never reaches the
	// workflow or hosting tools, whatever its agent file says.
	if input.Event == "PreToolUse" && coordinatorTool(input.ToolName) {
		if input.AgentID != "" {
			return writeHook(out, input.Event, "", "[wrong_agent] homonto tools are coordinator-only; worker "+strconv.Quote(input.AgentType)+" cannot call "+input.ToolName)
		}
		if deps.Coordinator != "" && input.AgentType != deps.Coordinator {
			return writeHook(out, input.Event, "", "[wrong_agent] homonto tools are coordinator-only: expected="+strconv.Quote(deps.Coordinator)+", observed="+strconv.Quote(input.AgentType)+"; run the session as the coordinator agent")
		}
	}
	// The running agent's shell, path and spawn rules (agent-tool-limits,
	// shell-rules): a deny ends the call here; allow and ask stand unless the
	// core denies.
	var policy agentfm.Decision
	if input.Event == "PreToolUse" {
		p, ok, err := agentPolicy(deps.AgentDirs, input.AgentType)
		if err != nil {
			return writeHook(out, input.Event, "", "[policy_unavailable] homonto cannot read this agent's policy; re-run homonto apply")
		}
		if ok {
			var args map[string]any
			_ = json.Unmarshal(input.ToolInput, &args)
			// The exemption is for the built-in agent: one defined under its
			// name may hold any tool, so the spawn list judges it.
			if p.WebFetch && hasAgentFile(deps.AgentDirs, agentfm.ClaudeWebFetchAgent) {
				p.WebFetch = false
			}
			root := projectDir(configPath)
			policy = p.Evaluate(input.ToolName, args, input.Cwd, root)
			if policy.Action == "deny" {
				if policy.Reason == agentfm.ClaudeExternalScopeDenial && input.AgentID == "" &&
					(deps.Coordinator == "" || input.AgentType == deps.Coordinator) {
					policy.Reason += workspaceScratchHint(configPath, root, input, p)
				}
				return writeHook(out, input.Event, "", policy.Reason)
			}
		}
	}
	mainContext := input.AgentID == "" && (deps.Coordinator == "" || input.AgentType == deps.Coordinator) &&
		(input.Event == "SessionStart" || input.Event == "UserPromptSubmit")
	var snap *hostruntime.WorkflowSnapshot
	var rawSnapshot string
	if mainContext || (input.AgentID == "" && input.Event == "Stop") {
		if raw, err := deps.Snapshot(configPath); err == nil {
			if s, err := hostruntime.ParseSnapshot(raw, configPath); err == nil {
				snap, rawSnapshot = &s, raw
			}
		}
	}
	if mainContext {
		ev.ContextDigest = hostruntime.WorkflowContextDigest(snap, configPath, ContextLimit)
	}
	if input.Event == "Stop" {
		ev.Snapshot = json.RawMessage(rawSnapshot)
	}
	reply, relayErr := deps.Relay(configPath, input.SessionID, ev)
	if relayErr != nil {
		// Without the runtime there is no handback, draft state or memory of
		// what the session saw: inject at session start only.
		reply = hostruntime.HookReply{}
	}
	switch input.Event {
	case "SessionStart", "UserPromptSubmit":
		// Startup, resume, clear and compaction re-inject the tool map, the
		// policy and the recovery snapshot (ADR 0064); a prompt re-injects
		// them when the workflow or draft state changed since, as OpenCode
		// refreshes them on every request.
		if !mainContext {
			return nil
		}
		return writeHook(out, input.Event, hostruntime.SessionContext(input.Event, HarnessNotice, questionRule, snap, configPath, reply, ContextLimit), "")
	case "Stop":
		return writeNotice(out, reply.Notice)
	case "PreToolUse":
		if reply.Deny != "" {
			return writeHook(out, input.Event, "", reply.Deny)
		}
		return writeDecision(out, policy.Action)
	default:
		var message string
		if reply.Suggest != "" && deps.Suggest != nil {
			agent := input.AgentType
			if agent == "" {
				agent = deps.Coordinator
			}
			message = deps.Suggest(agent, reply.Suggest)
		}
		return writeOutput(out, input.Event, reply.Context, "", message)
	}
}

// workspaceScratchHint only describes an alternative; the original call is
// still denied. A config root can differ from Claude Code's project root.
func workspaceScratchHint(configPath, root string, input HookInput, policy agentfm.ClaudePolicy) string {
	dir, err := config.ReadTmp(configPath)
	switch {
	case err != nil:
		return ""
	case dir == "":
		return ". For temporary files, declare [tmp] in homonto.toml and run `homonto apply` to create the workspace scratch directory."
	case policy.Evaluate(input.ToolName, map[string]any{"file_path": dir}, input.Cwd, root).Action == "deny":
		return ""
	default:
		return ". For temporary files, use the workspace [tmp] directory " + strconv.Quote(dir) + " (`homonto apply` creates it)."
	}
}

// writeNotice shows idle notifications to the user.
func writeNotice(out io.Writer, lines []string) error {
	if len(lines) == 0 {
		return nil
	}
	return json.NewEncoder(out).Encode(map[string]any{"systemMessage": hostruntime.Bounded("homonto: "+strings.Join(lines, "\nhomonto: "), 4000)})
}

// writeDecision emits an allow or ask decision; anything else leaves the
// harness's own permission rules in charge.
func writeDecision(out io.Writer, action string) error {
	if action != "allow" && action != "ask" {
		return nil
	}
	return json.NewEncoder(out).Encode(map[string]any{"hookSpecificOutput": map[string]any{
		"hookEventName": "PreToolUse", "permissionDecision": action,
		"permissionDecisionReason": "homonto policy for this agent",
	}})
}

// writeHook emits the hook's JSON output, or nothing when there is nothing to say.
func writeHook(out io.Writer, event, context, deny string) error {
	return writeOutput(out, event, context, deny, "")
}

// writeOutput emits a denial or model context, plus an optional message shown
// to the user.
func writeOutput(out io.Writer, event, context, deny, message string) error {
	doc := map[string]any{}
	specific := map[string]any{"hookEventName": event}
	switch {
	case deny != "":
		specific["permissionDecision"] = "deny"
		specific["permissionDecisionReason"] = deny
		doc["hookSpecificOutput"] = specific
	case context != "":
		specific["additionalContext"] = hostruntime.Bounded(context, ContextLimit)
		doc["hookSpecificOutput"] = specific
	}
	if message != "" {
		doc["systemMessage"] = hostruntime.Bounded(message, 4000)
	}
	if len(doc) == 0 {
		return nil
	}
	return json.NewEncoder(out).Encode(doc)
}
