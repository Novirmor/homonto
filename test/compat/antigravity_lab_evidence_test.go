//go:build compat

package compat

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/integrations/antigravity"
)

// The lab's trace (antigravity_lab_test.go) is live and tagged agylab. The
// functions that read it run offline, here, in the compat lane and in PR
// static checks.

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
	o := observation{
		Root: label(in.RootConversationID), Conversation: label(in.ConversationID), Failed: in.Error != "",
		AgentID: label(in.AgentID), Role: worker(in.AgentType),
	}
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
	t.Parallel()
	const a = "11111111-1111-1111-1111-111111111111"
	const b = "22222222-2222-2222-2222-222222222222"
	dispatch := func(call, target, result string) observation {
		in := antigravity.HookInput{
			Event: "PreToolUse", RootConversationID: "root", ConversationID: "root",
			ToolCall: &antigravity.ToolCall{
				ID: call, Name: "invoke_subagent",
				Args: json.RawMessage(`{"TypeName":"` + target + `","Prompt":"private"}`),
			},
		}
		if result != "" {
			in.Event, in.Result = "PostToolUse", &result
		}
		return observe(in)
	}
	read := func(id string) observation {
		return observe(antigravity.HookInput{
			Event: "PreToolUse", RootConversationID: "root", ConversationID: id,
			ToolCall: &antigravity.ToolCall{Name: "read_file"},
		})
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
