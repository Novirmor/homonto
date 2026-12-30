package hostruntime

import (
	"fmt"
	"strings"
)

// StatusLine summarizes the workflow snapshot in one line for a harness
// status bar: the nonterminal changes with their phase and task counts, and
// the health findings. It is the at-a-glance form of the OpenCode status
// panel; homonto_status reads the full snapshot.
func StatusLine(s *WorkflowSnapshot) string {
	if s == nil {
		return "homonto: workflow observation unavailable"
	}
	var parts []string
	active := 0
	for _, c := range s.Changes {
		if c.Terminal() {
			continue
		}
		active++
		if active <= 3 {
			parts = append(parts, fmt.Sprintf("%s %s %s %d/%d", c.Workflow, c.Name, c.Label(c.Phase), c.TasksCompleted, c.TasksTotal))
		}
	}
	if active > 3 {
		parts = append(parts, fmt.Sprintf("+%d more", active-3))
	}
	if active == 0 {
		parts = append(parts, "no active work")
	}
	if n := len(s.Findings); n > 0 {
		parts = append(parts, fmt.Sprintf("%d finding(s)", n))
	}
	return Bounded("homonto: "+strings.Join(parts, " · "), 512)
}

// HUDPlaceholder is the HUD plugin's row while the HUD is a placeholder
// (ADR 0096). OpenCode's HUD panel shows the same text.
const HUDPlaceholder = "homonto hud (preview)"
