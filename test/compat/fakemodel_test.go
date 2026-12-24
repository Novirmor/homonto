//go:build compat

package compat

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fakeModel serves Anthropic's Messages API from a script, so both harnesses
// run without an account. It records every request for the assertions.
type fakeModel struct {
	*httptest.Server
	mu       sync.Mutex
	requests []map[string]any
	paths    []string
	// reply picks the answer to one request: text, or a tool call.
	reply func(req map[string]any) answer
}

type answer struct {
	text  string
	tool  string
	input map[string]any
}

func newFakeModel(t *testing.T, reply func(map[string]any) answer) *fakeModel {
	t.Helper()
	f := &fakeModel{reply: reply}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeModel) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.paths = append(f.paths, r.Method+" "+r.URL.Path)
	f.mu.Unlock()
	switch {
	case strings.HasSuffix(r.URL.Path, "/messages/count_tokens"):
		_ = json.NewEncoder(w).Encode(map[string]int{"input_tokens": 10})
		return
	case !strings.HasSuffix(r.URL.Path, "/messages"):
		http.NotFound(w, r)
		return
	}
	var req map[string]any
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	f.mu.Lock()
	f.requests = append(f.requests, req)
	requestID := len(f.requests)
	f.mu.Unlock()
	a := f.reply(req)
	model, _ := req["model"].(string)
	block := map[string]any{"type": "text", "text": a.text}
	stop := "end_turn"
	if a.tool != "" {
		block = map[string]any{"type": "tool_use", "id": fmt.Sprintf("toolu_%d", requestID), "name": a.tool, "input": a.input}
		stop = "tool_use"
	}
	if stream, _ := req["stream"].(bool); !stream {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "msg_fake", "type": "message", "role": "assistant", "model": model,
			"content": []any{block}, "stop_reason": stop, "stop_sequence": nil,
			"usage": map[string]int{"input_tokens": 10, "output_tokens": 10},
		})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	event := func(name string, data any) {
		b, _ := json.Marshal(data)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, b)
	}
	event("message_start", map[string]any{"type": "message_start", "message": map[string]any{
		"id": "msg_fake", "type": "message", "role": "assistant", "model": model, "content": []any{},
		"stop_reason": nil, "stop_sequence": nil, "usage": map[string]int{"input_tokens": 10, "output_tokens": 1},
	}})
	if a.tool != "" {
		start := map[string]any{"type": "tool_use", "id": block["id"], "name": a.tool, "input": map[string]any{}}
		event("content_block_start", map[string]any{"type": "content_block_start", "index": 0, "content_block": start})
		args, _ := json.Marshal(a.input)
		event("content_block_delta", map[string]any{
			"type": "content_block_delta", "index": 0,
			"delta": map[string]any{"type": "input_json_delta", "partial_json": string(args)},
		})
	} else {
		event("content_block_start", map[string]any{"type": "content_block_start", "index": 0, "content_block": map[string]any{"type": "text", "text": ""}})
		event("content_block_delta", map[string]any{
			"type": "content_block_delta", "index": 0,
			"delta": map[string]any{"type": "text_delta", "text": a.text},
		})
	}
	event("content_block_stop", map[string]any{"type": "content_block_stop", "index": 0})
	event("message_delta", map[string]any{
		"type": "message_delta", "delta": map[string]any{"stop_reason": stop, "stop_sequence": nil},
		"usage": map[string]int{"output_tokens": 10},
	})
	event("message_stop", map[string]any{"type": "message_stop"})
}

// seen returns every request body so far, as text.
func (f *fakeModel) seen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, r := range f.requests {
		b, _ := json.Marshal(r)
		out = append(out, string(b))
	}
	return out
}
