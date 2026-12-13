package store

import "time"

// RunStatus is the lifecycle state of one factory run.
type RunStatus string

const (
	StatusQueued    RunStatus = "queued"
	StatusRunning   RunStatus = "running"
	StatusWaiting   RunStatus = "waiting"
	StatusReview    RunStatus = "review"
	StatusDone      RunStatus = "done"
	StatusFailed    RunStatus = "failed"
	StatusCancelled RunStatus = "cancelled"
)

// IsTerminal reports whether the run will not execute further steps.
func (s RunStatus) IsTerminal() bool {
	switch s {
	case StatusReview, StatusDone, StatusFailed, StatusCancelled:
		return true
	default:
		return false
	}
}

// StepState records the execution state of one step in a workflow.
type StepState struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"` // "agent" | "command"
	Status     string     `json:"status"`
	Attempts   int        `json:"attempts"`
	Tokens     int64      `json:"tokens,omitempty"`
	CostUSD    float64    `json:"costUsd,omitempty"`
	Error      string     `json:"error,omitempty"`
	SessionID  string     `json:"sessionId,omitempty"`
	StartedAt  *time.Time `json:"startedAt,omitempty"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
}

// Usage is a live resource sample for an active run's process tree.
type Usage struct {
	CPUPct    float64 `json:"cpuPct"`
	RSSBytes  uint64  `json:"rssBytes"`
	ProcCount int     `json:"procCount"`
}

// RunRecord is the persisted metadata for a single factory run.
type RunRecord struct {
	ID           string      `json:"id"`
	ProjectID    string      `json:"projectId"`
	GroupID      string      `json:"groupId,omitempty"`
	Variant      int         `json:"variant,omitempty"`
	Title        string      `json:"title"`
	Task         string      `json:"task"`
	Workflow     string      `json:"workflow"`
	Runner       string      `json:"runner"`
	Model        string      `json:"model,omitempty"`
	Status       RunStatus   `json:"status"`
	Archived     bool        `json:"archived,omitempty"`
	Priority     int64       `json:"priority,omitempty"`
	WorktreePath string      `json:"worktreePath,omitempty"`
	Branch       string      `json:"branch,omitempty"`
	BaseBranch   string      `json:"baseBranch,omitempty"`
	PRURL        string      `json:"prUrl,omitempty"`
	Steps        []StepState `json:"steps,omitempty"`
	TokensUsed   int64       `json:"tokensUsed,omitempty"`
	CostUSD      float64     `json:"costUsd,omitempty"`
	PeakRSSBytes uint64      `json:"peakRssBytes,omitempty"`
	Usage        *Usage      `json:"usage,omitempty"` // live-only, not persisted
	Error        string      `json:"error,omitempty"`
	CreatedAt    time.Time   `json:"createdAt"`
	StartedAt    *time.Time  `json:"startedAt,omitempty"`
	FinishedAt   *time.Time  `json:"finishedAt,omitempty"`
}

// Event is one append-only NDJSON record in runs/<id>.ndjson.
type Event struct {
	Seq       int64     `json:"seq"`
	Timestamp time.Time `json:"timestamp"`
	Type      string    `json:"type"` // status | step_start | step_end | text | tool_call | tool_result | error | usage
	StepID    string    `json:"stepId,omitempty"`
	Text      string    `json:"text,omitempty"`
	ToolName  string    `json:"toolName,omitempty"`
	ToolArgs  string    `json:"toolArgs,omitempty"`
	Error     string    `json:"error,omitempty"`
	Tokens    int64     `json:"tokens,omitempty"`
	CostUSD   float64   `json:"costUsd,omitempty"`
}

// ProjectConfig holds per-project factory settings in .homonto/factory/config.json.
type ProjectConfig struct {
	MaxParallel       int    `json:"maxParallel"`
	WorktreeRetention int    `json:"worktreeRetention"`
	DefaultRunner     string `json:"defaultRunner,omitempty"`
	BaseBranch        string `json:"baseBranch,omitempty"`
}

// DefaultProjectConfig returns the default settings for a project.
func DefaultProjectConfig() ProjectConfig {
	return ProjectConfig{
		MaxParallel:       2,
		WorktreeRetention: 10,
	}
}

// ProjectEntry is one registered project in ~/.config/homonto/factory.json.
type ProjectEntry struct {
	ID      string    `json:"id"`
	Path    string    `json:"path"`
	Name    string    `json:"name"`
	AddedAt time.Time `json:"addedAt"`
}
