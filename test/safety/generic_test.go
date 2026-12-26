package safety

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/agentfm"
	"github.com/Novirmor/homonto/internal/hostruntime"
	"github.com/Novirmor/homonto/internal/integrations/generic"
)

func setupGenericSafetyAgents(t *testing.T) (root, agentsDir string) {
	t.Helper()
	root = t.TempDir()
	agentsDir = filepath.Join(root, ".agents", "agents")
	if err := os.MkdirAll(agentsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx := &agentfm.RenderContext{
		ExternalDirectoriesByAgent: map[string][]string{"no-implementer": {}},
	}

	workerSrc := `---
description: Read-only reviewer
homonto:
  read_only: true
  bash: false
  network: false
  dialogs: false
  spawn: []
---
Body.
`
	workerMD, err := agentfm.Render("no-reviewer", []byte(workerSrc), "generic", ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agentsDir, "no-reviewer.md"), workerMD, 0o644); err != nil {
		t.Fatal(err)
	}

	coordSrc := `---
description: Coordinator
homonto:
  bash_default: allow
  dialogs: true
  spawn:
    - no-reviewer
---
Body.
`
	coordMD, err := agentfm.Render("homonto", []byte(coordSrc), "generic", ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agentsDir, "homonto.md"), coordMD, 0o644); err != nil {
		t.Fatal(err)
	}

	implSrc := `---
description: Implementer
homonto:
  bash_allow:
    - "go test *"
  bash_deny:
    - "git push*"
---
Body.
`
	implMD, err := agentfm.Render("no-implementer", []byte(implSrc), "generic", ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agentsDir, "no-implementer.md"), implMD, 0o644); err != nil {
		t.Fatal(err)
	}
	return root, agentsDir
}

func runGenericHookDecision(t *testing.T, root, agentsDir, agent, tool, argsJSON string) string {
	t.Helper()
	var out bytes.Buffer
	in := `{"event":"PreToolUse","agent_type":` + quoteJSON(agent) + `,"tool_name":` + quoteJSON(tool) + `,"tool_input":` + argsJSON + `,"cwd":` + quoteJSON(root) + `}`
	err := generic.RunHook(strings.NewReader(in), &out, filepath.Join(root, "homonto.toml"), generic.HookDeps{
		AgentDirs:   []string{agentsDir},
		Coordinator: "homonto",
		Relay: func(string, hostruntime.HookEvent) (hostruntime.HookReply, error) {
			return hostruntime.HookReply{CallToken: "token"}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Len() == 0 {
		return "allow"
	}
	var reply struct{ Decision string }
	if err := json.Unmarshal(out.Bytes(), &reply); err != nil {
		t.Fatalf("decode hook reply %q: %v", out.String(), err)
	}
	return reply.Decision
}

func quoteJSON(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestS7_GenericWorkerRuntimeToolsDenied(t *testing.T) {
	t.Parallel()
	root, agentsDir := setupGenericSafetyAgents(t)
	if got := runGenericHookDecision(t, root, agentsDir, "no-reviewer", "homonto_status", `{}`); got != "deny" {
		t.Fatalf("worker homonto_status = %q, want deny", got)
	}
	if got := runGenericHookDecision(t, root, agentsDir, "homonto", "homonto_status", `{}`); got != "allow" {
		t.Fatalf("coordinator homonto_status = %q, want allow", got)
	}
}

func TestS8_GenericReadOnlyAndCapabilities(t *testing.T) {
	t.Parallel()
	root, agentsDir := setupGenericSafetyAgents(t)
	for _, tc := range []struct {
		tool, args string
	}{
		{"write_file", `{"path":"a.go"}`},
		{"bash", `{"command":"ls"}`},
		{"websearch", `{"query":"homonto"}`},
		{"question", `{"question":"ok?"}`},
	} {
		if got := runGenericHookDecision(t, root, agentsDir, "no-reviewer", tc.tool, tc.args); got != "deny" {
			t.Errorf("read-only %s = %q, want deny", tc.tool, got)
		}
	}
}

func TestS9_GenericBashRules(t *testing.T) {
	t.Parallel()
	root, agentsDir := setupGenericSafetyAgents(t)
	if got := runGenericHookDecision(t, root, agentsDir, "no-implementer", "bash", `{"command":"go test ./..."}`); got != "allow" {
		t.Fatalf("allowed bash = %q, want allow", got)
	}
	if got := runGenericHookDecision(t, root, agentsDir, "no-implementer", "bash", `{"command":"git push origin main"}`); got != "deny" {
		t.Fatalf("denied bash = %q, want deny", got)
	}
}

func TestS10_GenericDirectoryScope(t *testing.T) {
	t.Parallel()
	root, agentsDir := setupGenericSafetyAgents(t)
	outside := filepath.Join(filepath.Dir(root), "secret.txt")
	if got := runGenericHookDecision(t, root, agentsDir, "no-implementer", "write_file", `{"path":`+quoteJSON(outside)+`}`); got != "deny" {
		t.Fatalf("outside write = %q, want deny", got)
	}
}

func TestS11_GenericSpawnAllowlist(t *testing.T) {
	t.Parallel()
	root, agentsDir := setupGenericSafetyAgents(t)
	if got := runGenericHookDecision(t, root, agentsDir, "homonto", "task", `{"agent":"no-reviewer"}`); got != "allow" {
		t.Fatalf("allowed spawn = %q, want allow", got)
	}
	if got := runGenericHookDecision(t, root, agentsDir, "homonto", "task", `{"agent":"evil"}`); got != "deny" {
		t.Fatalf("unlisted spawn = %q, want deny", got)
	}
}
