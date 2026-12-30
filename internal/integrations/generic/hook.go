package generic

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Novirmor/homonto/internal/agentfm"
	"github.com/Novirmor/homonto/internal/hostruntime"
)

const maxHookInput = 16 * 1024 * 1024

// ContextLimit bounds one injected systemMessage string.
const ContextLimit = 10000

// HarnessNotice opens every injected session context on a generic harness.
const HarnessNotice = `## Homonto on Generic Harness
This session runs on a generic harness. Use the harness's native question tool for user decisions, dispatch installed workers by their configured name, and keep homonto_* MCP tools, commits, and publication with the coordinator.
Workflow context is re-added when it changes; call ` + "`homonto_status`" + ` for the full current state.`

// HookInput is the portable hook stdin payload supporting both snake_case and
// camelCase field names.
type HookInput struct {
	Event       string          `json:"event"`
	HookEvent   string          `json:"hookEventName"`
	HookEventSC string          `json:"hook_event_name"`
	SessionID   string          `json:"session_id"`
	SessionIDCC string          `json:"sessionId"`
	AgentID     string          `json:"agent_id"`
	AgentIDCC   string          `json:"agentId"`
	AgentType   string          `json:"agent_type"`
	AgentCamel  string          `json:"agentType"`
	ToolName    string          `json:"tool_name"`
	ToolCamel   string          `json:"toolName"`
	ToolUseID   string          `json:"tool_use_id"`
	ToolUseCC   string          `json:"toolUseId"`
	ToolInput   json.RawMessage `json:"tool_input"`
	ToolInputCC json.RawMessage `json:"toolInput"`
	ToolArgs    json.RawMessage `json:"args"`
	ToolResp    json.RawMessage `json:"tool_response"`
	ToolRespCC  json.RawMessage `json:"toolResponse"`
	Cwd         string          `json:"cwd"`
}

func (h HookInput) event() string {
	if h.Event != "" {
		return h.Event
	}
	if h.HookEvent != "" {
		return h.HookEvent
	}
	return h.HookEventSC
}

func (h HookInput) agentID() string {
	if h.AgentID != "" {
		return h.AgentID
	}
	return h.AgentIDCC
}

func (h HookInput) session() string {
	if h.SessionID != "" {
		return h.SessionID
	}
	return h.SessionIDCC
}

func (h HookInput) agent() string {
	if h.AgentType != "" {
		return h.AgentType
	}
	return h.AgentCamel
}

func (h HookInput) tool() string {
	if h.ToolName != "" {
		return h.ToolName
	}
	return h.ToolCamel
}

func (h HookInput) toolUseID() string {
	if h.ToolUseID != "" {
		return h.ToolUseID
	}
	return h.ToolUseCC
}

func (h HookInput) rawInput() json.RawMessage {
	if len(h.ToolInput) > 0 {
		return h.ToolInput
	}
	if len(h.ToolInputCC) > 0 {
		return h.ToolInputCC
	}
	return h.ToolArgs
}

// HookDeps are the effects a hook needs, injectable for tests.
type HookDeps struct {
	Snapshot    func(configPath string) (string, error)
	Relay       func(configPath string, ev hostruntime.HookEvent) (hostruntime.HookReply, error)
	AgentDirs   []string
	Coordinator string
}

