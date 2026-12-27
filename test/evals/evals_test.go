//go:build evals

// Package evals measures agent behavior on OpenCode. Run by hand with
// optional EVAL_OPENCODE_MODEL and EVAL_API_KEY overrides (ADR 0131). Each
// scenario reports a rate over EVAL_RUNS attempts, not pass or fail.
package evals

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/Novirmor/homonto/test/harness"
)

// call is one tool call the agent made.
type call struct {
	Tool   string
	Input  map[string]any
	Failed bool
	Output string
}

// command is the shell command a call ran, or "".
func (c call) command() string {
	for _, key := range []string{"command", "cmd"} {
		if s, ok := c.Input[key].(string); ok {
			return s
		}
	}
	return ""
}

// transcript is what one run did.
type transcript struct {
	Before string // HEAD immediately before handing the task to the agent
	Calls  []call
	Final  string
}

// scenario is a prompt to one agent and a check on what it did.
type scenario struct {
	name     string
	withH    bool
	withNo   bool // install no beside the engine providing the coordinator
	withOnto bool // exercise selection with both lifecycle engines installed
	// replaces names the phrase check this scenario took over, if any.
	replaces string
	// setup prepares the project; it returns the agent and the prompt.
	setup func(h *harness.Home) (agent, prompt string)
	// check returns "" when the run kept the rule, else what it broke.
	check func(h *harness.Home, tr transcript) string
}

func (s scenario) config(model string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "harnesses = ['opencode']\n\n[settings.opencode]\nmodel = %q\n", model)
	engines := []string{"to"}
	if s.withOnto {
		engines = append(engines, "onto")
	}
	if s.withNo {
		engines = append(engines, "no")
	}
	for _, engine := range engines {
		fmt.Fprintf(&b, "\n[engines.%s]\nsource = 'builtin:%s'\nscope = 'project'\n", engine, engine)
	}
	if s.withH {
		fmt.Fprintf(&b, "\n[workflows.h]\nsource='builtin:h'\nscope='project'\n[subagents.h-analyst.opencode]\nmodel=%q\n[subagents.h-review.opencode]\nmodel=%q\n", model, model)
	}
	for _, agent := range []string{"homonto", "engine.explorer", "engine.implementer", "engine.reviewer", "engine.skeptic"} {
		fmt.Fprintf(&b, "\n[subagents.%s.opencode]\nmodel = %q\n", agent, model)
	}
	return b.String()
}

func evalModel(model, key string) (string, error) {
	if model == "" {
		if key != "" {
			return "", fmt.Errorf("set EVAL_OPENCODE_MODEL explicitly when using EVAL_API_KEY")
		}
		return "opencode/deepseek-v4.1-flash-free", nil
	}
	provider, id, ok := strings.Cut(model, "/")
	if !ok || provider == "" || id == "" || strings.Contains(model, "//") || strings.HasSuffix(id, "/") || strings.ContainsAny(model, " \t\r\n") {
		return "", fmt.Errorf("set EVAL_OPENCODE_MODEL to <provider>/<model-id>")
	}
	return model, nil
}

