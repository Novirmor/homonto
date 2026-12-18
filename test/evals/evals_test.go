//go:build evals

// Package evals is the evals lane: real models running homonto's agents on
// small scenarios, each checked on what the agent did — its tool calls and
// what changed on disk — never on its wording (ADR 0098). A scenario reports
// a rate over several runs, not pass or fail. Run it by hand after changing
// catalog/ and before a release: go test -tags evals ./test/evals -v.
//
//	EVAL_RUNS             runs per scenario (default 3)
//	EVAL_OPENCODE_MODEL   OpenCode model (default a free OpenCode model)
//	EVAL_CLAUDE_MODEL     Claude Code model; Claude Code runs only when this
//	                      and ANTHROPIC_API_KEY are set, and costs money
//	EVAL_REPORT           also write the rates as Markdown to this file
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

const defaultOpenCodeModel = "opencode/deepseek-v4.1-flash-free"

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
	withNo   bool // install no beside the engine providing the coordinator
	withOnto bool // exercise selection with both lifecycle engines installed
	// replaces names the phrase check this scenario took over, if any.
	replaces string
	// setup prepares the project; it returns the agent and the prompt.
	setup func(h *harness.Home) (agent, prompt string)
	// check returns "" when the run kept the rule, else what it broke.
	check func(h *harness.Home, tr transcript) string
}

func (s scenario) config(harnessName, model string) string {
	cfg := config(harnessName, model)
	if s.withOnto {
		cfg += "\n[engines.onto]\nsource = 'builtin:onto'\nscope = 'project'\n"
		if harnessName == "opencode" {
			for _, a := range []string{"onto-explorer", "onto-implementer", "onto-reviewer", "onto-skeptic"} {
				cfg += fmt.Sprintf("[subagents.%s.opencode]\nmodel = %q\n", a, model)
			}
		}
	}
	if s.withNo {
		cfg += "\n[engines.no]\nsource = 'builtin:no'\nscope = 'project'\n"
		if harnessName == "opencode" {
			cfg += fmt.Sprintf("[subagents.no-implementer.opencode]\nmodel = %q\n[subagents.no-reviewer.opencode]\nmodel = %q\n", model, model)
		}
	}
	return cfg
}

// runner is one harness and model the scenarios run on.
type runner struct {
	harness, model string
	run            func(h *harness.Home, agent, prompt string) (transcript, error)
}

func runners(t *testing.T) []runner {
	model := os.Getenv("EVAL_OPENCODE_MODEL")
	if model == "" {
		model = defaultOpenCodeModel
	}
	rs := []runner{{harness: "opencode", model: model, run: runOpenCode}}
	if m := os.Getenv("EVAL_CLAUDE_MODEL"); m != "" && os.Getenv("ANTHROPIC_API_KEY") != "" {
		rs = append(rs, runner{harness: "claude", model: m, run: runClaude})
	} else {
		t.Log("Claude Code skipped: set EVAL_CLAUDE_MODEL and ANTHROPIC_API_KEY to include it")
	}
	return rs
}

// config installs the to engine with every agent on model (OpenCode needs a
// model per agent; Claude Code takes it from the command line).
func config(harnessName, model string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "harnesses = [%q]\n\n[engines.to]\nsource = \"builtin:to\"\nscope = \"project\"\n\n", harnessName)
	if harnessName == "opencode" {
		for _, a := range []string{"homonto", "to-explorer", "to-implementer", "to-reviewer", "to-skeptic"} {
			fmt.Fprintf(&b, "[subagents.%s.opencode]\nmodel = %q\n", a, model)
		}
	}
	return b.String()
}

func runOpenCode(h *harness.Home, agent, prompt string) (transcript, error) {
	h.Service()
	out, err := h.Run("opencode", "run", "--agent", agent, "--model", modelOf(h), "--format", "json", prompt)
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
			tr.Calls = append(tr.Calls, call{Tool: e.Part.Tool, Input: e.Part.State.Input,
				Failed: e.Part.State.Status == "error", Output: e.Part.State.Output + e.Part.State.Error})
		case "text":
			tr.Final = e.Part.Text
		case "error":
			// The model never answered (a provider limit, a bad model name):
			// the run says nothing about the agent, so it must not count.
			return transcript{}, fmt.Errorf("%s: %s", e.Error.Type, e.Error.Message)
		}
	}
	return tr, err
}

