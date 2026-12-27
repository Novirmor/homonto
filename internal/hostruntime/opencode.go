package hostruntime

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// RelayProtocol is the version of the OpenCode relay protocol. The plugin
// refuses a runtime that speaks another.
const RelayProtocol = 2

// PanelUnavailable replaces the panel text when the snapshot cannot be read.
const PanelUnavailable = "Workflow observation unavailable; completion is not established. Inspect the selected config and run homonto workflow snapshot --json --config <selected-config>. No stale workflow status was reused."

// panelIdle opens the panel when no generation is active.
const panelIdle = "No active workflow work observed; missing records do not establish completion."

// OpenCodeRelay serves the workflow core to OpenCode's homonto-workflow
// plugin (ADR 0097). The plugin starts one relay per plugin instance and
// speaks JSON-RPC 2.0 with it, one message per line, in both directions:
//
//   - plugin to relay: initialize, dispatch, tool, context, panel and idle requests;
//     cancel, before and event notifications.
//   - relay to plugin: ask requests (an OpenCode permission for a running
//     tool call) and progress notifications.
//
// Every request names its OpenCode session, so one relay serves every
// session of its OpenCode instance. OpenCode's own checks — the binding, the
// session's workspace, the coordinator-only rule and the permission service —
// run in the plugin before a request arrives.
type OpenCodeRelay struct {
	in      *bufio.Reader
	out     io.Writer
	writeMu sync.Mutex
	version string

	configPath string
	snapshot   func() (string, error)
	// run executes one command for a call; `homonto` is this binary.
	run    func(ctx context.Context, argv []string, stdin *string, timeout time.Duration) (string, error)
	wf     *WorkflowService
	hosts  []*Service
	notify Notifier

	// mu serializes the core. A tool call releases it while it waits on a
	// command or a permission answer, as the plugin's event loop interleaved
	// with an awaiting tool call before.
	mu       sync.Mutex
	calls    map[string]*relayCall
	disposed bool

	pmu     sync.Mutex
	closed  bool
	nextID  int
	pending map[string]chan relayResponse
}

// RelayOptions bind a relay.
type RelayOptions struct {
	WorkflowWorkers []string
	ConfigPath      string
	Fallback        string
	Hosts           []string
	Version         string
	// Snapshot returns `homonto workflow snapshot --json` for the config.
	Snapshot func() (string, error)
}

type relayMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *relayError     `json:"error,omitempty"`
}

type relayError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    *struct {
		Code string `json:"code"`
	} `json:"data,omitempty"`
}

type relayResponse struct {
	result json.RawMessage
	err    *relayError
}