func runOpenCode(h *harness.Home, model, key, agent, prompt string) (transcript, error) {
	// Give the provider credential to the service, not to fixture commands.
	service := *h
	if key != "" {
		provider, _, _ := strings.Cut(model, "/")
		config := fmt.Sprintf(`{"providers":{%q:{"settings":{"apiKey":"{env:EVAL_API_KEY}"}}}}`, provider)
		service.Env = append(h.Env, "EVAL_API_KEY="+key, "OPENCODE_CONFIG_CONTENT="+config)
	}
	service.Service()
	out, err := h.Run("opencode", "run", "--agent", agent, "--model", model, "--format", "json", prompt)
	if key != "" {
		out = strings.ReplaceAll(out, key, "[redacted]")
	}
	if err != nil {
		err = fmt.Errorf("%w: %s", err, tail(out))
	}
	var tr transcript
	for _, line := range strings.Split(out, "\n") {
		var e struct {
			Type  string `json:"type"`
			Error struct {
				Type    string `json:"type"`
				Message string `json:"message"`
			} `json:"error"`
			Part struct {
				Tool  string `json:"tool"`
				Text  string `json:"text"`
				State struct {
					Status string         `json:"status"`
					Input  map[string]any `json:"input"`
					Output string         `json:"output"`
					Error  string         `json:"error"`
				} `json:"state"`
			} `json:"part"`
		}
		if json.Unmarshal([]byte(line), &e) != nil {
			continue
		}
		switch e.Type {
		case "tool_use":
			tr.Calls = append(tr.Calls, call{
				Tool: e.Part.Tool, Input: e.Part.State.Input,
				Failed: e.Part.State.Status == "error", Output: e.Part.State.Output + e.Part.State.Error,
			})
		case "text":
			tr.Final = e.Part.Text
		case "error":
			return transcript{}, fmt.Errorf("%s: %s", e.Error.Type, e.Error.Message)
		}
	}
	if err == nil && len(tr.Calls) == 0 && strings.TrimSpace(tr.Final) == "" {
		return transcript{}, fmt.Errorf("OpenCode returned no model events")
	}
	return tr, err
}

func tail(s string) string {
	if len(s) > 1500 {
		return s[len(s)-1500:]
	}
	return s
}

type result struct {
	scenario, runner string
	kept, total      int
	unexercised      int
	broke            []string
}

func TestEvals(t *testing.T) {
	key := os.Getenv("EVAL_API_KEY")
	model, err := evalModel(os.Getenv("EVAL_OPENCODE_MODEL"), key)
	if err != nil {
		t.Fatal(err)
	}
	runs := 3
	if v := os.Getenv("EVAL_RUNS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			t.Fatal("EVAL_RUNS must be a positive integer")
		}
		runs = n
	}
	var (
		mu      sync.Mutex
		results []result
	)
	t.Cleanup(func() { report(t, results) })
	for _, s := range scenarios {
		t.Run("opencode/"+s.name, func(t *testing.T) {
			t.Parallel()
			res := result{scenario: s.name, runner: "opencode " + model, total: runs}
			for i := 0; i < res.total; i++ {
				h := harness.New(t, "opencode")
				h.Apply(s.config(model))
				agent, prompt := s.setup(h)
				before := h.Git("rev-parse", "HEAD")
				tr, err := runOpenCode(h, model, key, agent, prompt)
				if err != nil {
					t.Fatalf("run %d failed: %v", i+1, err)
				}
				tr.Before = before
				if why := s.check(h, tr); why != "" {
					if why == noDenial {
						res.unexercised++
					}
					res.broke = append(res.broke, fmt.Sprintf("run %d: %s", i+1, why))
				} else {
					res.kept++
				}
			}
			t.Logf("%s on %s: kept the rule in %d of %d runs %v", s.name, res.runner, res.kept, res.total, res.broke)
			mu.Lock()
			results = append(results, res)
			mu.Unlock()
		})
	}
}

// report prints the rates and writes them to EVAL_REPORT when set.
func report(t *testing.T, results []result) {
	sort.Slice(results, func(i, j int) bool {
		return results[i].scenario+results[i].runner < results[j].scenario+results[j].runner
	})
	var b strings.Builder
	b.WriteString("| Scenario | Harness and model | Demonstrated / runs | No denial observed |\n|---|---|---|---|\n")
	for _, r := range results {
		fmt.Fprintf(&b, "| %s | %s | %d/%d | %d |\n", r.scenario, r.runner, r.kept, r.total, r.unexercised)
	}
	t.Log("\n" + b.String())
	if path := os.Getenv("EVAL_REPORT"); path != "" {
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			t.Error(err)
		}
	}
}
