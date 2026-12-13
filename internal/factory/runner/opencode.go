package runner

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/Novirmor/homonto/internal/factory/store"
)

// OpenCode runs tasks through OpenCode CLI (`opencode run --format json`).
type OpenCode struct{}

func (OpenCode) Name() string    { return "opencode" }
func (OpenCode) Available() bool { return binaryExists("opencode") }

func (OpenCode) Run(ctx context.Context, req Request, emit EmitFunc) (Result, error) {
	if req.DryRun {
		return (Mock{}).Run(ctx, req, emit)
	}
	args := []string{"run", "--format", "json"}
	if req.Model != "" {
		args = append(args, "--model", req.Model)
	}
	args = append(args, req.Prompt)
	var res Result
	var textBuf strings.Builder
	_, err := execStream(ctx, "opencode", args, req.WorkDir, req.Env, func(line string) {
		ev, sid, tokens, cost := parseOpenCodeLine(line)
		if sid != "" {
			res.SessionID = sid
		}
		res.Tokens += tokens
		res.CostUSD += cost
		if ev.Type != "" {
			if ev.Type == "text" && ev.Text != "" {
				textBuf.WriteString(ev.Text)
			}
			if emit != nil {
				emit(ev)
			}
		}
	})
	res.Text = textBuf.String()
	return res, err
}

func parseOpenCodeLine(line string) (ev store.Event, sessionID string, tokens int64, cost float64) {
	line = strings.TrimSpace(line)
	if line == "" {
		return store.Event{}, "", 0, 0
	}
	var raw struct {
		Type      string  `json:"type"`
		SessionID string  `json:"sessionID"`
		Text      string  `json:"text"`
		Tokens    int64   `json:"tokens"`
		Cost      float64 `json:"cost"`
		Part      *struct {
			Type  string `json:"type"`
			Text  string `json:"text"`
			Tool  string `json:"tool"`
			State *struct {
				Input any `json:"input"`
			} `json:"state"`
		} `json:"part"`
	}
	if err := json.Unmarshal([]byte(line), &raw); err != nil {
		return store.Event{Type: "text", Text: line}, "", 0, 0
	}
	sessionID = raw.SessionID
	if raw.Part != nil {
		switch raw.Part.Type {
		case "text":
			return store.Event{Type: "text", Text: raw.Part.Text, Tokens: raw.Tokens, CostUSD: raw.Cost}, sessionID, raw.Tokens, raw.Cost
		case "tool":
			var args string
			if raw.Part.State != nil {
				b, _ := json.Marshal(raw.Part.State.Input)
				args = string(b)
			}
			return store.Event{Type: "tool_call", ToolName: raw.Part.Tool, ToolArgs: args}, sessionID, raw.Tokens, raw.Cost
		}
	}
	if raw.Text != "" {
		return store.Event{Type: "text", Text: raw.Text, Tokens: raw.Tokens, CostUSD: raw.Cost}, sessionID, raw.Tokens, raw.Cost
	}
	return store.Event{}, sessionID, raw.Tokens, raw.Cost
}
