package hostruntime

import (
	"errors"
	"strings"
)

// taskScope belongs to a runtime instance. Its server/relay lock serializes
// transitions with dispatch checks and tool execution. A fresh session starts
// with no workflow privileges, including after a runtime restart.
type taskScope struct {
	workers map[string]bool
	active  map[string]string
}

func (s *taskScope) configure(workers []string) {
	if workers == nil {
		return
	}
	s.workers = make(map[string]bool)
	for _, worker := range workers {
		s.workers[worker] = true
	}
	s.active = make(map[string]string)
}

func scopeDefinition() map[string]any {
	return map[string]any{
		"name":        "homonto_scope",
		"description": "Coordinator only. Select the current task scope on entry or resume. Suspend workflow privileges for engine execution. Return only after collecting the engine result. End clears the task.",
		"inputSchema": map[string]any{
			"type": "object", "additionalProperties": false, "required": []string{"action"},
			"properties": map[string]any{"action": map[string]any{"type": "string", "enum": []string{"workflow", "engine", "return", "end"}}},
		},
	}
}

func (s *taskScope) transition(c Call, args any) (string, error) {
	m, err := strictArgs(args, "action")
	if err != nil {
		return "", err
	}
	id := c.SessionID()
	mode := s.active[id]
	switch m["action"] {
	case "workflow":
		if mode == "engine" || mode == "delegated" {
			return "", errors.New("finish the active engine first")
		}
		mode = "workflow"
	case "engine":
		if mode == "workflow" || mode == "delegated" {
			mode = "delegated"
		} else {
			mode = "engine"
		}
	case "return":
		if mode != "delegated" {
			return "", errors.New("no parent workflow")
		}
		mode = "workflow"
	case "end":
		delete(s.active, id)
		return "idle", nil
	default:
		return "", errors.New("unknown scope action")
	}
	s.active[id] = mode
	return mode, nil
}

func (s *taskScope) guard(run func(Call, any) (string, error)) func(Call, any) (string, error) {
	if s.workers == nil {
		return run
	}
	return func(c Call, args any) (string, error) {
		if s.active[c.SessionID()] != "workflow" {
			return "", errors.New("workflow tool outside active workflow scope; use homonto_scope for a requested workflow or return from a completed delegation")
		}
		return run(c, args)
	}
}

func (s *taskScope) dispatch(id, tool string, input any) string {
	if s.workers == nil || s.active[id] == "workflow" {
		return ""
	}
	switch strings.ToLower(tool) {
	case "task", "agent", "subagent", "spawn_agent", "invoke_subagent":
	default:
		return ""
	}
	specs := []any{input}
	for _, key := range []string{"tasks", "chain", "Subagents"} {
		batch, _ := fieldOf(input, key).([]any)
		specs = append(specs, batch...)
	}
	for _, spec := range specs {
		for _, key := range []string{"agent", "subagent_type", "subagentType", "TypeName", "name"} {
			name, _ := text(fieldOf(spec, key))
			if s.workers[name] {
				return "workflow worker outside active workflow scope; use homonto_scope for a requested workflow or return from a completed delegation"
			}
		}
	}
	return ""
}
