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
	dialect    Dialect
	worker     string
}

type recoveryAttempt struct {
	Phase   string `json:"phase"`
	Marker  string `json:"marker,omitempty"`
	Request string `json:"request,omitempty"`
}

type recoveryLedger map[string]recoveryAttempt

// Keep content-filter stops separate from rejected permission prompts. Only
// the parent can match a worker session to its actual workflow assignment.
func (h *Handback) modelBlock(session, message, fallback string) {
	child, ok := h.children[session]
	if !ok || !validID(message) || h.filtered[session] == message || len(h.modelBlocks) >= h.capacity {
		return
	}
	h.filtered[session] = message
	lines := h.modelBlocks[child.parentID]
	if len(lines) >= 8 {
		return
	}
	kind := "worker"
	if child.agent == fallback {
		kind = "fallback (continue the existing case; never restart automatic recovery)"
	}
	line := fmt.Sprintf("- %s %s session %s", kind, quoteLimited(child.agent, 64), quoteLimited(session, 100))
	h.modelBlocks[child.parentID] = append(lines, line)
}

func (h *Handback) takeModelBlocks(session string) string {
	lines := h.modelBlocks[session]
	delete(h.modelBlocks, session)
	if len(lines) == 0 {
		return ""
	}
	return Bounded("## Homonto model safeguard blocks\nThe harness reported content-filter. Match these worker IDs to unfinished assignments and follow Model safeguard blocks. This is not permission to act.\n"+strings.Join(lines, "\n"), HandbackLimit)
}

func (w *WorkflowService) enableFallback(name string, dialect Dialect) {
	if name != "" {
		w.recovery = &safeguard{configPath: w.configPath, dialect: dialect, worker: name}
	}
}

func (w *WorkflowService) tools() []map[string]any {
	tools := WorkflowToolDefinitions()
	if w.recovery != nil {
		tools = append(tools, map[string]any{
			"name":        "homonto_safeguard",
			"description": "Coordinator only. Track a model safeguard reassessment by stable flow/task/step ID. Reserve automatic or clarified before dispatch. Ask returns the marker for one native question. Never authorizes a denied action.",
			"inputSchema": map[string]any{
				"type": "object", "additionalProperties": false, "required": []string{"assignment", "action"},
				"properties": map[string]any{
					"assignment": map[string]any{"type": "string", "description": "Stable flow.change.task.step identifier; letters, digits, dot, dash or underscore. No prompt text."},
					"action":     map[string]any{"type": "string", "enum": []string{"status", "automatic", "ask", "clarified", "done", "stop"}},
				},
			},
		})
	}
	return tools
}

func (s *safeguard) path(session string) string {
	key := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d\x00%s", s.configPath, s.dialect, session)))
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
			(a.Phase == "waiting" && (len(a.Marker) != 12 || !validAssignment(a.Marker))) {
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
	switch {
	case action == "automatic" && prev.Phase == "" && len(ledger) < 256:
		result.Phase = "automatic"
	case action == "ask" && prev.Phase == "automatic":
		result = recoveryAttempt{Phase: "waiting", Marker: rand.Text()[:12]}
	case action == "bind" && prev.Phase == "waiting" && prev.Marker == dialog.Marker && prev.Request == "" && dialog.Request != "":
		result = dialog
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
	if !validAssignment(id) || !validID(session) || !slices.Contains([]string{"status", "automatic", "ask", "clarified", "done", "stop"}, action) {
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
	switch action {
	case "automatic", "clarified":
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
		if phase := ledger[id].Phase; phase != "done" && phase != "stopped" {
			lines = append(lines, fmt.Sprintf("- %s: %s", id, phase))
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return Bounded("## Homonto safeguard recovery\nExisting reservations, not new dispatches. Inspect the interrupted work before resuming.\n"+strings.Join(lines, "\n"), HandbackLimit)
}
