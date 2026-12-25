package hostruntime

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Novirmor/homonto/internal/applylock"
)

// ProtocolVersion is the MCP revision the server speaks.
const ProtocolVersion = "2025-06-18"

// maxMessage bounds one JSON-RPC line (a command's stdout is at most 4 MiB;
// JSON escaping can roughly double it).
const maxMessage = 16 * 1024 * 1024

var errCancelled = errors.New("invocation cancelled")

// Providers lists the hosts the runtime can bind for comment and review drafts.
var Providers = map[string]Provider{"github": GitHub{}}

type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Server serves the runtime core straight to a harness over MCP stdio: the
// harness launches `homonto runtime mcp` itself. The core runs commands in
// the bound config root, takes its session identity from the harness
// environment, and receives hook events over a per-session local socket
// (`homonto runtime hook`).
//
// Permission prompts belong to the harness: it gates every MCP tool call by
// its own native rules before the call reaches the core, so Ask is satisfied
// by the time a tool runs. Publication approval is still the correlated
// native question (QuestionAsked/QuestionAnswered).
type Server struct {
	in      *bufio.Reader
	out     io.Writer
	version string

	configPath   string
	sessionID    string
	dialect      Dialect
	multiSession bool
	wf           *WorkflowService
	hosts        []*Service

	// seen is the context digest and draft state last injected per session;
	// notify tracks snapshots between idle notifications.
	seen         map[string]string
	pendingCalls map[string]pendingCall
	notify       Notifier
	suggest      *Suggester

	mu      sync.Mutex // serializes the core: Service and Handback are single-threaded
	writeMu sync.Mutex
	cancels map[string]context.CancelFunc
	cmu     sync.Mutex
	now     func() int64
	exe     string
}

// Options bind a server.
type Options struct {
	Fallback     string
	ConfigPath   string
	Hosts        []string
	SessionID    string
	Version      string
	Dialect      Dialect
	MultiSession bool
	// Suggest counts approved shell commands for permission suggestions.
	Suggest bool
}

