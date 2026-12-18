package hostruntime

import (
	"encoding/json"
	"fmt"
	"strings"
)

// UnavailableNotice is the notification for a snapshot that could not be read.
const UnavailableNotice = "Workflow observation unavailable; completion is not established"

// Notice is one idle notification and its severity: info, success, warning
// or error (OpenCode's toast variants).
type Notice struct {
	Message string `json:"message"`
	Variant string `json:"variant"`
}

// Line renders a notice for a harness without variants: unhealthy changes and
// findings are prefixed with "error: ".
func (n Notice) Line() string {
	if n.Variant == "error" && n.Message != UnavailableNotice {
		return "error: " + n.Message
	}
	return n.Message
}

// Lines renders notices with Line.
func Lines(notices []Notice) []string {
	var out []string
	for _, n := range notices {
		out = append(out, n.Line())
	}
	return out
}

// Notifier turns successive workflow snapshots into the user-facing
// notifications shown when a session goes idle: a change whose status, phase,
// tasks or health moved, a change that disappeared, and new health findings.
type Notifier struct {
	previous    map[string]SnapshotChange
	order       []string
	findings    string
	initialized bool
}

// Observe compares a snapshot (nil when it could not be read) with the last
// one and returns one notice per notification.
func (n *Notifier) Observe(s *WorkflowSnapshot) []Notice {
	if s == nil {
		return []Notice{{UnavailableNotice, "error"}}
	}
	var out []Notice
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
		variant := "info"
		archiveOnly := c.Workflow == "to" && c.Status == "completed"
		if archiveOnly {
			msg = Bounded(fmt.Sprintf("to: %s archived; delivery unknown", c.Name), 1000)
		}
		switch {
		case unhealthy:
			variant = "error"
		case c.Status == "completed" && !archiveOnly && len(c.Pending) == 0:
			variant = "success"
		case c.Status == "abandoned":
			variant = "warning"
		}
		out = append(out, Notice{msg, variant})
	}
	for _, id := range n.order {
		if c := n.previous[id]; !hasKey(changes, id) && !c.Terminal() {
			out = append(out, Notice{Bounded(fmt.Sprintf("%s: %s is no longer observable; completion is not established", c.Workflow, c.Name), 1000), "warning"})
		}
	}
	findings, _ := json.Marshal(s.Findings)
	if string(findings) != n.findings && len(s.Findings) > 0 {
		out = append(out, Notice{fmt.Sprintf("Workflow health: %d finding(s)", len(s.Findings)), "error"})
	}
	n.previous, n.order, n.findings, n.initialized = changes, order, string(findings), true
	return out
}

func hasKey(m map[string]SnapshotChange, k string) bool { _, ok := m[k]; return ok }