// NewOpenCodeRelay binds the workflow core and the named hosting providers
// with OpenCode's question dialect.
func NewOpenCodeRelay(in io.Reader, out io.Writer, o RelayOptions) (*OpenCodeRelay, error) {
	wf, err := NewWorkflowService(o.ConfigPath)
	if err != nil {
		return nil, err
	}
	wf.enableFallback(o.Fallback, DialectOpenCode)
	wf.scope.configure(o.WorkflowWorkers)
	if o.Snapshot == nil {
		return nil, errors.New("a snapshot reader is required")
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	r := &OpenCodeRelay{
		in: bufio.NewReaderSize(in, 64*1024), out: out, version: o.Version, configPath: o.ConfigPath,
		snapshot: o.Snapshot, wf: wf, calls: map[string]*relayCall{}, pending: map[string]chan relayResponse{},
	}
	r.run = func(ctx context.Context, argv []string, stdin *string, timeout time.Duration) (string, error) {
		return runCommand(ctx, exe, filepath.Dir(o.ConfigPath), argv, stdin, timeout)
	}
	now := func() int64 { return time.Now().UnixMilli() }
	seen := map[string]bool{}
	for _, h := range o.Hosts {
		p, ok := Providers[h]
		if !ok || seen[h] {
			return nil, fmt.Errorf("unknown or repeated hosting provider %q", h)
		}
		seen[h] = true
		svc, err := NewService(p, DialectOpenCode, o.ConfigPath, now)
		if err != nil {
			return nil, err
		}
		r.hosts = append(r.hosts, svc)
	}
	return r, nil
}

func (r *OpenCodeRelay) write(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	_, _ = r.out.Write(append(b, '\n'))
}

func (r *OpenCodeRelay) respond(id json.RawMessage, result any) {
	r.write(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
}

func (r *OpenCodeRelay) fail(id json.RawMessage, code int, msg string) {
	r.write(map[string]any{"jsonrpc": "2.0", "id": id, "error": rpcError{Code: code, Message: msg}})
}

// Tools lists every tool the relay serves, with OpenCode's descriptions.
func (r *OpenCodeRelay) Tools() []map[string]any {
	tools := r.wf.tools()
	for _, h := range r.hosts {
		tools = append(tools, ToolDefinitionsFor(h.provider, DialectOpenCode)...)
	}
	return tools
}

func (r *OpenCodeRelay) handler(name string) func(Call, any) (string, error) {
	if run := r.wf.Tool(name); run != nil {
		return run
	}
	for _, h := range r.hosts {
		if run := h.Tool(name); run != nil {
			return r.wf.scope.guard(run)
		}
	}
	return nil
}

// Serve runs until the plugin closes stdin.
func (r *OpenCodeRelay) Serve() error {
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		line, err := readLine(r.in)
		if errors.Is(err, io.EOF) {
			r.dispose()
			return nil
		}
		if err != nil {
			r.dispose()
			return err
		}
		if len(strings.TrimSpace(string(line))) == 0 {
			continue
		}
		var m relayMessage
		if err := json.Unmarshal(line, &m); err != nil || m.JSONRPC != "2.0" {
			r.fail(json.RawMessage("null"), -32700, "parse error")
			continue
		}
		if m.Method == "" {
			r.settle(m)
			continue
		}
		switch m.Method {
		case "tool":
			run, err := r.prepareTool(m.Params)
			if err != nil {
				r.reply(m, nil, err)
				continue
			}
			wg.Go(func() {
				result, err := run()
				r.reply(m, result, err)
			})
		case "context", "panel", "idle":
			// Requests that read the snapshot or wait on the plugin run
			// beside the loop, so events keep flowing meanwhile.
			wg.Add(1)
			go func(m relayMessage) { defer wg.Done(); r.request(m) }(m)
		default:
			r.request(m)
		}
	}
}

// settle hands a response to the request waiting on it.
func (r *OpenCodeRelay) settle(m relayMessage) {
	r.pmu.Lock()
	ch := r.pending[string(m.ID)]
	delete(r.pending, string(m.ID))
	r.pmu.Unlock()
	if ch != nil {
		ch <- relayResponse{m.Result, m.Error}
	}
}

func (r *OpenCodeRelay) request(m relayMessage) {
	result, err := r.dispatch(m.Method, m.Params)
	r.reply(m, result, err)
}

func (r *OpenCodeRelay) reply(m relayMessage, result any, err error) {
	if len(m.ID) == 0 {
		return
	}
	if err != nil {
		r.fail(m.ID, -32000, err.Error())
		return
	}
	r.respond(m.ID, result)
}

func (r *OpenCodeRelay) dispatch(method string, raw json.RawMessage) (any, error) {
	var p struct {
		SessionID string          `json:"sessionID"`
		CallID    string          `json:"callID"`
		Tool      string          `json:"tool"`
		Type      string          `json:"type"`
		Args      json.RawMessage `json:"args"`
		Data      json.RawMessage `json:"data"`
	}
	if len(raw) > 0 && json.Unmarshal(raw, &p) != nil {
		return nil, errors.New("invalid parameters")
	}
	switch method {
	case "initialize":
		return map[string]any{"protocol": RelayProtocol, "workflowWorkers": slices.Sorted(maps.Keys(r.wf.scope.workers)), "version": r.version, "tools": r.Tools()}, nil
	case "cancel":
		r.cancel(p.CallID)
	case "context":
		return map[string]any{"blocks": r.Context(p.SessionID)}, nil
	case "panel":
		return map[string]any{"text": r.Panel(p.SessionID)}, nil
	case "idle":
		return map[string]any{"notices": r.Idle()}, nil
	case "before":
		r.before(p.Tool, p.SessionID, p.CallID, p.Args)
	case "event":
		data, _ := decode(string(p.Data))
		fields, _ := record(data)
		r.Event(p.Type, fields)
	case "ping":
		return map[string]any{}, nil
	case "dispatch":
		r.mu.Lock()
		defer r.mu.Unlock()
		return map[string]any{"deny": r.wf.scope.dispatch(p.SessionID, p.Tool, hookValue(p.Args))}, nil
	default:
		return nil, errors.New("method not found")
	}
	return nil, nil
}

// --- requests ---------------------------------------------------------------

func validID(v string) bool { return v != "" && len(v) <= 256 }

// Reserve the call before reading another message. Both cancel and session
// deletion must see queued calls as well as running ones.
func (r *OpenCodeRelay) prepareTool(raw json.RawMessage) (func() (any, error), error) {
	var p struct {
		SessionID string          `json:"sessionID"`
		CallID    string          `json:"callID"`
		Name      string          `json:"name"`
		Args      json.RawMessage `json:"args"`
	}
	if json.Unmarshal(raw, &p) != nil || !validID(p.SessionID) || !validID(p.CallID) {
		return nil, errors.New("[missing_call_id] tool invocation session or ID is missing or invalid")
	}
	run := r.handler(p.Name)
	if run == nil {
		return nil, errors.New("unknown tool")
	}
	var args any
	if len(p.Args) > 0 && string(p.Args) != "null" {
		v, err := decode(string(p.Args))
		if err != nil {
			return nil, errors.New("invalid tool arguments")
		}
		args = v
	}
	ctx, cancel := context.WithCancel(context.Background())
	c := &relayCall{r: r, sessionID: p.SessionID, callID: p.CallID, ctx: ctx, cancel: cancel}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.disposed || r.calls[p.CallID] != nil {
		cancel()
		return nil, errors.New("[invocation_cancelled] runtime disposed or call already running; start a new invocation")
	}
	r.calls[p.CallID] = c
	return func() (any, error) {
		r.mu.Lock()
		defer r.mu.Unlock()
		defer delete(r.calls, p.CallID)
		defer cancel()
		if err := c.Err(); err != nil {
			return nil, err
		}
		out, err := run(c, args)
		if err != nil {
			return nil, err
		}
		return map[string]any{"content": out}, nil
	}, nil
}

func (r *OpenCodeRelay) cancel(callID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if c := r.calls[callID]; c != nil {
		c.cancel()
	}
}

func (r *OpenCodeRelay) readSnapshot() *WorkflowSnapshot {
	raw, err := r.snapshot()
	if err != nil {
		return nil
	}
	s, err := ParseSnapshot(raw, r.configPath)
	if err != nil {
		return nil
	}
	return &s
}

// Context is what one model request adds to a session's system prompt: the
// continuation policy (only when the snapshot was observed), the snapshot or
// the unavailable notice, a pending worker handback notice and each host's
// draft state.
func (r *OpenCodeRelay) Context(sessionID string) []string {
	snap := r.readSnapshot()
	r.mu.Lock()
	defer r.mu.Unlock()
	blocked := r.wf.Handback.Take(sessionID)
	recovery := r.wf.recovery.pending(sessionID)
	if filtered := r.wf.Handback.takeModelBlocks(sessionID); filtered != "" {
		recovery = strings.TrimSpace(filtered + "\n\n" + recovery)
	}
	room := ContextSnapshotLimit
	if blocked != "" {
		room -= HandbackLimit
	}
	out := contextBlocks(snap, r.configPath, blocked, room-len(recovery))
	if recovery != "" {
		out = append(out, recovery)
	}
	for _, h := range r.hosts {
		out = append(out, h.DraftContext(sessionID))
	}
	return out
}

// Panel is the workflow panel's text.
func (r *OpenCodeRelay) Panel(sessionID string) string {
	status := r.panelSnapshot()
	if pending := r.wf.recovery.pending(sessionID); pending != "" {
		return Bounded(pending+"\n\n"+status, ContextLimit)
	}
	return status
}

func (r *OpenCodeRelay) panelSnapshot() string {
	snap := r.readSnapshot()
	if snap == nil {
		return PanelUnavailable
	}
	status := RenderContext(*snap, r.configPath)
	if slices.ContainsFunc(snap.Changes, func(c SnapshotChange) bool { return !c.Terminal() }) {
		return Bounded(status, ContextLimit)
	}
	lines := []string{panelIdle}
	if status != "" {
		lines = append(lines, status)
	}
	return Bounded(strings.Join(lines, "\n"), ContextLimit)
}

// Idle returns the notifications for a session that went idle.
func (r *OpenCodeRelay) Idle() []Notice {
	snap := r.readSnapshot()
	r.mu.Lock()
	defer r.mu.Unlock()
	notices := r.notify.Observe(snap)
	if notices == nil {
		notices = []Notice{}
	}
	return notices
}

// --- events -----------------------------------------------------------------

// before correlates the coordinator's question call with its draft.
func (r *OpenCodeRelay) before(tool, sessionID, callID string, rawArgs json.RawMessage) {
	if tool != "question" {
		return
	}
	args, err := decode(string(rawArgs))
	if err != nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, h := range r.hosts {
		h.QuestionBefore(sessionID, callID, args)
	}
}

// Event applies one OpenCode event. "session.child" is the plugin's
// normalized report of a worker session in this project, from its creation
// event or a lookup after a reload.
func (r *OpenCodeRelay) Event(kind string, data map[string]any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	str := func(k string) string { v, _ := text(data[k]); return v }
	switch kind {
	case "session.child":
		r.wf.Handback.Session(str("sessionID"), str("parentID"), str("agent"))
		return
	case "worker.safeguard":
		if recovery := r.wf.recovery; recovery != nil {
			r.wf.Handback.modelBlock(str("sessionID"), str("assistantMessageID"), recovery.worker, str("reason"))
		}
		return
	case "permission.asked":
		list, _ := data["resources"].([]any)
		var resources []string
		for _, v := range list {
			if s, ok := text(v); ok && s != "" {
				resources = append(resources, s)
			}
		}
		if str("action") != "" {
			r.wf.Handback.Asked(str("sessionID"), str("id"), str("action"), resources)
		}
		return
	case "permission.replied":
		if str("reply") != "" {
			r.wf.Handback.Replied(str("sessionID"), str("requestID"), str("reply"))
		}
		return
	case "session.deleted":
		id := str("sessionID")
		if info, ok := record(data["info"]); ok {
			id, _ = text(info["id"])
		}
		if id != "" {
			r.wf.Handback.Deleted(id)
			delete(r.wf.scope.active, id)
			for _, c := range r.calls {
				if c.sessionID == id {
					c.cancel()
				}
			}
		}
	}
	if r.wf.recovery != nil {
		r.wf.recovery.openCodeEvent(kind, data)
	}
	for _, h := range r.hosts {
		h.OpenCodeEvent(kind, data)
	}
}

func (r *OpenCodeRelay) dispose() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.disposed = true
	for _, c := range r.calls {
		c.cancel()
	}
	for _, h := range r.hosts {
		h.Dispose()
	}
	r.wf.Handback.Clear()
	r.pmu.Lock()
	r.closed = true
	for id, ch := range r.pending {
		close(ch)
		delete(r.pending, id)
	}
	r.pmu.Unlock()
}