// NewServer binds the workflow core and the named hosting providers.
func NewServer(in io.Reader, out io.Writer, o Options) (*Server, error) {
	wf, err := NewWorkflowService(o.ConfigPath)
	if err != nil {
		return nil, err
	}
	wf.enableFallback(o.Fallback, o.Dialect)
	sessionID := o.SessionID
	if o.MultiSession && sessionID == "" {
		sessionID = "multi"
	}
	if sessionID == "" || len(sessionID) > 256 {
		return nil, errors.New("a harness session id is required")
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	s := &Server{
		in: bufio.NewReaderSize(in, 64*1024), out: out, version: o.Version,
		configPath: o.ConfigPath, sessionID: sessionID, dialect: o.Dialect, multiSession: o.MultiSession,
		wf: wf, seen: map[string]string{}, pendingCalls: map[string]pendingCall{},
		cancels: map[string]context.CancelFunc{}, exe: exe,
		now: func() int64 { return time.Now().UnixMilli() },
	}
	if o.Suggest {
		s.suggest = &Suggester{}
	}
	seen := map[string]bool{}
	for _, h := range o.Hosts {
		p, ok := Providers[h]
		if !ok || seen[h] {
			return nil, fmt.Errorf("unknown or repeated hosting provider %q", h)
		}
		seen[h] = true
		svc, err := NewService(p, s.dialect, o.ConfigPath, s.now)
		if err != nil {
			return nil, err
		}
		s.hosts = append(s.hosts, svc)
	}
	return s, nil
}

func (s *Server) write(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, _ = s.out.Write(append(b, '\n'))
}

func (s *Server) respond(id json.RawMessage, result any) {
	s.write(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
}

func (s *Server) fail(id json.RawMessage, code int, msg string) {
	s.write(map[string]any{"jsonrpc": "2.0", "id": id, "error": rpcError{Code: code, Message: msg}})
}

// Tools lists every tool the server serves.
func (s *Server) Tools() []map[string]any {
	tools := s.wf.tools()
	for _, h := range s.hosts {
		tools = append(tools, ToolDefinitionsFor(h.provider, s.dialect)...)
	}
	if s.multiSession {
		for _, tool := range tools {
			schema, _ := record(tool["inputSchema"])
			props, _ := record(schema["properties"])
			props[CallTokenKey] = map[string]any{"type": "string", "description": "Reserved for the PreToolUse hook. Omit this argument."}
		}
	}
	return tools
}

func (s *Server) handler(name string) func(Call, any) (string, error) {
	if run := s.wf.Tool(name); run != nil {
		return run
	}
	for _, h := range s.hosts {
		if run := h.Tool(name); run != nil {
			return run
		}
	}
	return nil
}

// Serve runs until the harness closes stdin. listener, when non-nil, carries
// hook events for this session.
func (s *Server) Serve(listener net.Listener) error {
	if listener != nil {
		go s.acceptHooks(listener)
		defer func() { _ = listener.Close() }()
	}
	var wg sync.WaitGroup
	defer wg.Wait()
	defer s.dispose() // cancel workers before waiting, including on read errors
	for {
		line, err := readLine(s.in)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var m message
		if err := json.Unmarshal(line, &m); err != nil || m.JSONRPC != "2.0" {
			s.fail(json.RawMessage("null"), -32700, "parse error")
			continue
		}
		switch {
		case m.Method == "notifications/cancelled":
			var p struct {
				RequestID json.RawMessage `json:"requestId"`
			}
			if json.Unmarshal(m.Params, &p) == nil {
				s.cmu.Lock()
				if cancel := s.cancels[string(p.RequestID)]; cancel != nil {
					cancel()
				}
				s.cmu.Unlock()
			}
		case m.Method != "" && len(m.ID) == 0:
			// Other notifications (initialized) need no answer.
		case m.Method == "initialize":
			s.respond(m.ID, map[string]any{
				"protocolVersion": ProtocolVersion,
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": "homonto", "version": s.version},
			})
		case m.Method == "ping":
			s.respond(m.ID, map[string]any{})
		case m.Method == "tools/list":
			s.respond(m.ID, map[string]any{"tools": s.Tools()})
		case m.Method == "tools/call":
			if run := s.prepareTool(m); run != nil {
				wg.Go(run)
			}
		case m.Method != "":
			s.fail(m.ID, -32601, "method not found")
		}
	}
}

// Register on the reader goroutine: the very next line can cancel this call
// before the worker gets a chance to run.
func (s *Server) prepareTool(m message) func() {
	id := string(m.ID)
	s.cmu.Lock()
	if s.cancels[id] != nil {
		s.cmu.Unlock()
		s.fail(m.ID, -32600, "duplicate request id")
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancels[id] = cancel
	s.cmu.Unlock()
	return func() {
		defer func() {
			s.cmu.Lock()
			delete(s.cancels, id)
			s.cmu.Unlock()
			cancel()
		}()
		s.toolCall(ctx, m)
	}
}

func (s *Server) toolCall(ctx context.Context, m message) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(m.Params, &p); err != nil {
		s.fail(m.ID, -32602, "invalid tool call")
		return
	}
	var args any
	if len(p.Arguments) > 0 && string(p.Arguments) != "null" {
		v, err := decode(string(p.Arguments))
		if err != nil {
			s.fail(m.ID, -32602, "invalid tool arguments")
			return
		}
		args = v
	}
	run := s.handler(p.Name)
	if run == nil {
		s.fail(m.ID, -32602, "unknown tool")
		return
	}
	s.mu.Lock()
	sid := s.sessionID
	if s.multiSession {
		sid = s.consumeCall(p.Name, args)
		if sid == "" {
			s.mu.Unlock()
			s.fail(m.ID, -32602, "missing or invalid PreToolUse binding for MCP call")
			return
		}
	}
	call := &serverCall{s: s, ctx: ctx, sessionID: sid}
	var out string
	err := call.Err()
	if err == nil {
		out, err = run(call, args)
	}
	s.mu.Unlock()
	if err != nil {
		s.respond(m.ID, map[string]any{"content": []any{map[string]any{"type": "text", "text": err.Error()}}, "isError": true})
		return
	}
	s.respond(m.ID, map[string]any{"content": []any{map[string]any{"type": "text", "text": out}}})
}

func (s *Server) dispose() {
	s.cmu.Lock()
	for _, cancel := range s.cancels {
		cancel()
	}
	s.cmu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, h := range s.hosts {
		h.Dispose()
	}
	s.wf.Handback.Clear()
}

// serverCall runs one invocation's commands itself.
type serverCall struct {
	s         *Server
	ctx       context.Context
	sessionID string
}

func (c *serverCall) SessionID() string {
	if c.sessionID != "" {
		return c.sessionID
	}
	return c.s.sessionID
}

func (c *serverCall) Err() error {
	if c.ctx.Err() != nil {
		return errCancelled
	}
	return nil
}

func (c *serverCall) Ask(string, []string, map[string]any) error { return c.Err() }

func (c *serverCall) Progress(string) {}

// Output limits for one command.
const (
	directStdoutLimit = 4 * 1024 * 1024
	directStderrLimit = 64 * 1024
)

type limited struct {
	buf   bytes.Buffer
	limit int
	over  bool
}

func (l *limited) Write(p []byte) (int, error) {
	if l.buf.Len()+len(p) > l.limit {
		l.over = true
		return 0, errors.New("output exceeded limit")
	}
	return l.buf.Write(p)
}

func (c *serverCall) Run(argv []string, stdin *string, timeout time.Duration) (string, error) {
	return runCommand(c.ctx, c.s.exe, filepath.Dir(c.s.configPath), argv, stdin, timeout)
}

// runCommand runs one host or workspace command in dir for an invocation
// whose context is parent: `homonto` is this binary, output is bounded, and
// stderr is reported only in the error.
func runCommand(parent context.Context, exe, dir string, argv []string, stdin *string, timeout time.Duration) (string, error) {
	if len(argv) == 0 {
		return "", errors.New("empty command")
	}
	if parent.Err() != nil {
		return "", errors.New("process aborted or disposed")
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	name := argv[0]
	if name == "homonto" {
		name = exe
	}
	cmd := exec.CommandContext(ctx, name, argv[1:]...)
	cmd.Dir = dir
	if stdin != nil {
		cmd.Stdin = strings.NewReader(*stdin)
	}
	stdout, stderr := &limited{limit: directStdoutLimit}, &limited{limit: directStderrLimit}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return "", errors.New("process timed out, aborted or disposed")
	}
	if stdout.over {
		return "", errors.New("process output exceeded limit")
	}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return "", fmt.Errorf("process exited %d: %s", exit.ExitCode(), strings.TrimSpace(stderr.buf.String()))
		}
		return "", err
	}
	return stdout.buf.String(), nil
}

