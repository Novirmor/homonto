package hostruntime

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Notifier turns successive workflow snapshots into the user-facing
// notifications the OpenCode plugin shows when a session goes idle: a change
// whose status, phase, tasks or health moved, a change that disappeared, and
// new health findings. It mirrors the plugin's idle handler.
type Notifier struct {
	previous    map[string]SnapshotChange
	findings    string
	initialized bool
}

// Observe compares a snapshot (nil when it could not be read) with the last
// one and returns one line per notification.
func (n *Notifier) Observe(s *WorkflowSnapshot) []string {
	if s == nil {
		return []string{"Workflow observation unavailable; completion is not established"}
	}
	var out []string
	changes := map[string]SnapshotChange{}
	var order []string
	for _, c := range s.Changes {
		id := c.Workflow + "\x00" + c.Identity
		if _, dup := changes[id]; !dup {
			order = append(order, id)
		}
		changes[id] = c
	}
	for _, id := range order {
		c := changes[id]
		before, seen := n.previous[id]
		if !n.initialized && c.Terminal() {
			continue
		}
		if seen && jsonText(before) == jsonText(c) {
			continue
		}
		unhealthy := c.VerifyResult == "fail"
		for _, f := range s.Findings {
			if f.Workflow == c.Workflow && (f.Change == "" || f.Change == c.Name) {
				unhealthy = true
			}
		}
		pending := c.Pending
		if pending == nil {
			pending = []string{}
		}
		msg := Bounded(fmt.Sprintf("%s: %s is %s at %s; %d/%d tasks; pending: %s", c.Workflow, c.Name, c.Status, c.Phase,
			c.TasksCompleted, c.TasksTotal, strings.Join(pending, ", ")), 1000)
		if unhealthy {
			msg = "error: " + msg
		}
		out = append(out, msg)
	}
	for id, c := range n.previous {
		if _, still := changes[id]; !still && !c.Terminal() {
			out = append(out, Bounded(fmt.Sprintf("%s: %s is no longer observable; completion is not established", c.Workflow, c.Name), 1000))
		}
	}
	findings, _ := json.Marshal(s.Findings)
	if string(findings) != n.findings && len(s.Findings) > 0 {
		out = append(out, fmt.Sprintf("error: Workflow health: %d finding(s)", len(s.Findings)))
	}
	n.previous, n.findings, n.initialized = changes, string(findings), true
	return out
}
