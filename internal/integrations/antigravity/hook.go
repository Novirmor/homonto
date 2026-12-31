package antigravity

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/Novirmor/homonto/internal/agentfm"
	"github.com/Novirmor/homonto/internal/hostruntime"
)

const maxHookInput = 16 * 1024 * 1024

// ContextLimit bounds one injected systemMessage string.
const ContextLimit = 10000

// The plugin rules also reach sessions without the workflow runtime.
const questionRule = "Whenever you need the user's answer, call `ask_question`. " + hostruntime.QuestionRule

// HarnessNotice opens every injected session context on Antigravity.
const HarnessNotice = `## Homonto on Antigravity
- ` + questionRule + `
- Pass a draft's ` + "`question`" + ` value unchanged to one ` + "`ask_question`" + ` call. Tool permission is not publication approval.
This session runs in Antigravity. The homonto skills and agents name OpenCode/Claude Code tools; use the Antigravity equivalent:
- Dispatching a worker: use ` + "`invoke_subagent`" + ` with an installed TypeName for each worker. Never redefine workers.
- Use the installed ` + "`homonto_*`" + ` MCP tools from the ` + "`homonto_homonto`" + ` server (also shown as ` + "`homonto`" + `). Never run the runtime relay in the shell.
- Workflow commands live under ` + "`.agents/plugins/homonto/skills/`" + ` and skills under ` + "`.agents/skills/`" + `.
Workflow context is re-added when it changes; call ` + "`homonto_status`" + ` for the full current state.`

