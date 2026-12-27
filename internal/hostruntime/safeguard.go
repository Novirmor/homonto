package hostruntime

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Novirmor/homonto/internal/applylock"
	"github.com/Novirmor/homonto/internal/fsutil"
)

// The runtime records dispatch reservations, never prompts, answers or edits.
// A crash after reservation is ambiguous: inspect the worker, don't replay it.
type safeguard struct {
	configPath string
	harness    string
	worker     string
}

type recoveryAttempt struct {
	Phase   string `json:"phase"`
	Reason  string `json:"reason,omitempty"`
	Marker  string `json:"marker,omitempty"`
	Request string `json:"request,omitempty"`
}

// safeguardReasons are the harness signals that start a reassessment. Every
// safeguard takes the same route: the original worker, one automatic retry
// with added context, then one retry with the user's clarification.
var safeguardReasons = []string{"content-filter", "cyber_policy"}

func reservationReason(action string) string {
	if action == "cyber_policy" {
		return "cyber_policy"
	}
	return "content-filter"
}

type recoveryLedger map[string]recoveryAttempt

type modelNotice struct {
	session string
	line    string
}

// Keep model stops separate from rejected permission prompts. Only
// the parent can match a worker session to its actual workflow assignment.
func (h *Handback) modelBlock(session, message, fallback, reason string) {
	child, ok := h.children[session]
	if !ok || len(h.modelBlocks) >= h.capacity {
		return
	}
	lines := h.modelBlocks[child.parentID]
	// A terminal execution event can omit the message ID or follow a generic
	// finish. The explicit policy code names the block for the whole worker
	// session and replaces its generic notice.
	// A report without a reason is the harness's generic filter stop.
	if reason == "" {
		reason = safeguardReasons[0]
	}
	if !slices.Contains(safeguardReasons, reason) || h.filtered[session] == "policy" {
		return
	}
	policy := reason == "cyber_policy"
	if !policy && (!validID(message) || h.filtered[session] == "message:"+message) {
		return
	}
	if policy {
		h.filtered[session] = "policy"
		lines = slices.DeleteFunc(lines, func(n modelNotice) bool { return n.session == session })
	} else {
		h.filtered[session] = "message:" + message
		if len(lines) >= 8 {
			return
		}
	}
	kind := "worker"
	if child.agent == fallback {
		kind = "fallback (continue the existing case; never restart automatic recovery)"
	}
	notice := modelNotice{session, fmt.Sprintf("- %s: %s %s session %s", reason, kind, quoteLimited(child.agent, 64), quoteLimited(session, 100))}
	if policy {
		h.modelBlocks[child.parentID] = append([]modelNotice{notice}, lines[:min(7, len(lines))]...)
		return
	}
	h.modelBlocks[child.parentID] = append(lines, notice)
}

func (h *Handback) takeModelBlocks(session string) string {
	notices := h.modelBlocks[session]
	delete(h.modelBlocks, session)
	if len(notices) == 0 {
		return ""
	}
	lines := []string{"## Homonto model safeguard blocks", "Match these worker IDs to unfinished assignments and follow Model safeguard blocks. This is not permission to act."}
	for _, notice := range notices {
		lines = append(lines, notice.line)
	}
	return Bounded(strings.Join(lines, "\n"), HandbackLimit)
}

func (w *WorkflowService) enableFallback(name, harness string) {
	if name != "" {
		w.recovery = &safeguard{configPath: w.configPath, harness: harness, worker: name}
	}
}

var safeguardActions = []string{"status", "automatic", "cyber_policy", "ask", "clarified", "done", "stop"}

func (w *WorkflowService) tools() []map[string]any {
	tools := WorkflowToolDefinitions()
	if w.scope.workers != nil {
		tools = append(tools, scopeDefinition())
	}
	if w.recovery != nil {
		tools = append(tools, map[string]any{
			"name":        "homonto_safeguard",
			"description": "Coordinator only. Track a safeguard reassessment by stable flow/task/step ID. Reserve automatic, or cyber_policy when the report names that code, before the second attempt and clarified before the third. Ask returns the marker for one native question. Grants no permissions.",
			"inputSchema": map[string]any{
				"type": "object", "additionalProperties": false, "required": []string{"assignment", "action"},
				"properties": map[string]any{
					"assignment": map[string]any{"type": "string", "description": "Stable flow.change.task.step identifier; letters, digits, dot, dash or underscore. No prompt text."},
					"action":     map[string]any{"type": "string", "enum": safeguardActions},
				},
			},
		})
	}
	return tools
}

func (s *safeguard) path(session string) string {
	return s.ledgerPath(session, "harness:"+s.harness)
}

func (s *safeguard) ledgerPath(session, owner string) string {
	key := sha256.Sum256([]byte(s.configPath + "\x00" + owner + "\x00" + session))
	return filepath.Join(filepath.Dir(s.configPath), ".homonto", "safeguards", fmt.Sprintf("%x.json", key))
}

func validAssignment(id string) bool {
	return len(id) <= 128 && changeName.MatchString(id)
}