func agentPolicy(dirs []string, agent string) (agentfm.GenericPolicy, bool, error) {
	if agent == "" || strings.ContainsAny(agent, `/\`) || agent == "." || agent == ".." {
		return agentfm.GenericPolicy{}, false, nil
	}
	for _, dir := range dirs {
		data, err := os.ReadFile(filepath.Join(dir, agent+".md"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return agentfm.GenericPolicy{}, false, err
		}
		return agentfm.GenericPolicyOf(data)
	}
	return agentfm.GenericPolicy{}, false, nil
}

// runtimeTool strips the MCP server prefix a harness may add to homonto's own
// tools; ok reports whether the call is one of them.
func runtimeTool(tool string) (name string, ok bool) {
	for _, prefix := range []string{"mcp__homonto__", "mcp_homonto_"} {
		if rest, found := strings.CutPrefix(tool, prefix); found {
			return rest, true
		}
	}
	return tool, strings.HasPrefix(tool, "homonto_")
}

// checkPolicy judges a tool call by its agent's policy. A worker whose role or
// policy cannot be established never gets more than read access. A call with no
// agent identity at all is the main session's.
func checkPolicy(hi HookInput, deps HookDeps, root, tool string, args map[string]any) agentfm.Decision {
	agent := hi.agent()
	worker := hi.agentID() != "" || (agent != "" && agent != deps.Coordinator)
	deny := func(reason string) agentfm.Decision { return agentfm.Decision{Action: "deny", Reason: reason} }
	switch {
	case agent == "" && !worker:
		return agentfm.Decision{}
	case agent == "":
		return agentfm.GenericPolicy{
			ReadOnly: true, Scoped: true, NoBash: true, NoNetwork: true, NoDialogs: true, NoSpawn: true,
		}.Evaluate(tool, args, hi.Cwd, root)
	case worker && agent == deps.Coordinator:
		return deny("worker cannot act as coordinator")
	}
	p, ok, err := agentPolicy(deps.AgentDirs, agent)
	if err != nil || !ok || p.Coordinator == worker {
		return deny("[policy_unavailable] missing or inconsistent agent policy; re-run homonto apply")
	}
	return p.Evaluate(tool, args, hi.Cwd, root)
}

// RunHook reads one hook event from in and writes a JSON decision/context reply
// to out.
func RunHook(in io.Reader, out io.Writer, configPath string, deps HookDeps) error {
	deny := func(reason string) error {
		return writeJSON(out, map[string]any{"decision": "deny", "reason": reason})
	}
	raw, err := io.ReadAll(io.LimitReader(in, maxHookInput+1))
	if err != nil {
		return err
	}
	if len(raw) > maxHookInput {
		return deny("homonto hook input exceeds size limit")
	}
	var hi HookInput
	if err := json.Unmarshal(raw, &hi); err != nil {
		return deny("invalid homonto hook input")
	}

	evName := hi.event()
	tool, runtimeCall := runtimeTool(hi.tool())
	toolInput := hi.rawInput()
	var policy agentfm.Decision
	switch evName {
	case "PreToolUse":
		args := map[string]any{}
		if len(toolInput) > 0 {
			if err := json.Unmarshal(toolInput, &args); err != nil {
				return deny("invalid tool input")
			}
		} else {
			toolInput = json.RawMessage("{}")
		}
		if tool == "" {
			return deny("missing tool name")
		}
		if policy = checkPolicy(hi, deps, filepath.Dir(configPath), tool, args); policy.Action == "deny" {
			return deny(policy.Reason)
		}
	case "SessionStart", "PreInvocation", "PostToolUse", "PostToolUseFailure", "Stop", "SessionEnd":
	default:
		// A tool call under an event name homonto does not know would
		// otherwise pass unchecked.
		if tool != "" {
			return deny("unrecognized hook event for a tool call")
		}
		return nil
	}

	agentID := hi.agentID()
	if agentID == "" && hi.agent() != "" && hi.agent() != deps.Coordinator {
		agentID = hi.agent()
	}
	// The shared runtime correlates questions by their canonical tool name.
	if !runtimeCall {
		switch strings.ToLower(tool) {
		case "question", "ask_question", "askuserquestion":
			tool = "ask_question"
		}
	}
	ev := hostruntime.HookEvent{
		Event:     evName,
		SessionID: hi.session(),
		AgentID:   agentID,
		AgentType: hi.agent(),
		ToolName:  tool,
		ToolUseID: hi.toolUseID(),
		ToolInput: toolInput,
		Response:  hi.ToolResp,
	}
	if len(ev.Response) == 0 {
		ev.Response = hi.ToolRespCC
	}
	contextEvent := evName == "SessionStart" || evName == "PreInvocation"
	var snap *hostruntime.WorkflowSnapshot
	if contextEvent || evName == "Stop" || evName == "SessionEnd" {
		if agentID != "" {
			return nil
		}
		if deps.Snapshot != nil && evName != "SessionEnd" {
			if raw, err := deps.Snapshot(configPath); err == nil {
				if parsed, err := hostruntime.ParseSnapshot(raw, configPath); err == nil {
					snap = &parsed
					if evName == "Stop" {
						ev.Snapshot = json.RawMessage(raw)
					}
				}
			}
		}
		if contextEvent {
			ev.ContextDigest = hostruntime.WorkflowContextDigest(snap, configPath, ContextLimit)
		}
	}
	reply := hostruntime.HookReply{Refresh: contextEvent}
	if deps.Relay != nil {
		r, err := deps.Relay(configPath, ev)
		if err == nil {
			reply = r
		}
	}

	if reply.Deny != "" {
		return deny(reply.Deny)
	}
	if evName == "PreToolUse" && runtimeCall {
		// The MCP server serves every session of this config, so each call
		// must carry the one-time token that binds it to its session.
		if reply.CallToken == "" {
			return deny("homonto runtime unavailable; cannot bind this call to its session")
		}
		decision := "allow"
		if strings.HasSuffix(tool, "_publish") {
			decision = "ask"
		}
		return writeJSON(out, map[string]any{
			"decision":  decision,
			"overwrite": map[string]any{hostruntime.CallTokenKey: reply.CallToken},
		})
	}
	if policy.Action == "ask" {
		return writeJSON(out, map[string]any{"decision": "ask", "reason": policy.Reason})
	}

	message := reply.Context
	if contextEvent {
		message = hostruntime.SessionContext(evName, HarnessNotice, "", snap, configPath, reply, ContextLimit)
	} else if evName == "Stop" {
		message = strings.Join(reply.Notice, "\n")
	}
	if message == "" {
		return nil
	}
	return writeJSON(out, map[string]string{"systemMessage": hostruntime.Bounded(message, ContextLimit)})
}

func writeJSON(w io.Writer, v any) error {
	bw := bufio.NewWriter(w)
	if err := json.NewEncoder(bw).Encode(v); err != nil {
		return err
	}
	return bw.Flush()
}