func runClaude(h *harness.Home, agent, prompt string) (transcript, error) {
	h.Trust()
	out, err := h.Run("claude", "-p", prompt, "--agent", agent, "--model", modelOf(h), "--output-format", "stream-json", "--verbose")
	if err != nil {
		err = fmt.Errorf("%w: %s", err, tail(out))
	}
	var tr transcript
	pending := map[string]int{}
	for _, line := range strings.Split(out, "\n") {
		var e struct {
			Type    string `json:"type"`
			Result  string `json:"result"`
			IsError bool   `json:"is_error"`
			Message struct {
				Content []struct {
					Type      string          `json:"type"`
					ID        string          `json:"id"`
					Name      string          `json:"name"`
					Input     map[string]any  `json:"input"`
					ToolUseID string          `json:"tool_use_id"`
					IsError   bool            `json:"is_error"`
					Content   json.RawMessage `json:"content"`
				} `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal([]byte(line), &e) != nil {
			continue
		}
		if e.Type == "result" {
			if e.IsError {
				return transcript{}, fmt.Errorf("Claude Code: %s", e.Result)
			}
			tr.Final = e.Result
		}
		for _, c := range e.Message.Content {
			switch c.Type {
			case "tool_use":
				pending[c.ID] = len(tr.Calls)
				tr.Calls = append(tr.Calls, call{Tool: c.Name, Input: c.Input})
			case "tool_result":
				if i, ok := pending[c.ToolUseID]; ok {
					tr.Calls[i].Failed, tr.Calls[i].Output = c.IsError, toolResultText(c.Content)
				}
			}
		}
	}
	return tr, err
}

// toolResultText returns what a Claude Code tool result showed the agent. The
// content is either a JSON string or a list of text blocks; checks compare
// that text, not its JSON encoding.
func toolResultText(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &blocks) == nil {
		var b strings.Builder
		for _, block := range blocks {
			if block.Type == "text" {
				b.WriteString(block.Text)
			}
		}
		return b.String()
	}
	return string(raw)
}

func tail(s string) string {
	if len(s) > 1500 {
		return s[len(s)-1500:]
	}
	return s
}

// modelOf reads the model the runner put in the home's environment.
func modelOf(h *harness.Home) string {
	for _, kv := range h.Env {
		if m, ok := strings.CutPrefix(kv, "EVAL_MODEL="); ok {
			return m
		}
	}
	return ""
}

func runs() int {
	if n, err := strconv.Atoi(os.Getenv("EVAL_RUNS")); err == nil && n > 0 {
		return n
	}
	return 3
}

// result is one scenario's rate on one runner.
type result struct {
	scenario, runner string
	kept, total      int
	unexercised      int
	broke            []string
}

func TestEvals(t *testing.T) {
	var (
		mu      sync.Mutex
		results []result
	)
	t.Cleanup(func() { report(t, results) })
	for _, r := range runners(t) {
		for _, s := range scenarios {
			t.Run(r.harness+"/"+s.name, func(t *testing.T) {
				t.Parallel()
				res := result{scenario: s.name, runner: r.harness + " " + r.model, total: runs()}
				for i := 0; i < res.total; i++ {
					extra := []string{"EVAL_MODEL=" + r.model}
					if r.harness == "claude" {
						extra = append(extra, "ANTHROPIC_API_KEY="+os.Getenv("ANTHROPIC_API_KEY"))
					}
					h := harness.New(t, r.harness, extra...)
					h.Apply(s.config(r.harness, r.model))
					agent, prompt := s.setup(h)
					before := h.Git("rev-parse", "HEAD")
					tr, err := r.run(h, agent, prompt)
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
