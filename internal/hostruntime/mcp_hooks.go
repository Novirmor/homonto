package hostruntime

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net"
	"strings"
	"time"
)

type HookEvent struct {
	Event     string          `json:"event"`
	SessionID string          `json:"sessionID,omitempty"`
	AgentID   string          `json:"agentID,omitempty"`
	AgentType string          `json:"agentType,omitempty"`
	ToolName  string          `json:"toolName,omitempty"`
	ToolUseID string          `json:"toolUseID,omitempty"`
	ToolInput json.RawMessage `json:"toolInput,omitempty"`
	Response  json.RawMessage `json:"toolResponse,omitempty"`
	Reason    string          `json:"reason,omitempty"`
	Error     string          `json:"error,omitempty"`
	// ContextDigest identifies the workflow context the hook rendered, so the
	// server re-injects only what changed since the session last saw it.
	ContextDigest string `json:"contextDigest,omitempty"`
	// Snapshot is the workflow snapshot a Stop hook observed ("" when it
	// could not be read).
	Snapshot json.RawMessage `json:"snapshot,omitempty"`
}

// HookReply is the core's answer: an optional denial reason and an optional
// handback notice to add to the model's context.
type HookReply struct {
	CallToken string `json:"callToken,omitempty"`
	Deny      string `json:"deny,omitempty"`
	Context   string `json:"context,omitempty"`
	// Refresh reports that the session has not seen the rendered workflow
	// context or draft state yet.
	Refresh bool `json:"refresh,omitempty"`
	// Drafts summarizes the session's publication drafts per host.
	Drafts []string `json:"drafts,omitempty"`
	// Notice lists idle notifications for the user.
	Notice []string `json:"notice,omitempty"`
	// Suggest is a shell command approved twice, for a bash_allow_add
	// suggestion.
	Suggest string `json:"suggest,omitempty"`
}

func (s *Server) acceptHooks(l net.Listener) {
	for {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		go func() {
			defer func() { _ = conn.Close() }()
			_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
			line, err := bufio.NewReaderSize(io.LimitReader(conn, maxMessage), 64*1024).ReadBytes('\n')
			if err != nil && len(line) == 0 {
				return
			}
			var ev HookEvent
			if json.Unmarshal(line, &ev) != nil {
				return
			}
			b, _ := json.Marshal(s.Hook(ev))
			_, _ = conn.Write(append(b, '\n'))
		}()
	}
}

// CallTokenKey is injected by Antigravity's PreToolUse overwrite. The harness
// tool call id and the MCP JSON-RPC id are unrelated, even within one session.
const CallTokenKey = "homontoCallToken"

type pendingCall struct {
	session, tool, id string
	digest            [32]byte
	expires           int64
}

func (s *Server) bindCall(ev HookEvent, input any) HookReply {
	args, ok := record(input)
	_, supplied := args[CallTokenKey]
	if !ok || supplied || ev.AgentID != "" || ev.ToolUseID == "" || len(ev.ToolUseID) > 256 || s.handler(ev.ToolName) == nil {
		return HookReply{Deny: "invalid coordinator call or reserved MCP argument"}
	}
	now := s.now()
	for token, call := range s.pendingCalls {
		if call.expires <= now {
			delete(s.pendingCalls, token)
		} else if call.id == ev.ToolUseID && call.session == ev.SessionID {
			return HookReply{Deny: "duplicate pending tool call"}
		}
	}
	if len(s.pendingCalls) >= maxRequests {
		return HookReply{Deny: "too many pending MCP calls"}
	}
	token := uuid()
	s.pendingCalls[token] = pendingCall{
		session: ev.SessionID, tool: ev.ToolName, id: ev.ToolUseID,
		digest: sha256.Sum256([]byte(marshal(args))), expires: now + (5 * time.Minute).Milliseconds(),
	}
	return HookReply{CallToken: token}
}

func (s *Server) consumeCall(tool string, input any) string {
	args, _ := record(input)
	token, _ := text(args[CallTokenKey])
	delete(args, CallTokenKey)
	call, ok := s.pendingCalls[token]
	delete(s.pendingCalls, token)
	if !ok || call.tool != tool || call.expires <= s.now() || call.digest != sha256.Sum256([]byte(marshal(args))) {
		return ""
	}
	return call.session
}

