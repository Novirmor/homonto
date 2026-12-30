package hostruntime

import (
	"encoding/json"
	"fmt"
	"slices"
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
		out = append(out, changeNotice(c, s.Findings))
	}
	for _, id := range n.order {
		c := n.previous[id]
		if _, present := changes[id]; !present && !c.Terminal() {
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

func changeNotice(c SnapshotChange, findings []SnapshotFinding) Notice {
	archiveOnly := c.Workflow == "to" && c.Status == "completed"
	var msg string
	if archiveOnly {
		msg = fmt.Sprintf("to: %s archived; delivery unknown", c.Name)
	} else {
		msg = fmt.Sprintf("%s: %s is %s at %s; %d/%d tasks; pending: %s", c.Workflow, c.Name, c.Status, c.Label(c.Phase),
			c.TasksCompleted, c.TasksTotal, strings.Join(c.Pending, ", "))
	}
	unhealthy := c.VerifyResult == "fail" || slices.ContainsFunc(findings, func(f SnapshotFinding) bool {
		return f.Workflow == c.Workflow && (f.Change == "" || f.Change == c.Name)
	})
	variant := "info"
	switch {
	case unhealthy:
		variant = "error"
	case c.Status == "completed" && !archiveOnly && len(c.Pending) == 0:
		variant = "success"
	case c.Status == "abandoned":
		variant = "warning"
	}
	return Notice{Bounded(msg, 1000), variant}
}
