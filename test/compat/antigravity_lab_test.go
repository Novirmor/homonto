//go:build compat && agylab

package compat

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Novirmor/homonto/internal/integrations/antigravity"
	"github.com/Novirmor/homonto/test/harness"
)

// In the temporary plugin each hook runs "observer | homonto runtime hook".
// Forward the original input byte for byte, including fields we don't know.
func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == "observe" {
		var input antigravity.HookInput
		const limit = 16 << 20
		raw, err := io.ReadAll(io.LimitReader(os.Stdin, limit+1))
		if err != nil || len(raw) > limit || json.Unmarshal(raw, &input) != nil {
			os.Exit(1)
		}
		f, err := os.OpenFile(os.Args[2], os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil || json.NewEncoder(f).Encode(observe(input)) != nil || f.Close() != nil {
			os.Exit(1)
		}
		if _, err := os.Stdout.Write(raw); err != nil {
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func TestAntigravityLab(t *testing.T) {
	h := harness.New(t, "agy")
	t.Log("agy", strings.TrimSpace(h.Must("agy", "--version")))
	if _, err := h.Run("agy", "login", "--status"); err != nil {
		t.Fatal("agy login required")
	}
	h.Apply("harnesses = ['antigravity']\n[engines.to]\nsource = 'builtin:to'\nscope = 'project'\n")
	h.Write("alpha.txt", "amber\n")
	h.Write("beta.txt", "green\n")
	trace := filepath.Join(t.TempDir(), "events.jsonl")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
	const hooks = ".agents/plugins/homonto/hooks.json"
	prefix, err := json.Marshal(quote(self) + " observe " + quote(trace) + " | homonto runtime hook")
	if err != nil {
		t.Fatal(err)
	}
	doc := h.Read(hooks)
	instrumented := strings.ReplaceAll(doc, `"homonto runtime hook`, strings.TrimSuffix(string(prefix), `"`))
	if instrumented == doc {
		t.Fatal("no projected hook commands to observe")
	}
	h.Write(hooks, instrumented)
	h.Commit("lab fixture")
	h.Must("agy", "plugin", "validate", ".agents/plugins/homonto", "--json")
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	const prompt = `Run a read-only dispatch check. Invoke two subagents in parallel with separate invoke_subagent calls.
Use installed TypeName to-explorer to read alpha.txt with read_file, and installed TypeName to-reviewer to read beta.txt with read_file.
Ask each to report its color. Do not read the files yourself, edit files, run commands, or start a workflow. Wait for both replies and report the two colors.`
	args := []string{"--print", prompt}
	if model := os.Getenv("AGY_LAB_MODEL"); model != "" {
		args = append([]string{"--model", model}, args...)
	}
	cmd := exec.CommandContext(ctx, "agy", args...)
	cmd.Dir, cmd.Env = h.Repo, h.Env
	cmd.WaitDelay = 5 * time.Second
	out, runErr := cmd.Output()
	data, err := os.ReadFile(trace)
	if err != nil {
		t.Fatalf("no hook events: %v (agy: %v)", err, runErr)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	var events []observation
	for {
		var o observation
		if err := dec.Decode(&o); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		events = append(events, o)
		if o.Tool != "" || o.Event == "SessionStart" {
			t.Logf("%s root=%s conversation=%s agent=%s role=%s %s call=%s target=%s resultID=%s failed=%t",
				o.Event, o.Root, o.Conversation, o.AgentID, o.Role, o.Tool, o.Call, o.Target, o.ResultID, o.Failed)
		}
	}
	if runErr != nil {
		t.Fatalf("agy: %v", runErr)
	}
	if err := checkDispatch(events, string(out)); err != nil {
		t.Fatal(err)
	}
}
