package antigravity

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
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

const maxHookInput = 16 * 1024 * 1024

// ContextLimit bounds one injected systemMessage string.
const ContextLimit = 10000

// HarnessNotice opens every injected session context on Antigravity.
const HarnessNotice = `## Homonto on Antigravity
This session runs in Antigravity. The homonto skills and agents name OpenCode/Claude Code tools; use the Antigravity equivalent:
- Native question dialog: ` + "`ask_question`" + `. Pass a draft's ` + "`question`" + ` value unchanged to ` + "`ask_question`" + `.
- Dispatching a worker: ` + "`define_subagent`" + ` (using the agent definitions in ` + "`.agents/plugins/homonto/agents/`" + `) and ` + "`invoke_subagent`" + `. Read-only workers MUST be defined with ` + "`EnableWriteTools: false`" + ` and ` + "`EnableMCPTools: false`" + `.
- ` + "`homonto_status`" + `, ` + "`homonto_handoff`" + `, ` + "`homonto_github_draft`" + `, ` + "`homonto_github_status`" + `, ` + "`homonto_github_publish`" + `: available as MCP tools from the ` + "`homonto`" + ` server.
- Workflow commands live under ` + "`.agents/plugins/homonto/commands/`" + ` and skills under ` + "`.agents/skills/`" + `.
Workflow context is re-added when it changes; call ` + "`homonto_status`" + ` for the full current state.`

// HookInput is Antigravity's camelCase protojson hook stdin payload.
type HookInput struct {
	ConversationID        string    `json:"conversationId"`
	WorkspacePaths        []string  `json:"workspacePaths"`
	TranscriptPath        string    `json:"transcriptPath"`
	ArtifactDirectoryPath string    `json:"artifactDirectoryPath"`
	ModelName             string    `json:"modelName"`
	LastUserInput         string    `json:"lastUserInput"`
	Event                 string    `json:"hookEventName"`
	Cwd                   string    `json:"cwd"`
	ToolCall              *ToolCall `json:"toolCall"`
	StepIdx               int       `json:"stepIdx"`
	Error                 string    `json:"error"`
	InvocationNum         int       `json:"invocationNum"`
	InitialNumSteps       int       `json:"initialNumSteps"`
	ExecutionNum          int       `json:"executionNum"`
	TerminationReason     string    `json:"terminationReason"`
	FullyIdle             bool      `json:"fullyIdle"`
	ContinuationActive    bool      `json:"continuationActive"`
	// Optional subagent metadata when present.
	AgentID   string `json:"agentId,omitempty"`
	AgentType string `json:"agentType,omitempty"`
}

// ToolCall is the tool invocation inside PreToolUse / PostToolUse.
type ToolCall struct {
	ID   string          `json:"id"`
	Name string          `json:"name"`
	Args json.RawMessage `json:"args"`
}

// HookDeps are the effects a hook needs, injectable for tests.
type HookDeps struct {
	Snapshot    func(configPath string) (string, error)
	Relay       func(configPath string, ev hostruntime.HookEvent) (hostruntime.HookReply, error)
	AgentDirs   []string
	Coordinator string
}