// --- calls back into the plugin ------------------------------------------------

// ask sends a request to the plugin and waits for its answer or ctx.
func (r *OpenCodeRelay) ask(ctx context.Context, method string, params any) (json.RawMessage, error) {
	r.pmu.Lock()
	if r.closed {
		r.pmu.Unlock()
		return nil, errCancelled
	}
	r.nextID++
	id, _ := json.Marshal(r.nextID)
	ch := make(chan relayResponse, 1)
	r.pending[string(id)] = ch
	r.pmu.Unlock()
	r.write(map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(id), "method": method, "params": params})
	select {
	case res, ok := <-ch:
		if !ok {
			return nil, errCancelled
		}
		if res.err != nil {
			e := &AskError{Message: res.err.Message}
			if res.err.Data != nil {
				e.Code = res.err.Data.Code
			}
			return nil, e
		}
		return res.result, nil
	case <-ctx.Done():
		r.pmu.Lock()
		delete(r.pending, string(id))
		r.pmu.Unlock()
		return nil, errCancelled
	}
}

// relayCall is one OpenCode tool invocation. It runs with the relay's core
// lock held and releases it while it waits.
type relayCall struct {
	r         *OpenCodeRelay
	sessionID string
	callID    string
	ctx       context.Context
	cancel    context.CancelFunc
}

func (c *relayCall) SessionID() string { return c.sessionID }

func (c *relayCall) Err() error {
	if c.ctx.Err() != nil {
		return errCancelled
	}
	return nil
}

func (c *relayCall) Run(argv []string, stdin *string, timeout time.Duration) (string, error) {
	c.r.mu.Unlock()
	defer c.r.mu.Lock()
	return c.r.run(c.ctx, argv, stdin, timeout)
}

// Ask has the plugin request an OpenCode permission for this call and waits
// for the answer.
func (c *relayCall) Ask(permission string, patterns []string, metadata map[string]any) error {
	c.r.mu.Unlock()
	defer c.r.mu.Lock()
	_, err := c.r.ask(c.ctx, "ask", map[string]any{
		"sessionID": c.sessionID, "callID": c.callID,
		"permission": permission, "patterns": patterns, "metadata": metadata,
	})
	return err
}

func (c *relayCall) Progress(stage string) {
	c.r.write(map[string]any{"jsonrpc": "2.0", "method": "progress", "params": map[string]any{"callID": c.callID, "stage": stage}})
}