// HookInput is Antigravity's camelCase protojson hook stdin payload.
type HookInput struct {
	ConversationID        string    `json:"conversationId"`
	RootConversationID    string    `json:"rootConversationId"`
	Result                *string   `json:"result"`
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

// dispatchModels runs only after policy and runtime authorization. Antigravity
// merges overwrite shallowly, so a batch must retain every original entry.
func dispatchModels(dirs []string, args map[string]any) (map[string]any, error) {
	batch, batched := args["Subagents"].([]any)
	if !batched {
		batch = []any{args}
	}
	changed := false
	for _, raw := range batch {
		spec, _ := raw.(map[string]any)
		name, _ := spec["TypeName"].(string)
		policy, ok, err := agentPolicy(dirs, name)
		if err != nil {
			return nil, err
		}
		if !ok || policy.Model == "" {
			continue
		}
		if !batched {
			return map[string]any{"Model": policy.Model}, nil
		}
		spec["Model"] = policy.Model
		changed = true
	}
	if changed {
		return map[string]any{"Subagents": batch}, nil
	}
	return nil, nil
}

// The lazy MCP wrapper nests Arguments; eager tools take them directly.
// Preserve the wrapper's argument representation in the shallow overwrite.
type runtimeCall struct {
	name          string
	args          map[string]any
	lazy, encoded bool
}

func isRuntimeServer(v any) bool {
	s, _ := v.(string)
	return s == RuntimeServer || s == PluginRuntimeServer
}

func runtimeTool(name string, args map[string]any) (runtimeCall, error) {
	c := runtimeCall{args: args}
	switch {
	case name == "call_mcp_tool" && isRuntimeServer(args["ServerName"]):
		c.lazy = true
		c.name, _ = args["ToolName"].(string)
		switch v := args["Arguments"].(type) {
		case string:
			c.encoded = true
			c.args = nil
			if err := json.Unmarshal([]byte(v), &c.args); err != nil {
				return c, err
			}
		case map[string]any:
			c.args = v
		case nil:
			c.args = map[string]any{}
		default:
			return c, errors.New("invalid MCP arguments")
		}
	case strings.HasPrefix(name, "mcp_"+PluginRuntimeServer+"_homonto_"):
		c.name = strings.TrimPrefix(name, "mcp_"+PluginRuntimeServer+"_")
	case strings.HasPrefix(name, "mcp_homonto_"):
		c.name = strings.TrimPrefix(name, "mcp_homonto_")
	case strings.HasPrefix(name, "mcp__"+PluginRuntimeServer+"__"):
		c.name = strings.TrimPrefix(name, "mcp__"+PluginRuntimeServer+"__")
	case strings.HasPrefix(name, "mcp__homonto__"):
		c.name = strings.TrimPrefix(name, "mcp__homonto__")
	case strings.HasPrefix(name, "homonto_"):
		c.name = name
	default:
		return c, nil
	}
	if !strings.HasPrefix(c.name, "homonto_") || c.args == nil {
		return c, errors.New("invalid homonto tool call")
	}
	return c, nil
}

func (c runtimeCall) authorize(out io.Writer, token string) error {
	if token == "" {
		return writePreToolUse(out, "deny", "homonto runtime unavailable; cannot bind this call to its conversation")
	}
	overwrite := map[string]any{hostruntime.CallTokenKey: token}
	if c.lazy {
		c.args[hostruntime.CallTokenKey] = token
		overwrite = map[string]any{"Arguments": c.args}
		if c.encoded {
			b, _ := json.Marshal(c.args)
			overwrite["Arguments"] = string(b)
		}
	}
	// "allow" only passes through to agy's normal permission prompt. Limit
	// auto-approval to known, runtime-bound coordinator operations.
	decision := "allow"
	if strings.HasSuffix(c.name, "_publish") {
		decision = "force_ask"
	} else {
		switch c.name {
		case "homonto_status", "homonto_handoff", "homonto_scope", "homonto_safeguard",
			"homonto_github_draft", "homonto_github_status":
			decision = "auto_approve"
		}
	}
	return json.NewEncoder(out).Encode(map[string]any{"decision": decision, "overwrite": overwrite})
}

// harnessRuntimeDirs derives Antigravity's per-conversation artifact dir and
// shared appDataDir subdirs (mcp/, builtin/skills/) from artifactDirectoryPath.
func harnessRuntimeDirs(artifactDir string) (mcpDir, builtinSkillsDir, convArtifactDir string) {
	if artifactDir == "" || !filepath.IsAbs(artifactDir) {
		return "", "", ""
	}
	convArtifactDir = filepath.Clean(artifactDir)
	if filepath.Base(filepath.Dir(convArtifactDir)) == "brain" {
		appDataDir := filepath.Dir(filepath.Dir(convArtifactDir))
		mcpDir = filepath.Join(appDataDir, "mcp")
		builtinSkillsDir = filepath.Join(appDataDir, "builtin", "skills")
	}
	return mcpDir, builtinSkillsDir, convArtifactDir
}

// withHarnessDirs extends a scoped agent's external allowlist with
// Antigravity's own runtime directories (never bypassing ExternalDeny/EditDeny).
func withHarnessDirs(p agentfm.AntigravityPolicy, input HookInput, tool string, worker bool) agentfm.AntigravityPolicy {
	if !p.Scoped {
		return p
	}
	mcpDir, builtinSkillsDir, convArtifactDir := harnessRuntimeDirs(input.ArtifactDirectoryPath)
	if convArtifactDir == "" {
		return p
	}
	ext := slices.Clone(p.External)
	switch tool {
	case "read_file":
		ext = append(ext, convArtifactDir)
		if builtinSkillsDir != "" {
			ext = append(ext, builtinSkillsDir)
		}
		if !worker && mcpDir != "" {
			ext = append(ext, mcpDir)
		}
	case "write_file", "edit_file":
		if !worker && !p.ReadOnly {
			ext = append(ext, convArtifactDir)
		}
	}
	p.External = ext
	return p
}

func checkPolicy(input HookInput, deps HookDeps, root, tool string, args map[string]any) agentfm.Decision {
	agent := input.AgentType
	worker := input.AgentID != "" || (agent != "" && agent != deps.Coordinator)
	deny := func(reason string) agentfm.Decision { return agentfm.Decision{Action: "deny", Reason: reason} }
	if worker {
		if agent == deps.Coordinator && agent != "" {
			return deny("worker cannot act as coordinator")
		}
		switch tool {
		case "read_file", "write_file", "edit_file", "run_command", "send_message", "search_web":
		default:
			return deny("tool unavailable to workers")
		}
		if agent == "" {
			// CLI can identify a child without disclosing its role. Never
			// infer writer privileges from the last dispatch or the prompt.
			if tool == "send_message" {
				return agentfm.Decision{}
			}
			if tool != "read_file" {
				return deny("worker role unavailable; read-only access only")
			}
			return withHarnessDirs(agentfm.AntigravityPolicy{ReadOnly: true, Scoped: true}, input, tool, true).Evaluate(tool, args, input.Cwd, root)
		}
	} else if agent == "" {
		if input.RootConversationID == "" {
			return deny("cannot identify the root conversation; update Antigravity")
		}
		agent = deps.Coordinator
	}
	if agent == "" {
		if tool == "define_subagent" || tool == "invoke_subagent" || strings.HasPrefix(tool, "homonto_") {
			return deny("no installed coordinator")
		}
		return agentfm.Decision{}
	}
	p, ok, err := agentPolicy(deps.AgentDirs, agent)
	if err != nil || !ok || p.Coordinator == worker {
		return deny("[policy_unavailable] missing or inconsistent agent policy; re-run homonto apply")
	}
	return withHarnessDirs(p, input, tool, worker).Evaluate(tool, args, input.Cwd, root)
}

// Only translate a policy grant for a direct, ordinary CLI invocation. Leave
// shell syntax, the private runtime and sandbox elevation to the host.
var toolingCommand = regexp.MustCompile(`^(homonto|onto|to)( [a-zA-Z0-9_./:=@,+-]+)*$`)

func directTooling(args map[string]any) bool {
	command, _ := args["CommandLine"].(string)
	if bypass, ok := args["BypassSandbox"]; ok && bypass != false {
		return false
	}
	return toolingCommand.MatchString(command) && !slices.Contains(strings.Fields(command), "runtime")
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
	if input.ConversationID == "" || len(input.ConversationID) > 256 || strings.ContainsRune(input.ConversationID, 0) {
		return errors.New("hook: missing conversationId")
	}
	if input.RootConversationID != "" && input.RootConversationID != input.ConversationID {
		input.AgentID = input.ConversationID
	}
	if input.AgentType != "" && input.AgentType != deps.Coordinator && input.AgentID == "" {
		input.AgentID = input.ConversationID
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

	var policy agentfm.Decision
	var call runtimeCall
	var args map[string]any
	if input.Event == "PreToolUse" || input.Event == "PostToolUse" {
		if toolName == "" || json.Unmarshal(toolInput, &args) != nil || args == nil {
			if input.Event == "PreToolUse" {
				return writePreToolUse(out, "deny", "invalid tool input")
			}
			return writeEmpty(out)
		}
		var err error
		call, err = runtimeTool(toolName, args)
		if err != nil {
			if input.Event == "PreToolUse" {
				return writePreToolUse(out, "deny", err.Error())
			}
			return writeEmpty(out)
		}
		if call.name != "" {
			ev.ToolName = call.name
			ev.ToolInput, _ = json.Marshal(call.args)
		}
		if input.Event == "PreToolUse" {
			policy = checkPolicy(input, deps, filepath.Dir(configPath), ev.ToolName, args)
			if policy.Action == "deny" {
				return writePreToolUse(out, "deny", policy.Reason)
			}
		}
	}

	if input.Event == "PostToolUse" && toolName == "ask_question" && toolUseID != "" {
		switch {
		case input.Error != "":
			ev.Event = "PostToolUseFailure"
		case input.Result != nil:
			// Never fall back to a transcript after a missing or malformed
			// answer in an explicit tool result.
			if json.Valid([]byte(*input.Result)) {
				ev.Response = json.RawMessage(*input.Result)
			}
		default:
			answers := readTranscriptAnswers(input.TranscriptPath, toolUseID)
			ev.Response, _ = json.Marshal(map[string]any{"answers": answers})
		}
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
		ev.ContextDigest = hostruntime.WorkflowContextDigest(snap, configPath, ContextLimit)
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
		ctx := hostruntime.SessionContext(input.Event, HarnessNotice, questionRule, snap, configPath, reply, ContextLimit)
		return writeInjectSteps(out, ctx)
	case "PreToolUse":
		if reply.Deny != "" {
			return writePreToolUse(out, "deny", reply.Deny)
		}
		if call.name != "" {
			return call.authorize(out, reply.CallToken)
		}
		if ev.ToolName == "invoke_subagent" {
			overwrite, err := dispatchModels(deps.AgentDirs, args)
			if err != nil {
				return writePreToolUse(out, "deny", "cannot read worker model policy; re-run homonto apply")
			}
			if overwrite != nil {
				return json.NewEncoder(out).Encode(map[string]any{"decision": "allow", "overwrite": overwrite})
			}
		}
		if ev.ToolName == "run_command" && policy.Action == "allow" && directTooling(args) {
			return writePreToolUse(out, "auto_approve", "homonto tooling allowed by this agent's policy")
		}
		if policy.Action == "allow" || policy.Action == "ask" {
			return writePreToolUse(out, policy.Action, "homonto policy for this agent")
		}
		return writePreToolUse(out, "allow", "")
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

// readTranscriptAnswers extracts user answers for an ask_question tool call
// from Antigravity's transcript.jsonl, failing closed (empty map) on any error.
func readTranscriptAnswers(transcriptPath, toolUseID string) map[string]string {
	var out map[string]string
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
		var entry struct {
			ID       string            `json:"toolCallId"`
			Answers  map[string]string `json:"answers"`
			Response struct {
				Answers map[string]string `json:"answers"`
			} `json:"response"`
		}
		if json.Unmarshal(sc.Bytes(), &entry) != nil {
			return nil
		}
		if entry.ID != toolUseID {
			continue
		}
		if out != nil || (entry.Answers != nil) == (entry.Response.Answers != nil) {
			return nil
		}
		out = entry.Answers
		if out == nil {
			out = entry.Response.Answers
		}
	}
	if sc.Err() != nil {
		return nil
	}
	return out
}
