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
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Novirmor/homonto/internal/applylock"
	"github.com/Novirmor/homonto/internal/gitenv"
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
	Harness         string // stable installation identity, independent of the question dialect
	WorkflowWorkers []string
	Fallback        string
	ConfigPath      string
	Hosts           []string
	SessionID       string
	Version         string
	Dialect         Dialect
	MultiSession    bool
	// Suggest counts approved shell commands for permission suggestions.
	Suggest bool
}

// NewServer binds the workflow core and the named hosting providers.
func NewServer(in io.Reader, out io.Writer, o Options) (*Server, error) {
	wf, err := NewWorkflowService(o.ConfigPath)
	if err != nil {
		return nil, err
	}
	if o.Fallback != "" && o.Harness == "" {
		return nil, errors.New("a harness identity is required for fallback state")
	}
	wf.enableFallback(o.Fallback, o.Harness)
	wf.scope.configure(o.WorkflowWorkers)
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
			return s.wf.scope.guard(run)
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
	if name == "git" {
		// Origins authorize publication; a caller's GIT_DIR must not supply them.
		cmd.Env = gitenv.Isolated()
	}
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

// Keep generic distinct from Antigravity's empty config-wide ID and Claude's
// per-session IDs (which come from the environment and cannot contain NUL).
const genericSocketID = "\x00generic"

func ListenGeneric(configPath string) (net.Listener, error) {
	return Listen(configPath, genericSocketID)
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
