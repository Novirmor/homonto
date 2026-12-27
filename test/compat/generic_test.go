//go:build compat

package compat

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Novirmor/homonto/test/harness"
)

func genericFixture(t *testing.T, preset string) *harness.Home {
	t.Helper()
	h := harness.New(t, "", "ANTHROPIC_API_KEY=sk-compat-fake", "ANTHROPIC_BASE_URL=http://127.0.0.1:1", "NO_COLOR=1")
	h.Apply(fmt.Sprintf(`harnesses = ["generic"]
[settings.generic]
preset = %q
[engines.to]
source = "builtin:to"
scope = "project"
[commands.grill]
source = "builtin:grill"
scope = "project"
`, preset))
	return h
}

// Drive the generated hook as a role-aware extension would, even when no
// third-party CLI is installed.
func TestGenericRelaysStatus(t *testing.T) {
	for _, preset := range []string{"kilo", "pi", "crush"} {
		t.Run(preset, func(t *testing.T) {
			t.Parallel()
			h := genericFixture(t, preset)
			h.Must("to", "new", change)
			file, key := "."+preset+"/mcp.json", "mcpServers"
			if preset == "crush" {
				file, key = "crush.json", "mcp"
			}
			var doc map[string]map[string]struct {
				Command string
				Args    []string
			}
			if err := json.Unmarshal([]byte(h.Read(file)), &doc); err != nil {
				t.Fatal(err)
			}
			mcp := doc[key]["homonto"]
			send := startStatusServer(t, h, mcp.Command, mcp.Args)
			var hooks map[string]struct {
				PreToolUse []struct{ Hooks []struct{ Command string } }
			}
			if err := json.Unmarshal([]byte(h.Read("."+preset+"/hooks.json")), &hooks); err != nil {
				t.Fatal(err)
			}
			hook := exec.CommandContext(t.Context(), "sh", "-c", hooks["homonto-policy"].PreToolUse[0].Hooks[0].Command)
			hook.Dir, hook.Env = h.Repo, h.Env
			hook.Stdin = strings.NewReader(`{"event":"PreToolUse","session_id":"root","agent_type":"homonto","tool_use_id":"1","tool_name":"mcp__homonto__homonto_status","tool_input":{}}`)
			out, err := hook.CombinedOutput()
			if err != nil {
				t.Fatalf("hook: %v: %s", err, out)
			}
			var reply struct {
				Decision  string
				Overwrite map[string]any
			}
			if err := json.Unmarshal(out, &reply); err != nil || reply.Decision != "allow" {
				t.Fatalf("hook: %v: %s", err, out)
			}
			if got := send(2, "tools/call", map[string]any{"name": "homonto_status", "arguments": reply.Overwrite}); !strings.Contains(got, change) {
				t.Fatalf("status: %s", got)
			}
		})
	}
}

// Discovery probes never send a prompt or request a model completion.
func TestGenericHostDiscovery(t *testing.T) {
	for _, host := range []string{"kilo", "pi", "crush"} {
		t.Run(host, func(t *testing.T) {
			t.Parallel()
			if _, err := exec.LookPath(host); err != nil {
				t.Skip(host + " not on PATH")
			}
			h := genericFixture(t, host)
			switch host {
			case "kilo":
				var cfg struct{ Agent, Command, MCP map[string]json.RawMessage }
				if err := json.Unmarshal([]byte(h.Must(host, "debug", "config")), &cfg); err != nil {
					t.Fatal(err)
				}
				if cfg.Agent["to-reviewer"] == nil || cfg.Command["grill"] == nil || cfg.MCP["homonto"] == nil {
					t.Error("Kilo did not discover agent, command and MCP")
				}
				var skills []struct{ Name string }
				if err := json.Unmarshal([]byte(h.Must(host, "debug", "skill")), &skills); err != nil {
					t.Fatal(err)
				}
				requireAll(t, "Kilo skills", commandNames(skills), "to-plan")
			case "pi":
				send, read := commandPipe(t, h, host, "--approve", "--mode", "rpc", "--offline", "--no-session", "--no-extensions")
				send(map[string]string{"id": "probe", "type": "get_commands"})
				var resp struct {
					ID   string
					Data struct{ Commands []struct{ Name string } }
				}
				for resp.ID != "probe" {
					read(&resp)
				}
				requireAll(t, "Pi commands", commandNames(resp.Data.Commands), "grill", "skill:to-plan")
			case "crush":
				send, read := commandPipe(t, h, host, "acp")
				send(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": 1, "clientCapabilities": map[string]any{}}})
				var init struct{ Result json.RawMessage }
				read(&init)
				if init.Result == nil {
					t.Fatal("ACP initialization failed")
				}
				send(map[string]any{"jsonrpc": "2.0", "id": 2, "method": "session/new", "params": map[string]any{"cwd": h.Repo, "mcpServers": []any{}}})
				for {
					var msg struct {
						Error  json.RawMessage
						Params struct {
							Update struct{ AvailableCommands []struct{ Name string } }
						}
					}
					read(&msg)
					if msg.Error != nil {
						t.Fatalf("ACP: %s", msg.Error)
					}
					if commands := msg.Params.Update.AvailableCommands; commands != nil {
						requireAll(t, "Crush commands", commandNames(commands), "project:grill", "project:to-bypass")
						break
					}
				}
			}
		})
	}
}

func commandNames(entries []struct{ Name string }) []string {
	var names []string
	for _, e := range entries {
		names = append(names, e.Name)
	}
	return names
}

func startStatusServer(t *testing.T, h *harness.Home, command string, args []string) func(int, string, any) string {
	t.Helper()
	write, read := commandPipe(t, h, filepath.Join(harness.Binaries(t), command), args...)
	send := func(id int, method string, params any) string {
		t.Helper()
		write(map[string]any{"id": id, "jsonrpc": "2.0", "method": method, "params": params})
		var reply json.RawMessage
		read(&reply)
		return string(reply)
	}
	if got := send(1, "tools/list", map[string]any{}); !strings.Contains(got, "homonto_status") {
		t.Fatal(got)
	}
	return send
}

func commandPipe(t *testing.T, h *harness.Home, name string, args ...string) (send, read func(any)) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir, cmd.Env = h.Repo, h.Env
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = in.Close(); cancel(); _ = cmd.Wait() })
	enc, dec := json.NewEncoder(in), json.NewDecoder(out)
	return func(v any) {
			t.Helper()
			if err := enc.Encode(v); err != nil {
				t.Fatal(err)
			}
		}, func(v any) {
			t.Helper()
			if err := dec.Decode(v); err != nil {
				t.Fatalf("%s: %v (%v)", name, err, ctx.Err())
			}
		}
}
