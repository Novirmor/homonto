// Package workflowstage defines the progress vocabulary shared by the engines.
// A step describes work to do; completion is reported separately.
package workflowstage

const (
	Plan      = "plan"
	Implement = "implement"
	Verify    = "verify"
	Finish    = "finish"
)

// Step names a common stage and, when observable, a more specific action.
type Step struct {
	Stage    string `json:"stage,omitempty"`
	Substage string `json:"substage,omitempty"`
}

// Label formats a step for display, falling back to the native phase when a
// common stage is unavailable (for example in snapshots from an older binary).
func (s Step) Label(phase string) string {
	if s.Stage == "" {
		return phase
	}
	if s.Substage == "" {
		return s.Stage
	}
	return s.Stage + " / " + s.Substage
}