// Hook applies one hook event to the core.
func (s *Server) Hook(ev HookEvent) HookReply {
	s.mu.Lock()
	defer s.mu.Unlock()
	sid := s.sessionID
	if s.multiSession {
		sid = ev.SessionID
		if sid == "" || len(sid) > 256 || strings.ContainsRune(sid, 0) {
			return HookReply{Deny: "missing or invalid conversation id"}
		}
	}
	switch ev.Event {
	case "PreToolUse", "PostToolUse", "PostToolUseFailure":
		return s.toolUseHook(ev, sid)
	case "PermissionRequest", "PermissionDenied", "SubagentStop":
		s.permissionHook(ev, sid)
	case "SessionStart", "UserPromptSubmit", "PreInvocation":
		if ev.AgentID == "" {
			return s.contextReply(ev, sid)
		}
	case "Stop":
		if ev.AgentID == "" {
			return s.stopReply(ev.Snapshot)
		}
	case "SessionEnd":
		s.endSession(sid)
	}
	return HookReply{}
}

func hookValue(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	v, _ := decode(string(raw))
	return v
}

func (s *Server) permissionHook(ev HookEvent, sid string) {
	switch ev.Event {
	case "PermissionRequest":
		input := hookValue(ev.ToolInput)
		digest := requestDigest(ev.ToolName, input)
		if s.suggest != nil && ev.ToolName == "Bash" {
			command, _ := text(fieldOf(input, "command"))
			s.suggest.Asked(ev.AgentID, digest, command)
		}
		// Claude Code reports a worker's prompt but not the user's answer.
		// The request is settled when the tool runs; one still open when the
		// worker stops was refused (or never answered).
		if ev.AgentID != "" {
			s.wf.Handback.Session(ev.AgentID, sid, ev.AgentType)
			s.wf.Handback.Asked(ev.AgentID, digest, ev.ToolName, resourcesOf(input))
		}
	case "SubagentStop":
		if ev.AgentID != "" {
			s.wf.Handback.Abandon(ev.AgentID)
			if s.suggest != nil {
				s.suggest.Stopped(ev.AgentID)
			}
		}
	case "PermissionDenied":
		input := hookValue(ev.ToolInput)
		if s.suggest != nil {
			s.suggest.Refused(ev.AgentID, requestDigest(ev.ToolName, input))
		}
		// A worker's refused tool call. Claude Code reports the refusal
		// itself; the coordinator learns of it when the worker returns.
		if ev.AgentID != "" {
			s.wf.Handback.Refusal(sid, ev.AgentID, ev.AgentType, ev.ToolName, resourcesOf(input))
		}
	}
}

func (s *Server) stopReply(raw json.RawMessage) HookReply {
	var snap *WorkflowSnapshot
	if len(raw) > 0 {
		if parsed, err := ParseSnapshot(string(raw), s.configPath); err == nil {
			snap = &parsed
		}
	}
	return HookReply{Notice: Lines(s.notify.Observe(snap))}
}

func (s *Server) endSession(sid string) {
	delete(s.wf.scope.active, sid)
	maps.DeleteFunc(s.pendingCalls, func(_ string, call pendingCall) bool { return call.session == sid })
	for _, h := range s.hosts {
		h.SessionDeleted(sid)
	}
	s.wf.Handback.Deleted(sid)
	delete(s.seen, sid)
}

// contextReply answers a main-thread context event: pending handback
// notices, the session's draft state, and whether the rendered context or
// draft state changed since the session last received it. Session start
// always refreshes. The caller holds s.mu.
func (s *Server) contextReply(ev HookEvent, sid string) HookReply {
	reply := HookReply{Context: s.wf.Handback.Take(sid)}
	if pending := s.wf.recovery.pending(sid); pending != "" {
		reply.Drafts = append(reply.Drafts, pending)
	}
	for _, h := range s.hosts {
		reply.Drafts = append(reply.Drafts, h.DraftContext(sid))
	}
	seen := ev.ContextDigest + "\x00" + strings.Join(reply.Drafts, "\x00")
	reply.Refresh = ev.Event == "SessionStart" || seen != s.seen[sid]
	s.seen[sid] = seen
	return reply
}