func agentPolicy(dirs []string, agent string) (agentfm.AntigravityPolicy, bool, error) {
	if agent == "" || strings.ContainsAny(agent, `/\`) || agent == "." || agent == ".." {
		return agentfm.AntigravityPolicy{}, false, nil
	}
	for _, dir := range dirs {
		data, err := os.ReadFile(filepath.Join(dir, agent+".md"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return agentfm.AntigravityPolicy{}, false, err
		}
		return agentfm.AntigravityPolicyOf(data)
	}
	return agentfm.AntigravityPolicy{}, false, nil
}

func coordinatorTool(tool string) bool {
	return strings.HasPrefix(tool, "mcp__homonto__") || strings.HasPrefix(tool, "homonto_")
}

// RunHook handles one Antigravity hook invocation using strict camelCase
// protojson input and output.
func RunHook(in io.Reader, out io.Writer, configPath string, deps HookDeps) error {
	if !filepath.IsAbs(configPath) || filepath.Clean(configPath) != configPath {
		return errors.New("hook: bound absolute config path required")
	}
	var input HookInput
	if err := json.NewDecoder(io.LimitReader(in, maxHookInput)).Decode(&input); err != nil {
		return errors.New("hook: invalid hook input")
	}
	if input.ConversationID == "" || len(input.ConversationID) > 256 {
		return errors.New("hook: missing conversationId")
	}

	var toolName, toolUseID string
	var toolInput json.RawMessage
	if input.ToolCall != nil {
		toolName = input.ToolCall.Name
		toolUseID = input.ToolCall.ID
		toolInput = input.ToolCall.Args
	}

	ev := hostruntime.HookEvent{
		Event:     input.Event,
		SessionID: input.ConversationID,
		AgentID:   input.AgentID,
		AgentType: input.AgentType,
		ToolName:  toolName,
		ToolUseID: toolUseID,
		ToolInput: toolInput,
		Error:     input.Error,
	}

	if input.Event == "PreToolUse" && coordinatorTool(toolName) {
		if input.AgentID != "" {
			return writePreToolUse(out, "deny", "[wrong_agent] homonto tools are coordinator-only; worker "+strconv.Quote(input.AgentType)+" cannot call "+toolName)
		}
		if deps.Coordinator != "" && input.AgentType != "" && input.AgentType != deps.Coordinator {
			return writePreToolUse(out, "deny", "[wrong_agent] homonto tools are coordinator-only: expected="+strconv.Quote(deps.Coordinator)+", observed="+strconv.Quote(input.AgentType)+"; run the session as the coordinator agent")
		}
	}

	var policy agentfm.Decision
	if input.Event == "PreToolUse" && input.AgentType != "" {
		p, ok, err := agentPolicy(deps.AgentDirs, input.AgentType)
		if err != nil {
			return writePreToolUse(out, "deny", "[policy_unavailable] homonto cannot read this agent's policy; re-run homonto apply")
		}
		if ok {
			var args map[string]any
			_ = json.Unmarshal(toolInput, &args)
			root := filepath.Dir(configPath)
			if len(input.WorkspacePaths) > 0 && filepath.IsAbs(input.WorkspacePaths[0]) {
				root = input.WorkspacePaths[0]
			}
			policy = p.Evaluate(toolName, args, input.Cwd, root)
			if policy.Action == "deny" {
				return writePreToolUse(out, "deny", policy.Reason)
			}
		}
	}

	if input.Event == "PostToolUse" && toolName == "ask_question" && toolUseID != "" {
		answers := readTranscriptAnswers(input.TranscriptPath, toolUseID)
		b, _ := json.Marshal(map[string]any{"answers": answers})
		ev.Response = b
	}

	mainContext := input.AgentID == "" && (input.Event == "SessionStart" || (input.Event == "PreInvocation" && input.InvocationNum == 0))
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
		ev.ContextDigest = contextDigest(snap, configPath)
	}
	if input.Event == "Stop" {
		ev.Snapshot = json.RawMessage(rawSnapshot)
	}

	var reply hostruntime.HookReply
	if input.Event != "PreInvocation" || input.InvocationNum == 0 {
		if r, err := deps.Relay(configPath, ev); err == nil {
			reply = r
		}
	}

	switch input.Event {
	case "SessionStart", "PreInvocation":
		if !mainContext {
			return writeEmpty(out)
		}
		ctx := sessionContext(input.Event, snap, configPath, reply)
		return writeInjectSteps(out, ctx)
	case "PreToolUse":
		if reply.Deny != "" {
			return writePreToolUse(out, "deny", reply.Deny)
		}
		if policy.Action == "allow" || policy.Action == "ask" {
			return writePreToolUse(out, policy.Action, "homonto policy for this agent")
		}
		return writeEmpty(out)
	case "PostToolUse", "Stop":
		return writeEmpty(out)
	default:
		return writeEmpty(out)
	}
}

func writeEmpty(out io.Writer) error {
	return json.NewEncoder(out).Encode(map[string]any{})
}

func writePreToolUse(out io.Writer, decision, reason string) error {
	doc := map[string]any{"decision": decision}
	if reason != "" {
		doc["reason"] = reason
	}
	return json.NewEncoder(out).Encode(doc)
}

func writeInjectSteps(out io.Writer, text string) error {
	if text == "" {
		return writeEmpty(out)
	}
	return json.NewEncoder(out).Encode(map[string]any{
		"injectSteps": []any{
			map[string]any{
				"systemMessage": map[string]any{
					"systemMessage": hostruntime.Bounded(text, ContextLimit),
				},
			},
		},
	})
}

func contextDigest(snap *hostruntime.WorkflowSnapshot, configPath string) string {
	sum := sha256.Sum256([]byte(joinContext(hostruntime.ContextBlocksWithin(snap, configPath, "", ContextLimit))))
	return hex.EncodeToString(sum[:12])
}

func sessionContext(event string, snap *hostruntime.WorkflowSnapshot, configPath string, reply hostruntime.HookReply) string {
	if !reply.Refresh && event != "SessionStart" {
		return reply.Context
	}
	var head []string
	if event == "SessionStart" {
		head = append(head, HarnessNotice)
	}
	var drafts []string
	for _, d := range reply.Drafts {
		if d != "" && d != `{"drafts":[]}` {
			drafts = append(drafts, d)
		}
	}
	room := ContextLimit
	for _, b := range append(append([]string(nil), head...), drafts...) {
		room -= len(b) + 2
	}
	blocks := append(head, hostruntime.ContextBlocksWithin(snap, configPath, reply.Context, room)...)
	return joinContext(append(blocks, drafts...))
}

func joinContext(blocks []string) string { return strings.Join(blocks, "\n\n") }

// readTranscriptAnswers extracts user answers for an ask_question tool call
// from Antigravity's transcript.jsonl, failing closed (empty map) on any error.
func readTranscriptAnswers(transcriptPath, toolUseID string) map[string]string {
	out := map[string]string{}
	if transcriptPath == "" || toolUseID == "" {
		return out
	}
	f, err := os.Open(transcriptPath)
	if err != nil {
		return out
	}
	defer func() { _ = f.Close() }()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		if !strings.Contains(string(line), toolUseID) {
			continue
		}
		var entry map[string]any
		if err := json.Unmarshal(line, &entry); err != nil {
			continue
		}
		if m, ok := entry["answers"].(map[string]any); ok {
			for k, v := range m {
				if s, ok := v.(string); ok {
					out[k] = s
				}
			}
			return out
		}
		if resp, ok := entry["response"].(map[string]any); ok {
			if m, ok := resp["answers"].(map[string]any); ok {
				for k, v := range m {
					if s, ok := v.(string); ok {
						out[k] = s
					}
				}
				return out
			}
		}
	}
	return out
}
