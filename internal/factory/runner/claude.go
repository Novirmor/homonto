package runner

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/Novirmor/homonto/internal/factory/store"
)

// Claude runs tasks through Claude Code CLI (`claude -p`).
type Claude struct{}

func (Claude) Name() string    { return "claude" }
func (Claude) Available() bool { return binaryExists("claude") }

func (Claude) Run(ctx context.Context, req Request, emit EmitFunc) (Result, error) {
	if req.DryRun {
		return (Mock{}).Run(ctx, req, emit)
	}
	args := []string{"-p", req.Prompt, "--output-format", "stream-json", "--verbose"}
	if req.Model != "" {
		args = append(args, "--model", req.Model)
	}
	var res Result
	var textBuf strings.Builder
	_, err := execStream(ctx, "claude", args, req.WorkDir, req.Env, func(line string) {
		evs, sid, tokens, cost := parseClaudeLine(line)
		if sid != "" {
			res.SessionID = sid
		}
		if tokens > 0 {
			res.Tokens = tokens
		}
		if cost > 0 {
			res.CostUSD = cost
		}
		for _, ev := range evs {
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

func parseClaudeLine(line string) (events []store.Event, sessionID string, tokens int64, cost float64) {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil, "", 0, 0
	}
	var raw struct {
		Type      string  `json:"type"`
		SessionID string  `json:"session_id"`
		Result    string  `json:"result"`
		CostUSD   float64 `json:"total_cost_usd"`
		Usage     *struct {
			InputTokens  int64 `json:"input_tokens"`
			OutputTokens int64 `json:"output_tokens"`
		} `json:"usage"`
		Message *struct {
			Content []struct {
				Type  string `json:"type"`
				Text  string `json:"text"`
				Name  string `json:"name"`
				Input any    `json:"input"`
			} `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal([]byte(line), &raw); err != nil {
		return []store.Event{{Type: "text", Text: line}}, "", 0, 0
	}
	sessionID = raw.SessionID
	if raw.Usage != nil {
		tokens = raw.Usage.InputTokens + raw.Usage.OutputTokens
	}
	cost = raw.CostUSD
	if raw.Message != nil {
		for _, blk := range raw.Message.Content {
			switch blk.Type {
			case "text":
				if blk.Text != "" {
					events = append(events, store.Event{Type: "text", Text: blk.Text})
				}
			case "tool_use":
				b, _ := json.Marshal(blk.Input)
				events = append(events, store.Event{Type: "tool_call", ToolName: blk.Name, ToolArgs: string(b)})
			}
		}
	}
	if raw.Type == "result" && raw.Result != "" && len(events) == 0 {
		events = append(events, store.Event{Type: "text", Text: raw.Result, Tokens: tokens, CostUSD: cost})
	}
	return events, sessionID, tokens, cost
}