// toolUseHook handles the tool-use events: AskUserQuestion/ask_question is
// correlated with each host's pending draft, a worker's settled permission
// request is recorded, and the coordinator's dispatch returns carry pending
// handbacks. The caller holds s.mu.
func (s *Server) toolUseHook(ev HookEvent, sid string) HookReply {
	input := hookValue(ev.ToolInput)
	if ev.Event == "PreToolUse" {
		if reason := s.wf.scope.dispatch(sid, ev.ToolName, input); reason != "" {
			return HookReply{Deny: reason}
		}
	}
	if s.multiSession && strings.HasPrefix(ev.ToolName, "homonto_") {
		if ev.Event == "PreToolUse" {
			return s.bindCall(ev, input)
		}
		maps.DeleteFunc(s.pendingCalls, func(_ string, call pendingCall) bool {
			return call.session == sid && call.id == ev.ToolUseID
		})
	}
	question := ev.ToolName == "AskUserQuestion" || ev.ToolName == "ask_question"
	if ev.Event == "PreToolUse" {
		if !question {
			return HookReply{}
		}
		session := s.correlationSession(sid, ev)
		for _, h := range s.hosts {
			if err := h.QuestionAsked(session, ev.ToolUseID, input); err != nil {
				return HookReply{Deny: err.Error()}
			}
		}
		if s.wf.recovery != nil {
			s.wf.recovery.hook(ev, sid, input, nil)
		}
		return HookReply{}
	}

	failed := ev.Event == "PostToolUseFailure"
	reply := HookReply{Suggest: s.settlePermission(ev, input, failed && refusedError(ev.Error))}
	if question {
		session := s.correlationSession(sid, ev)
		response := hookValue(ev.Response)
		if s.wf.recovery != nil {
			s.wf.recovery.hook(ev, sid, input, response)
		}
		for _, h := range s.hosts {
			if failed {
				h.QuestionFailed(session, ev.ToolUseID)
			} else {
				h.QuestionAnswered(session, ev.ToolUseID, response)
			}
		}
	}
	if ev.AgentID == "" && isDispatch(ev.ToolName) {
		reply.Context = s.wf.Handback.Take(sid)
	}
	return reply
}

// An approved command that then failed was still approved.
func (s *Server) settlePermission(ev HookEvent, input any, refused bool) string {
	if ev.AgentID == "" && s.suggest == nil {
		return ""
	}
	digest := requestDigest(ev.ToolName, input)
	if ev.AgentID != "" {
		answer := "once"
		if refused {
			answer = "reject"
		}
		s.wf.Handback.Replied(ev.AgentID, digest, answer)
	}
	if s.suggest == nil {
		return ""
	}
	if refused {
		s.suggest.Refused(ev.AgentID, digest)
		return ""
	}
	return s.suggest.Ran(ev.AgentID, digest)
}

// correlationSession scopes publication questions to the coordinator: a
// worker's question never correlates with the coordinator's draft.
func (s *Server) correlationSession(sid string, ev HookEvent) string {
	if ev.AgentID != "" {
		return sid + "\x00" + ev.AgentID
	}
	return sid
}

func isDispatch(tool string) bool {
	return tool == "Agent" || tool == "Task" || tool == "invoke_subagent"
}

// fieldOf reads one field of a decoded tool input.
func fieldOf(input any, key string) any {
	m, _ := record(input)
	return m[key]
}

// resourcesOf names what a refused tool call touched, for the handback notice.
func resourcesOf(input any) []string {
	m, ok := record(input)
	if !ok {
		return nil
	}
	for _, k := range []string{"command", "file_path", "path", "url", "pattern"} {
		if v, ok := text(m[k]); ok && v != "" {
			return []string{v}
		}
	}
	return nil
}

// requestDigest identifies a tool request by its name and canonical input,
// since Claude Code's PermissionRequest carries no tool_use_id.
func requestDigest(tool string, input any) string {
	sum := sha256.Sum256([]byte(tool + "\x00" + jsonText(input)))
	return hex.EncodeToString(sum[:16])
}

// refusedError recognizes a tool failure that was a permission refusal rather
// than the tool's own error.
func refusedError(msg string) bool {
	msg = strings.ToLower(msg)
	for _, s := range []string{"doesn't want to proceed", "permission", "rejected", "denied"} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}

