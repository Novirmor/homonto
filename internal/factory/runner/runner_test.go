package runner

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Novirmor/homonto/internal/factory/store"
)

func TestMockRunnerAndRegistry(t *testing.T) {
	t.Parallel()
	reg := DefaultRegistry()
	rn, err := reg.Resolve("mock")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	var events []store.Event
	res, err := rn.Run(context.Background(), Request{
		WorkDir: dir,
		Prompt:  "add --json",
		DryRun:  true,
	}, func(ev store.Event) {
		events = append(events, ev)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) < 3 || res.Tokens == 0 {
		t.Fatalf("unexpected events=%d res=%+v", len(events), res)
	}
	if _, err := os.Stat(filepath.Join(dir, ".homonto-factory-dryrun.txt")); err != nil {
		t.Fatalf("dry-run marker missing: %v", err)
	}

	if _, err := reg.Resolve("nonexistent"); err == nil {
		t.Fatal("expected unknown runner error")
	}
}

func TestStreamParsers(t *testing.T) {
	t.Parallel()
	cevs, sid, tok, cost := parseClaudeLine(`{"type":"assistant","session_id":"s1","total_cost_usd":0.02,"usage":{"input_tokens":10,"output_tokens":5},"message":{"content":[{"type":"text","text":"hi"},{"type":"tool_use","name":"Bash","input":{"command":"ls"}}]}}`)
	if sid != "s1" || tok != 15 || cost != 0.02 || len(cevs) != 2 || cevs[1].ToolName != "Bash" {
		t.Fatalf("parseClaudeLine = (%+v, %q, %d, %v)", cevs, sid, tok, cost)
	}

	oev, osid, _, _ := parseOpenCodeLine(`{"type":"tool_use","sessionID":"oc1","part":{"type":"tool","tool":"bash","state":{"input":{"cmd":"pwd"}}}}`)
	if osid != "oc1" || oev.Type != "tool_call" || oev.ToolName != "bash" {
		t.Fatalf("parseOpenCodeLine = (%+v, %q)", oev, osid)
	}
}
