//go:build compat

// Package compat is the compat lane: homonto with the real OpenCode and Claude
// Code against a scripted fake model (ADR 0098). It runs by hand, in the
// image scripts/compat.sh builds with the latest harnesses, or on a machine
// that has them: go test -tags compat ./test/compat.
package compat

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// change is the active change whose name must reach the model.
const change = "compat-change"

var (
	buildOnce sync.Once
	binDir    string
	buildErr  error
)

// binaries builds homonto, onto and to once for the whole run.
func binaries(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		binDir, buildErr = os.MkdirTemp("", "homonto-compat-bin")
		if buildErr != nil {
			return
		}
		// go test runs in the package directory: the module root is two up.
		root, err := filepath.Abs(filepath.Join("..", ".."))
		if err != nil {
			buildErr = err
			return
		}
		for name, pkg := range map[string]string{"homonto": ".", "onto": "./cmd/onto", "to": "./cmd/to"} {
			cmd := exec.Command("go", "build", "-o", filepath.Join(binDir, name), pkg)
			cmd.Dir = root
			if out, err := cmd.CombinedOutput(); err != nil {
				buildErr = fmt.Errorf("go build %s: %v\n%s", pkg, err, out)
				return
			}
		}
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	return binDir
}

// harness is one OpenCode or Claude Code install, isolated in its own home.
type harness struct {
	t          *testing.T
	repo, home string
	env        []string
	model      *fakeModel
}

// models gives every agent the config installs the fake model on OpenCode.
var agents = []string{"homonto", "to-explorer", "to-implementer", "to-reviewer", "to-skeptic", "h-spike", "h-review"}

// setup applies a config with the to engine and the h workflow for the named
// harness, pointed at the fake model, and opens one change.
func setup(t *testing.T, name string, reply func(map[string]any) answer) *harness {
	t.Helper()
	if _, err := exec.LookPath(name); err != nil {
		t.Fatalf("%s is not installed; run the compat lane in its image (scripts/compat.sh)", name)
	}
	h := &harness{t: t, repo: t.TempDir(), home: t.TempDir(), model: newFakeModel(t, reply)}
	h.env = []string{
		"HOME=" + h.home,
		"PATH=" + binaries(t) + string(os.PathListSeparator) + os.Getenv("PATH"),
		"XDG_CONFIG_HOME=" + filepath.Join(h.home, ".config"),
		"XDG_DATA_HOME=" + filepath.Join(h.home, ".local", "share"),
		"XDG_CACHE_HOME=" + filepath.Join(h.home, ".cache"),
		"XDG_STATE_HOME=" + filepath.Join(h.home, ".local", "state"),
		"ANTHROPIC_BASE_URL=" + h.model.URL,
		"ANTHROPIC_API_KEY=sk-compat-fake",
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
		"DISABLE_AUTOUPDATER=1",
		// Offer MCP tools to the model directly rather than behind tool search.
		"ENABLE_TOOL_SEARCH=false",
		"GIT_AUTHOR_NAME=compat", "GIT_AUTHOR_EMAIL=compat@example.test",
		"GIT_COMMITTER_NAME=compat", "GIT_COMMITTER_EMAIL=compat@example.test",
		"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
	}
	var config strings.Builder
	fmt.Fprintf(&config, "harnesses = [%q]\n\n", name)
	config.WriteString("[engines.to]\nsource = \"builtin:to\"\nscope = \"project\"\n\n")
	config.WriteString("[workflows.h]\nsource = \"builtin:h\"\nscope = \"project\"\n\n")
	if name == "opencode" {
		fmt.Fprintf(&config, "[settings.opencode]\nmodel = \"anthropic/fake\"\n"+
			"provider = { anthropic = { options = { baseURL = %q, apiKey = \"sk-compat-fake\" }, models = { fake = { name = \"fake\" } } } }\n\n", h.model.URL+"/v1")
		for _, a := range agents {
			fmt.Fprintf(&config, "[subagents.%s.opencode]\nmodel = \"anthropic/fake\"\n", a)
		}
	}
	h.write("homonto.toml", config.String())
	h.git("init", "-q", "-b", "main")
	h.must("homonto", "apply", "--yes")
	h.must("to", "new", change)
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "compat baseline")
	return h
}

func (h *harness) write(rel, content string) {
	h.t.Helper()
	path := filepath.Join(h.repo, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) git(args ...string) { h.must("git", args...) }

// run starts name in the repository with the isolated environment.
func (h *harness) run(name string, args ...string) (string, error) {
	h.t.Helper()
	path := name
	if built := filepath.Join(binaries(h.t), name); fileExists(built) {
		path = built // the binaries under test, not an installed homonto
	}
	cmd := exec.Command(path, args...)
	cmd.Dir = h.repo
	cmd.Env = h.env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (h *harness) must(name string, args ...string) string {
	h.t.Helper()
	out, err := h.run(name, args...)
	if err != nil {
		h.t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
	return out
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

// lastWithTool returns the newest request that offered tool.
func (f *fakeModel) lastWithTool(tool string) map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.requests) - 1; i >= 0; i-- {
		if offers(f.requests[i], tool) {
			return f.requests[i]
		}
	}
	return nil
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

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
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