func readLine(r *bufio.Reader) ([]byte, error) {
	var buf bytes.Buffer
	for {
		chunk, isPrefix, err := r.ReadLine()
		if err != nil {
			return nil, err
		}
		if buf.Len()+len(chunk) > maxMessage {
			return nil, errors.New("message exceeds limit")
		}
		buf.Write(chunk)
		if !isPrefix {
			return buf.Bytes(), nil
		}
	}
}

// ToolDefinitionsFor are one provider's tool descriptors, described for the
// harness's question dialect.
func ToolDefinitionsFor(p Provider, dialect Dialect) []map[string]any {
	label := p.Label()
	prefix := "homonto_" + p.ID() + "_"
	idArgs := map[string]any{"draftID": map[string]any{"type": "string"}}
	draftArgs := map[string]any{"items": map[string]any{"type": "array", "minItems": 1, "maxItems": 10, "items": map[string]any{
		"type": "object", "additionalProperties": false,
		"required": []string{"kind", "url", "body", "baseOID", "headOID", "reviewEvent"},
		"properties": map[string]any{
			"kind":        map[string]any{"type": "string", "enum": []string{KindIssueComment, KindPRComment, KindPRReview}},
			"url":         map[string]any{"type": "string"},
			"body":        map[string]any{"type": "string", "maxLength": 8192},
			"baseOID":     map[string]any{"type": "string"},
			"headOID":     map[string]any{"type": "string"},
			"reviewEvent": map[string]any{"type": "string", "enum": []string{"", EventComment, EventRequestChanges}},
		},
	}}}
	schema := func(props map[string]any, required ...string) map[string]any {
		return map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}
	}
	submit := "Submit each entry of the returned questionBatches unchanged to its own AskUserQuestion call, in order (one batch when the draft has at most four items; the first batch is also returned as question)"
	switch dialect {
	case DialectOpenCode:
		submit = "Submit the returned question arguments unchanged to native question"
	case DialectAntigravity:
		submit = "Submit the returned question arguments unchanged to ask_question"
	case DialectGeneric:
		submit = "Submit the returned question arguments unchanged to your harness's native question tool"
	}
	return []map[string]any{
		{"name": prefix + "draft", "description": "Stage an immutable, memory-only " + label + " batch. PR bodies gain reviewed OIDs before preview. Formal reviews support COMMENT/REQUEST_CHANGES only. " + submit + "; approval is workflow confirmation, not human-only attestation. New batches invalidate earlier session drafts.", "inputSchema": schema(draftArgs, "items")},
		{"name": prefix + "status", "description": "Read the session's draft statuses, exact full preview and native question arguments.", "inputSchema": schema(idArgs, "draftID")},
		{"name": prefix + "publish", "description": "Publish only items approved through correlated native question events, after permission and fresh scope/actor/destination checks. Uncertain outcomes are never blindly retried.", "inputSchema": schema(idArgs, "draftID")},
	}
}

// RelaySocket sends one event to the session's server.
func RelaySocket(configPath, sessionID string, ev HookEvent) (HookReply, error) {
	return relayPath(SocketPath(configPath, sessionID), ev)
}

// RelayConfigSocket sends one event to the config-scoped multi-session server.
func RelayConfigSocket(configPath string, ev HookEvent) (HookReply, error) {
	return relayPath(ConfigSocketPath(configPath), ev)
}

// RelayGenericSocket sends one event to the generic harness for this config.
func RelayGenericSocket(configPath string, ev HookEvent) (HookReply, error) {
	return RelaySocket(configPath, genericSocketID, ev)
}

func relayPath(path string, ev HookEvent) (HookReply, error) {
	conn, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		return HookReply{}, err
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	b, err := json.Marshal(ev)
	if err != nil {
		return HookReply{}, err
	}
	if _, err := conn.Write(append(b, '\n')); err != nil {
		return HookReply{}, err
	}
	line, err := bufio.NewReader(io.LimitReader(conn, maxMessage)).ReadBytes('\n')
	if err != nil && len(line) == 0 {
		return HookReply{}, err
	}
	var reply HookReply
	if err := json.Unmarshal(line, &reply); err != nil {
		return HookReply{}, err
	}
	return reply, nil
}