// --- hook relay -------------------------------------------------------------

// SocketPath is where a session's server listens for hook events. It
// lives in the per-user runtime directory, keyed by config and session, so a
// hook finds it from its own input alone.
func SocketPath(configPath, sessionID string) string {
	base := os.Getenv("XDG_RUNTIME_DIR")
	if !filepath.IsAbs(base) {
		base = os.TempDir()
	}
	sum := sha256.Sum256([]byte(configPath + "\x00" + sessionID))
	leaf := filepath.Join(fmt.Sprintf("homonto-%d", os.Getuid()), hex.EncodeToString(sum[:12])+".sock")
	// A Unix socket path is limited to about 104 bytes on every platform.
	if path := filepath.Join(base, leaf); len(path) < 104 {
		return path
	}
	return filepath.Join("/tmp", leaf)
}

// ConfigSocketPath is where a multi-session server (Antigravity) listens for
// hook events, keyed by config path.
func ConfigSocketPath(configPath string) string {
	return SocketPath(configPath, "")
}

// Listen opens the session's hook socket in a private directory.
func Listen(configPath, sessionID string) (net.Listener, error) {
	return listenPath(SocketPath(configPath, sessionID))
}

// ListenConfig opens the config-scoped hook socket in a private directory.
func ListenConfig(configPath string) (net.Listener, error) {
	return listenPath(ConfigSocketPath(configPath))
}

type ownedListener struct {
	net.Listener
	lock *applylock.Lock
}

func (l *ownedListener) Close() error {
	// Close unlinks the socket. Only then may a replacement bind its name.
	return errors.Join(l.Listener.Close(), l.lock.Release())
}

func listenPath(path string) (net.Listener, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("hook socket directory %s must be a private directory", dir)
	}
	lock, err := applylock.AcquirePath(path+".lock", dir)
	if err != nil {
		return nil, fmt.Errorf("cannot claim runtime socket %s: %w", path, err)
	}
	// A crashed owner leaves a stale socket but releases its kernel lock.
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSocket != 0 {
		_ = os.Remove(path)
	}
	l, err := net.Listen("unix", path)
	if err != nil {
		_ = lock.Release()
		return nil, err
	}
	return &ownedListener{Listener: l, lock: lock}, nil
}

// HookEvent is one hook invocation relayed to the session's core.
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
		digest: sha256.Sum256([]byte(marshal(args, false))), expires: now + (5 * time.Minute).Milliseconds(),
	}
	return HookReply{CallToken: token}
}

func (s *Server) consumeCall(tool string, input any) string {
	args, _ := record(input)
	token, _ := text(args[CallTokenKey])
	delete(args, CallTokenKey)
	call, ok := s.pendingCalls[token]
	delete(s.pendingCalls, token)
	if !ok || call.tool != tool || call.expires <= s.now() || call.digest != sha256.Sum256([]byte(marshal(args, false))) {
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
