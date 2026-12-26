package generic

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/agentfm"
)

func TestRunHookEnforcesReadOnlyAndCoordinatorOnlyRuntimeTools(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	agentsDir := filepath.Join(dir, "agents")
	if err := os.MkdirAll(agentsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	workerMD, err := agentfm.Render("no-reviewer", []byte(`---
description: Reviewer
homonto:
  read_only: true
  bash: false
  network: false
  dialogs: false
  spawn: []
---
Body.
`), "generic", &agentfm.RenderContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agentsDir, "no-reviewer.md"), workerMD, 0o644); err != nil {
		t.Fatal(err)
	}

	deps := HookDeps{AgentDirs: []string{agentsDir}, Coordinator: "homonto"}

	var out bytes.Buffer
	in := `{"event":"PreToolUse","agent_type":"no-reviewer","tool_name":"write_file","tool_input":{"path":"a.go"},"cwd":"` + dir + `"}`
	if err := RunHook(strings.NewReader(in), &out, filepath.Join(dir, "homonto.toml"), deps); err != nil {
		t.Fatal(err)
	}
	var reply map[string]string
	if err := json.Unmarshal(out.Bytes(), &reply); err != nil {
		t.Fatalf("decode reply %q: %v", out.String(), err)
	}
	if reply["decision"] != "deny" {
		t.Fatalf("expected deny for read-only write_file, got %+v", reply)
	}

	out.Reset()
	in = `{"event":"PreToolUse","agent_type":"no-reviewer","tool_name":"homonto_status","tool_input":{},"cwd":"` + dir + `"}`
	if err := RunHook(strings.NewReader(in), &out, filepath.Join(dir, "homonto.toml"), deps); err != nil {
		t.Fatal(err)
	}
	reply = nil
	if err := json.Unmarshal(out.Bytes(), &reply); err != nil {
		t.Fatalf("decode reply %q: %v", out.String(), err)
	}
	if reply["decision"] != "deny" {
		t.Fatalf("expected deny for worker calling homonto_status, got %+v", reply)
	}
}
