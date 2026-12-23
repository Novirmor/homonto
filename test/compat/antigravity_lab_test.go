//go:build compat && agylab

package compat

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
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

type observation struct {
	Event, Root, Conversation, AgentID, Role, Tool, Call string
	Target, ResultID                                     string
	Failed                                               bool
}

// A diagnostic hint only. Text containing an ID cannot authorize a worker.
var uuid = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}\b`)

func label(s string) string {
	if s == "" {
		return "-"
	}
	return fmt.Sprintf("%.6x", sha256.Sum256([]byte(s)))
}

func worker(name string) string {
	switch name {
	case "to-explorer", "to-reviewer":
		return name
	case "":
		return "-"
	default:
		return "other"
	}
}

func observe(in antigravity.HookInput) observation {
	o := observation{Root: label(in.RootConversationID), Conversation: label(in.ConversationID), Failed: in.Error != "",
		AgentID: label(in.AgentID), Role: worker(in.AgentType)}
	switch in.Event {
	case "SessionStart", "PreInvocation", "PreToolUse", "PostToolUse", "Stop":
		o.Event = in.Event
	}
	if call := in.ToolCall; call != nil {
		o.Call = label(call.ID)
		switch call.Name {
		case "invoke_subagent":
			if in.Result != nil {
				ids := slices.Compact(uuid.FindAllString(*in.Result, -1))
				if len(ids) == 1 {
					o.ResultID = label(ids[0])
				}
			}
			var args struct {
				TypeName  string
				Subagents json.RawMessage
			}
			if json.Unmarshal(call.Args, &args) == nil {
				o.Target = worker(args.TypeName)
				if args.Subagents != nil {
					o.Target = "batch"
				}
			}
		case "read_file", "send_message", "manage_subagents":
		default:
			o.Tool = "other"
			return o
		}
		o.Tool = call.Name
	}
	return o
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

func checkDispatch(events []observation, reply string) error {
	var root string
	requests := map[string]string{}
	children := map[string]string{}
	readers := map[string]bool{}
	for _, o := range events {
		if o.Root == "-" || o.Conversation == "-" || o.Failed {
			continue
		}
		if root == "" {
			root = o.Root
		}
		if o.Root != root {
			return fmt.Errorf("unexpected second root conversation")
		}
		if o.Root != o.Conversation {
			if o.Event == "PreToolUse" && o.Tool == "read_file" {
				readers[o.Conversation] = true
			}
			continue
		}
		if o.Tool != "invoke_subagent" || o.Call == "-" {
			continue
		}
		switch o.Event {
		case "PreToolUse":
			requests[o.Call] = o.Target
		case "PostToolUse":
			if target := requests[o.Call]; target != "" && o.ResultID != "" {
				children[target] = o.ResultID
			}
		}
	}
	explorer, reviewer := children["to-explorer"], children["to-reviewer"]
	if explorer == reviewer || !readers[explorer] || !readers[reviewer] {
		return fmt.Errorf("cannot correlate both dispatch results with distinct child reads: children=%v readers=%v", children, readers)
	}
	reply = strings.ToLower(reply)
	if !strings.Contains(reply, "amber") || !strings.Contains(reply, "green") {
		return fmt.Errorf("missing fixture colors in final response")
	}
	return nil
}

func TestAntigravityLabEvidence(t *testing.T) {
	const a = "11111111-1111-1111-1111-111111111111"
	const b = "22222222-2222-2222-2222-222222222222"
	dispatch := func(call, target, result string) observation {
		in := antigravity.HookInput{Event: "PreToolUse", RootConversationID: "root", ConversationID: "root",
			ToolCall: &antigravity.ToolCall{ID: call, Name: "invoke_subagent",
				Args: json.RawMessage(`{"TypeName":"` + target + `","Prompt":"private"}`)}}
		if result != "" {
			in.Event, in.Result = "PostToolUse", &result
		}
		return observe(in)
	}
	read := func(id string) observation {
		return observe(antigravity.HookInput{Event: "PreToolUse", RootConversationID: "root", ConversationID: id,
			ToolCall: &antigravity.ToolCall{Name: "read_file"}})
	}
	// Child hooks may precede the parent's result. Never zip by arrival order.
	events := []observation{
		dispatch("one", "to-explorer", ""), dispatch("two", "to-reviewer", ""),
		read(a), dispatch("two", "to-reviewer", b), read(b), dispatch("one", "to-explorer", "private "+a+" "+a),
	}
	const reply = "amber and green"
	if err := checkDispatch(events, reply); err != nil {
		t.Fatal(err)
	}
	trace, err := json.Marshal(events)
	if err != nil || strings.Contains(string(trace), "private") || strings.Contains(string(trace), a) {
		t.Fatal("failed to produce a redacted trace")
	}
	for _, invalid := range []observation{
		dispatch("other", "to-explorer", a),
		dispatch("one", "to-explorer", a+" "+b),
		dispatch("one", "to-explorer", b),
	} {
		events[len(events)-1] = invalid
		if checkDispatch(events, reply) == nil {
			t.Errorf("accepted unrelated, ambiguous or reused child: %+v", invalid)
		}
	}
}