func (s *safeguard) load(session string) (recoveryLedger, error) {
	path := s.path(session)
	if err := fsutil.RequireRealParents(filepath.Dir(s.configPath), filepath.Dir(path)); err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	// Frozen v0.43 wire values, never derived from the current Dialect.
	// Read through until the first successful update writes the stable key.
	if errors.Is(err, os.ErrNotExist) {
		if legacy, ok := map[string]string{"claude": "0", "opencode": "1", "antigravity": "2", "generic": "3"}[s.harness]; ok {
			path = s.ledgerPath(session, legacy)
			info, err = os.Lstat(path)
		}
	}
	if errors.Is(err, os.ErrNotExist) {
		return recoveryLedger{}, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 128*1024 {
		return nil, errors.New("invalid safeguard state file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var ledger recoveryLedger
	if json.Unmarshal(data, &ledger) != nil || ledger == nil || len(ledger) > 256 {
		return nil, errors.New("unreadable safeguard state; refusing to reset retry limits")
	}
	for id, a := range ledger {
		if !validAssignment(id) || !slices.Contains([]string{"automatic", "waiting", "answered", "clarified", "done", "stopped"}, a.Phase) ||
			(a.Phase == "waiting" && (len(a.Marker) != 12 || !validAssignment(a.Marker))) ||
			(a.Reason != "" && !slices.Contains(safeguardReasons, a.Reason)) {
			return nil, errors.New("invalid safeguard assignment state")
		}
	}
	return ledger, nil
}

func (s *safeguard) update(session, id, action string, dialog recoveryAttempt) (result recoveryAttempt, err error) {
	path := s.path(session)
	dir := filepath.Dir(path)
	if err := fsutil.RequireRealParents(filepath.Dir(s.configPath), dir); err != nil {
		return result, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return result, err
	}
	lock, err := applylock.AcquirePath(path+".lock", dir)
	if err != nil {
		return result, err
	}
	defer func() { err = errors.Join(err, lock.Release()) }()
	ledger, err := s.load(session)
	if err != nil {
		return result, err
	}
	prev := ledger[id]
	result.Reason = prev.Reason
	switch {
	case (action == "automatic" || action == "cyber_policy") && prev.Phase == "" && len(ledger) < 256:
		result.Phase, result.Reason = "automatic", reservationReason(action)
	case action == "bind" && prev.Phase == "waiting" && prev.Marker == dialog.Marker && prev.Request == "" && dialog.Request != "":
		for other, existing := range ledger {
			if other != id && existing.Request == dialog.Request {
				return result, fmt.Errorf("safeguard: request already bound")
			}
		}
		result = dialog
	case action == "ask" && prev.Phase == "automatic":
		result = recoveryAttempt{Phase: "waiting", Reason: prev.Reason, Marker: rand.Text()[:12]}
	case action == "reply" && prev.Phase == "waiting" && prev.Request != "" && prev == dialog:
		result.Phase = "answered"
	case action == "dismiss" && prev.Phase == "waiting" && prev.Request != "" && prev == dialog:
		result.Phase = "stopped"
	case action == "clarified" && prev.Phase == "answered":
		result.Phase = "clarified"
	case action == "done" && (prev.Phase == "automatic" || prev.Phase == "clarified"):
		result.Phase = "done"
	case action == "stop" && prev.Phase != "" && prev.Phase != "done" && prev.Phase != "stopped":
		result.Phase = "stopped"
	default:
		return result, fmt.Errorf("safeguard: cannot apply %q in phase %q; inspect status, do not redispatch", action, prev.Phase)
	}
	ledger[id] = result
	data, err := json.Marshal(ledger)
	if err != nil {
		return result, err
	}
	return result, fsutil.WriteControlPlaneWithin(filepath.Dir(s.configPath), path, data, 0o600)
}

func (s *safeguard) tool(c Call, args any) (string, error) {
	in, err := strictArgs(args, "assignment", "action")
	if err != nil {
		return "", err
	}
	id, _ := text(in["assignment"])
	action, _ := text(in["action"])
	session := c.SessionID()
	if !validAssignment(id) || !validID(session) || !slices.Contains(safeguardActions, action) {
		return "", errors.New("invalid safeguard action, assignment or session")
	}
	if err := c.Err(); err != nil {
		return "", err
	}
	var attempt recoveryAttempt
	if action == "status" {
		ledger, err := s.load(session)
		if err != nil {
			return "", err
		}
		attempt = ledger[id]
		if attempt.Phase == "" {
			attempt.Phase = "new"
		}
	} else {
		attempt, err = s.update(session, id, action, recoveryAttempt{})
		if err != nil {
			return "", err
		}
	}
	response := map[string]string{"assignment": id, "phase": attempt.Phase}
	if attempt.Reason != "" {
		response["reason"] = attempt.Reason
	}
	switch action {
	case "automatic", "cyber_policy", "clarified":
		response["dispatchOnce"] = s.worker
	case "ask":
		response["questionPrefix"] = "[SF-" + attempt.Marker + "] "
	}
	data, err := json.Marshal(response)
	return string(data), err
}

// Pending is session-local and survives compaction and runtime restarts.
func (s *safeguard) pending(session string) string {
	if s == nil || !validID(session) {
		return ""
	}
	ledger, err := s.load(session)
	if err != nil {
		return "Homonto safeguard state unavailable. Do not retry until state is readable."
	}
	var lines []string
	for _, id := range slices.Sorted(maps.Keys(ledger)) {
		if attempt := ledger[id]; attempt.Phase != "done" && attempt.Phase != "stopped" {
			lines = append(lines, fmt.Sprintf("- %s: %s (%s)", id, attempt.Phase, attempt.Reason))
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return Bounded("## Homonto safeguard recovery\nExisting reservations, not new dispatches. Inspect the interrupted work before resuming.\n"+strings.Join(lines, "\n"), HandbackLimit)
}
