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
	SessionID   string          `json:"session_id"`
	SessionIDCC string          `json:"sessionId"`
	AgentID     string          `json:"agent_id"`
	AgentType   string          `json:"agent_type"`
	AgentCamel  string          `json:"agentType"`
	ToolName    string          `json:"tool_name"`
	ToolCamel   string          `json:"toolName"`
	ToolUseID   string          `json:"tool_use_id"`
	ToolUseCC   string          `json:"toolUseId"`
	ToolInput   json.RawMessage `json:"tool_input"`
	ToolArgs    json.RawMessage `json:"args"`
	ToolResp    json.RawMessage `json:"tool_response"`
	Cwd         string          `json:"cwd"`
}

func (h HookInput) event() string {
	if h.Event != "" {
		return h.Event
	}
	return h.HookEvent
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

// RunHook reads one hook event from in and writes a JSON decision/context reply
// to out.
func RunHook(in io.Reader, out io.Writer, configPath string, deps HookDeps) error {
	raw, err := io.ReadAll(io.LimitReader(in, maxHookInput+1))
	if err != nil {
		return err
	}
	if len(raw) > maxHookInput {
		return writeJSON(out, map[string]any{"decision": "deny", "reason": "homonto hook input exceeds size limit"})
	}
	var hi HookInput
	if err := json.Unmarshal(raw, &hi); err != nil {
		return writeJSON(out, map[string]any{"decision": "deny", "reason": "invalid homonto hook input"})
	}

	evName := hi.event()
	agent := hi.agent()
	tool := hi.tool()
	var args map[string]any
	if len(hi.rawInput()) > 0 {
		_ = json.Unmarshal(hi.rawInput(), &args)
	}

	if evName == "PreToolUse" {
		if (strings.HasPrefix(tool, "homonto_") || strings.HasPrefix(tool, "mcp__homonto__")) &&
			deps.Coordinator != "" && agent != "" && agent != deps.Coordinator {
			return writeJSON(out, map[string]any{
				"decision": "deny",
				"reason":   "only the homonto coordinator may call homonto runtime tools",
			})
		}
		if agent != "" {
			policy, ok, err := agentPolicy(deps.AgentDirs, agent)
			if err != nil {
				return writeJSON(out, map[string]any{
					"decision": "deny",
					"reason":   "homonto policy unreadable: " + err.Error(),
				})
			}
			if ok {
				d := policy.Evaluate(tool, args, hi.Cwd, filepath.Dir(configPath))
				if d.Action == "deny" || d.Action == "ask" {
					return writeJSON(out, map[string]any{
						"decision": d.Action,
						"reason":   d.Reason,
					})
				}
			}
		}
	}

	var reply hostruntime.HookReply
	if deps.Relay != nil && (evName == "SessionStart" || evName == "PreInvocation" || evName == "Stop" || evName == "PreToolUse" || evName == "PostToolUse") {
		r, err := deps.Relay(configPath, hostruntime.HookEvent{
			Event:     evName,
			SessionID: hi.session(),
			AgentID:   hi.AgentID,
			AgentType: agent,
			ToolName:  tool,
			ToolUseID: hi.toolUseID(),
			ToolInput: hi.rawInput(),
			Response:  hi.ToolResp,
		})
		if err == nil {
			reply = r
		}
	}

	if reply.Deny != "" {
		return writeJSON(out, map[string]any{
			"decision": "deny",
			"reason":   reply.Deny,
		})
	}

	resp := map[string]any{}
	if reply.Context != "" {
		resp["systemMessage"] = hostruntime.Bounded(HarnessNotice+"\n"+reply.Context, ContextLimit)
	} else if (evName == "SessionStart" || evName == "PreInvocation") && deps.Snapshot != nil {
		if snap, err := deps.Snapshot(configPath); err == nil && snap != "" {
			resp["systemMessage"] = hostruntime.Bounded(HarnessNotice+"\n"+snap, ContextLimit)
		}
	}
	if len(resp) == 0 {
		return nil
	}
	return writeJSON(out, resp)
}

func writeJSON(w io.Writer, v any) error {
	bw := bufio.NewWriter(w)
	if err := json.NewEncoder(bw).Encode(v); err != nil {
		return err
	}
	return bw.Flush()
}
