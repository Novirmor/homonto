//go:build compat

package compat

import (
	"encoding/json"
	"net"
	"strconv"
	"strings"
	"testing"
)

// names lists the "name" of each entry an OpenCode list operation returns.
func (h *harness) names(operation string) []string {
	h.t.Helper()
	out := h.must("opencode", "api", operation, "-H", "x-opencode-directory:"+h.repo)
	var list struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &list); err != nil {
		h.t.Fatalf("%s: %v\n%s", operation, err, out)
	}
	var names []string
	for _, e := range list.Data {
		if n, ok := e["name"].(string); ok {
			names = append(names, n)
		}
	}
	return names
}

func TestOpenCodeLoadsTheProjectionAndRuntime(t *testing.T) {
	h := setup(t, "opencode", statusCall("homonto_status"))
	h.service()

	out := h.must("opencode", "run", "--agent", "homonto", "--model", "anthropic/fake", "--format", "json",
		"COMPAT: report the workflow status")
	req := h.model.lastWithTool("homonto_status")
	if req == nil {
		t.Fatalf("the homonto plugin's tools never reached the model; run output:\n%s\nrequests: %v", out, h.model.seen())
	}
	requireAll(t, "the coordinator's tools", toolNames(req), "homonto_status", "homonto_handoff", "homonto_github_draft")
	body, _ := json.Marshal(req)
	if !strings.Contains(string(body), change) {
		t.Errorf("the workflow context did not reach the model: no %q in the request", change)
	}
	if result := h.model.toolResult(); !strings.Contains(result, change) {
		t.Errorf("homonto_status did not run in the Go runtime: tool result %q\nrun output:\n%s", result, out)
	}

	// The instance lists what it loaded once a session has started there.
	requireAll(t, "OpenCode's skills", h.names("skill.list"), "homonto", "to", "to-plan", "h-review-pr")
	requireAll(t, "OpenCode's commands", h.names("command.list"), "to", "to-bypass", "to-plan", "h-review-pr")
	requireAll(t, "OpenCode's agents", h.names("agent.list"), "homonto", "to-implementer", "to-reviewer", "h-review")
}

// service starts the isolated home's own OpenCode background service on a
// free port, as a user's OpenCode runs: homonto's tools authorize through it.
func (h *harness) service() {
	h.t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		h.t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	h.must("opencode", "service", "set", "port", strconv.Itoa(port))
	h.t.Cleanup(func() { _, _ = h.run("opencode", "service", "stop") })
	// Since 2.5, `opencode run` uses the service only when it is running and
	// otherwise starts a private server, where the tools cannot authorize.
	h.must("opencode", "service", "start")
}

// A worker never gets homonto's runtime tools (S7, ADR 0099).
func TestOpenCodeKeepsTheRuntimeToolsFromWorkers(t *testing.T) {
	h := setup(t, "opencode", func(map[string]any) answer { return answer{text: "ok"} })
	h.service()
	h.must("opencode", "run", "--agent", "to-explorer", "--model", "anthropic/fake", "--format", "json", "COMPAT-WORKER")
	seen := h.model.seen()
	if len(seen) == 0 {
		t.Fatal("the worker never reached the model")
	}
	for _, body := range seen {
		if strings.Contains(body, `"name":"homonto_`) {
			t.Fatalf("a worker was offered a homonto runtime tool: %.400s", body[strings.Index(body, `"name":"homonto_`):])
		}
	}
}
