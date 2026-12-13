package runner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Novirmor/homonto/internal/factory/store"
)

// Mock is a deterministic in-process runner used for --dry-run and tests.
type Mock struct{}

func (Mock) Name() string    { return "mock" }
func (Mock) Available() bool { return true }

func (Mock) Run(ctx context.Context, req Request, emit EmitFunc) (Result, error) {
	steps := []store.Event{
		{Type: "text", Text: fmt.Sprintf("[mock] Analyzing task: %s", req.Prompt)},
		{Type: "tool_call", ToolName: "read_file", ToolArgs: "README.md"},
		{Type: "tool_result", ToolName: "read_file", Text: "ok"},
	}
	for _, ev := range steps {
		select {
		case <-ctx.Done():
			return Result{}, ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
		if emit != nil {
			emit(ev)
		}
	}
	if req.DryRun && req.WorkDir != "" {
		marker := filepath.Join(req.WorkDir, ".homonto-factory-dryrun.txt")
		_ = os.WriteFile(marker, []byte(req.Prompt+"\n"), 0o644)
		if emit != nil {
			emit(store.Event{Type: "tool_call", ToolName: "write_file", ToolArgs: ".homonto-factory-dryrun.txt"})
		}
	}
	out := "[mock] Completed step."
	if emit != nil {
		emit(store.Event{Type: "text", Text: out, Tokens: 120, CostUSD: 0.001})
	}
	return Result{
		Text:      out,
		SessionID: "mock-session",
		Tokens:    120,
		CostUSD:   0.001,
	}, nil
}
