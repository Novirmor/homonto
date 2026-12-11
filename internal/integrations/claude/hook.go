package claude

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Novirmor/homonto/internal/agentfm"
	"github.com/Novirmor/homonto/internal/hostruntime"
)

// maxHookInput bounds one hook's stdin (a tool input or response).
const maxHookInput = 16 * 1024 * 1024

// ContextLimit is Claude Code's cap on one additionalContext string
// (10,000 characters); bytes bound characters from above.
const ContextLimit = 10000

// HarnessNotice opens every injected session context on Claude Code. The
// shared doctrine names OpenCode's tools; this maps them to Claude Code's and
// names the gaps an experimental harness leaves (ADR 0095).
const HarnessNotice = `## Homonto on Claude Code (experimental)
This session runs in Claude Code. The homonto skills and agents name OpenCode's tools; use the Claude Code equivalent:
- OpenCode's built-in ` + "`question`" + ` tool or the native question dialog: AskUserQuestion (one to four questions per call). Without it (claude -p), report the decision as pending instead of asking another way.
- Dispatching a worker (OpenCode's task tool): the Agent tool with subagent_type set to the worker's name.
- homonto_status, homonto_handoff, homonto_github_draft, homonto_github_status, homonto_github_publish: the same tools under the mcp__homonto__ prefix. Pass a draft's ` + "`question`" + ` value unchanged as the AskUserQuestion input; a draft holds at most four items.
- OpenCode permission prompts: Claude Code permission prompts. homonto's hook enforces each agent's shell rules, spawn list and record edit denies.
Workflow context is refreshed only at start, resume, /clear and compaction; call homonto_status for the current state. There is no status panel.`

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
	ev := hostruntime.HookEvent{Event: input.Event, AgentID: input.AgentID, AgentType: input.AgentType, ToolName: input.ToolName,
		ToolUseID: input.ToolUseID, ToolInput: input.ToolInput, Response: input.ToolResponse, Reason: input.Reason, Error: input.Error}

	// Coordinator-only tool access (ADR 0047): a worker never reaches the
	// workflow or hosting tools, whatever its agent file says.
	if input.Event == "PreToolUse" && coordinatorTool(input.ToolName) {
		if input.AgentID != "" {
			return writeHook(out, input.Event, "", "[wrong_agent] homonto tools are coordinator-only; worker "+strconv.Quote(input.AgentType)+" cannot call "+input.ToolName)
		}
		if deps.Coordinator != "" && input.AgentType != "" && input.AgentType != deps.Coordinator {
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
			policy = p.Evaluate(input.ToolName, args, input.Cwd)
			if policy.Action == "deny" {
				return writeHook(out, input.Event, "", policy.Reason)
			}
		}
	}
	reply, relayErr := deps.Relay(configPath, input.SessionID, ev)
	if relayErr != nil {
		reply = hostruntime.HookReply{}
	}
	switch input.Event {
	case "SessionStart":
		// Startup, resume, clear and compaction all re-inject the policy and
		// the recovery snapshot (ADR 0064).
		var snap *hostruntime.WorkflowSnapshot
		if raw, err := deps.Snapshot(configPath); err == nil {
			if s, err := hostruntime.ParseSnapshot(raw, configPath); err == nil {
				snap = &s
			}
		}
		blocks := hostruntime.ContextBlocksWithin(snap, configPath, reply.Context, ContextLimit-len(HarnessNotice)-2)
		return writeHook(out, input.Event, joinContext(append([]string{HarnessNotice}, blocks...)), "")
	case "PreToolUse":
		if reply.Deny != "" {
			return writeHook(out, input.Event, "", reply.Deny)
		}
		return writeDecision(out, policy.Action)
	default:
		return writeHook(out, input.Event, reply.Context, "")
	}
}

// writeDecision emits an allow or ask decision; anything else leaves the
// harness's own permission rules in charge.
func writeDecision(out io.Writer, action string) error {
	if action != "allow" && action != "ask" {
		return nil
	}
	return json.NewEncoder(out).Encode(map[string]any{"hookSpecificOutput": map[string]any{
		"hookEventName": "PreToolUse", "permissionDecision": action,
		"permissionDecisionReason": "homonto policy for this agent"}})
}

func joinContext(blocks []string) string { return strings.Join(blocks, "\n\n") }

// writeHook emits the hook's JSON output, or nothing when there is nothing to say.
func writeHook(out io.Writer, event, context, deny string) error {
	specific := map[string]any{"hookEventName": event}
	switch {
	case deny != "":
		specific["permissionDecision"] = "deny"
		specific["permissionDecisionReason"] = deny
	case context != "":
		specific["additionalContext"] = hostruntime.Bounded(context, ContextLimit)
	default:
		return nil
	}
	return json.NewEncoder(out).Encode(map[string]any{"hookSpecificOutput": specific})
}
