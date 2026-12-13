package runner

import (
	"context"
	"strings"

	"github.com/Novirmor/homonto/internal/factory/store"
)

// Antigravity runs tasks through Google Antigravity CLI (`agy -p`).
type Antigravity struct{}

func (Antigravity) Name() string    { return "antigravity" }
func (Antigravity) Available() bool { return binaryExists("agy") }

func (Antigravity) Run(ctx context.Context, req Request, emit EmitFunc) (Result, error) {
	if req.DryRun {
		return (Mock{}).Run(ctx, req, emit)
	}
	args := []string{"-p", req.Prompt}
	if req.Model != "" {
		args = append(args, "--model", req.Model)
	}
	var textBuf strings.Builder
	_, err := execStream(ctx, "agy", args, req.WorkDir, req.Env, func(line string) {
		if line == "" {
			return
		}
		textBuf.WriteString(line)
		textBuf.WriteByte('\n')
		if emit != nil {
			emit(store.Event{Type: "text", Text: line})
		}
	})
	return Result{Text: textBuf.String()}, err
}
