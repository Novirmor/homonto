//go:build compat

// Package compat is the compat lane: homonto with the real OpenCode and Claude
// Code against a scripted fake model (ADR 0098). It runs by hand, in the
// image scripts/compat.sh builds with the latest harnesses, or on a machine
// that has them: go test -tags compat ./test/compat.
package compat

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/test/harness"
)

// change is the active change whose name must reach the model.
const change = "compat-change"

// lane is a harness run against the fake model.
type lane struct {
	*harness.Home
	model *fakeModel
}

// agents need a model on OpenCode; the config gives each the fake one.
var agents = []string{"homonto", "to-explorer", "to-implementer", "to-reviewer", "to-skeptic", "h-analyst", "h-review", "expert-database", "expert-database-reviewer"}

// setup applies a config with to, h and the database expert for the named
// harness, pointed at the fake model, and opens one change.
func setup(t *testing.T, name string, reply func(map[string]any) answer) *lane {
	t.Helper()
	model := newFakeModel(t, reply)
	h := &lane{Home: harness.New(t, name,
		"ANTHROPIC_BASE_URL="+model.URL,
		"ANTHROPIC_API_KEY=sk-compat-fake",
		// Offer MCP tools to the model directly rather than behind tool search.
		"ENABLE_TOOL_SEARCH=false",
	), model: model}
	applyFixture(h, name)
	return h
}

func applyFixture(h *lane, name string) {
	var config strings.Builder
	fmt.Fprintf(&config, "harnesses = [%q]\n\n", name)
	config.WriteString("[engines.to]\nsource = \"builtin:to\"\nscope = \"project\"\n\n")
	config.WriteString("[workflows.h]\nsource = \"builtin:h\"\nscope = \"project\"\n\n")
	config.WriteString("[experts.database]\nsource = \"builtin:database\"\nscope = \"project\"\n\n")
	if name == "opencode" {
		fmt.Fprintf(&config, "[settings.opencode]\nmodel = \"anthropic/fake\"\n"+
			"providers = { anthropic = { settings = { baseURL = %q, apiKey = \"sk-compat-fake\" }, models = { fake = { name = \"fake\" } } } }\n\n", h.model.URL+"/v1")
		for _, a := range agents {
			fmt.Fprintf(&config, "[subagents.%s.opencode]\nmodel = \"anthropic/fake\"\n", a)
		}
	}
	h.Apply(config.String())
	h.Must("to", "new", change)
	h.Commit("compat baseline")
}

// statusCall scripts the model: call tool once, then answer DONE.
func statusCall(tool string) func(map[string]any) answer {
	return func(req map[string]any) answer {
		if hasToolResult(req) {
			return answer{text: "DONE"}
		}
		if offers(req, tool) {
			return answer{tool: tool, input: map[string]any{}}
		}
		return answer{text: "ok"}
	}
}

func offers(req map[string]any, tool string) bool {
	tools, _ := req["tools"].([]any)
	for _, raw := range tools {
		if t, ok := raw.(map[string]any); ok && t["name"] == tool {
			return true
		}
	}
	return false
}

func hasToolResult(req map[string]any) bool {
	b, _ := json.Marshal(req["messages"])
	return strings.Contains(string(b), `"tool_result"`)
}

// toolNames lists the tools a request offered.
func toolNames(req map[string]any) []string {
	var names []string
	tools, _ := req["tools"].([]any)
	for _, raw := range tools {
		if t, ok := raw.(map[string]any); ok {
			names = append(names, fmt.Sprint(t["name"]))
		}
	}
	return names
}

// initialWithTool inspects the first turn only. Later requests carry the
// status result, which includes the change name even if injection failed.
func (f *fakeModel) initialWithTool(tool string) map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, req := range f.requests {
		if offers(req, tool) && !hasToolResult(req) {
			return req
		}
	}
	return nil
}

func TestStatusResultCannotStandInForInjectedContext(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"homonto_status", "mcp__homonto__homonto_status"} {
		tools := []any{map[string]any{"name": name}}
		first := map[string]any{"tools": tools, "messages": []any{}}
		second := map[string]any{"tools": tools, "messages": []any{map[string]any{
			"content": []any{map[string]any{"type": "tool_result", "content": change}},
		}}}
		f := &fakeModel{requests: []map[string]any{first, second}}
		request := f.initialWithTool(name)
		body, _ := json.Marshal(request)
		if request == nil || strings.Contains(string(body), change) || !strings.Contains(f.toolResult(), change) {
			t.Fatalf("%s: context and result not separated: %s", name, body)
		}
	}
}

// toolResult returns the text of every tool result the requests carried.
func (f *fakeModel) toolResult() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var b strings.Builder
	for _, req := range f.requests {
		messages, _ := req["messages"].([]any)
		for _, m := range messages {
			content, _ := m.(map[string]any)["content"].([]any)
			for _, raw := range content {
				if block, ok := raw.(map[string]any); ok && block["type"] == "tool_result" {
					out, _ := json.Marshal(block["content"])
					b.Write(out)
				}
			}
		}
	}
	return b.String()
}

func requireAll(t *testing.T, what string, have []string, want ...string) {
	t.Helper()
	set := map[string]bool{}
	for _, h := range have {
		set[h] = true
	}
	for _, w := range want {
		if !set[w] {
			t.Errorf("%s lacks %q; have %v", what, w, have)
		}
	}
}

// TestHarnessVersions records which harness versions this run checked.
func TestHarnessVersions(t *testing.T) {
	for _, name := range []string{"opencode", "claude"} {
		out, err := exec.Command(name, "--version").CombinedOutput()
		if err != nil {
			t.Fatalf("%s --version: %v\n%s", name, err, out)
		}
		t.Logf("%s %s", name, strings.TrimSpace(string(out)))
	}
}
