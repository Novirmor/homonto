package pipeline

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// RetryPolicy defines a bounded retry transition when a step fails.
type RetryPolicy struct {
	Retry string `yaml:"retry" json:"retry"`
	Max   int    `yaml:"max" json:"max"`
}

// StepDef is one step in a factory workflow (either an agent prompt or a shell command).
type StepDef struct {
	ID      string       `yaml:"id" json:"id"`
	Prompt  string       `yaml:"prompt,omitempty" json:"prompt,omitempty"`
	Command string       `yaml:"command,omitempty" json:"command,omitempty"`
	Runner  string       `yaml:"runner,omitempty" json:"runner,omitempty"`
	Model   string       `yaml:"model,omitempty" json:"model,omitempty"`
	OnFail  *RetryPolicy `yaml:"onFail,omitempty" json:"onFail,omitempty"`
}

// Kind returns "agent" or "command".
func (s StepDef) Kind() string {
	if s.Command != "" {
		return "command"
	}
	return "agent"
}

// WorkflowDef is a named sequence of steps.
type WorkflowDef struct {
	Name        string    `yaml:"name" json:"name"`
	Description string    `yaml:"description,omitempty" json:"description,omitempty"`
	Builtin     bool      `yaml:"-" json:"builtin"`
	Steps       []StepDef `yaml:"steps" json:"steps"`
}

// Builtins returns the built-in workflows backed by homonto's engines and quick mode.
func Builtins() []WorkflowDef {
	return []WorkflowDef{
		{
			Name:        "quick",
			Description: "Single agent step running the task directly",
			Builtin:     true,
			Steps:       []StepDef{{ID: "implement", Prompt: "{{task}}"}},
		},
		{
			Name:        "to",
			Description: "Fast verified loop via /to",
			Builtin:     true,
			Steps:       []StepDef{{ID: "to", Prompt: "/to {{task}}"}},
		},
		{
			Name:        "onto-light",
			Description: "Bounded fix without design phase via /onto-light",
			Builtin:     true,
			Steps:       []StepDef{{ID: "onto-light", Prompt: "/onto-light {{task}}"}},
		},
		{
			Name:        "onto",
			Description: "Full audited workflow via /onto",
			Builtin:     true,
			Steps:       []StepDef{{ID: "onto", Prompt: "/onto {{task}}"}},
		},
		{
			Name:        "no",
			Description: "Unrecorded implementer/reviewer/skeptic loop via /no",
			Builtin:     true,
			Steps:       []StepDef{{ID: "no", Prompt: "/no {{task}}"}},
		},
	}
}

// LoadWorkflows returns built-in workflows plus YAML files in <projectRoot>/.homonto/factory/workflows/.
func LoadWorkflows(projectRoot string) ([]WorkflowDef, error) {
	out := Builtins()
	if projectRoot == "" {
		return out, nil
	}
	dir := filepath.Join(projectRoot, ".homonto", "factory", "workflows")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, e := range entries {
		if e.IsDir() || (!strings.HasSuffix(e.Name(), ".yaml") && !strings.HasSuffix(e.Name(), ".yml")) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		wf, err := ParseYAML(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		out = append(out, wf)
	}
	return out, nil
}

// ParseYAML parses and validates one workflow YAML document.
func ParseYAML(data []byte) (WorkflowDef, error) {
	var wf WorkflowDef
	if err := yaml.Unmarshal(data, &wf); err != nil {
		return WorkflowDef{}, err
	}
	wf.Name = strings.TrimSpace(wf.Name)
	if wf.Name == "" {
		return WorkflowDef{}, errors.New("workflow name is required")
	}
	if len(wf.Steps) == 0 {
		return WorkflowDef{}, fmt.Errorf("workflow %q must define at least one step", wf.Name)
	}
	ids := map[string]bool{}
	for _, st := range wf.Steps {
		if st.ID == "" {
			return WorkflowDef{}, fmt.Errorf("workflow %q has a step without an id", wf.Name)
		}
		if ids[st.ID] {
			return WorkflowDef{}, fmt.Errorf("workflow %q has duplicate step id %q", wf.Name, st.ID)
		}
		ids[st.ID] = true
		if (st.Prompt == "") == (st.Command == "") {
			return WorkflowDef{}, fmt.Errorf("workflow %q step %q must set either prompt or command", wf.Name, st.ID)
		}
	}
	for _, st := range wf.Steps {
		if st.OnFail != nil {
			if st.OnFail.Retry != "" && !ids[st.OnFail.Retry] {
				return WorkflowDef{}, fmt.Errorf("workflow %q step %q onFail.retry %q is not a known step", wf.Name, st.ID, st.OnFail.Retry)
			}
			if st.OnFail.Max < 0 {
				return WorkflowDef{}, fmt.Errorf("workflow %q step %q onFail.max must be >= 0", wf.Name, st.ID)
			}
		}
	}
	return wf, nil
}

// FindWorkflow resolves a workflow by name from built-ins and project YAML files.
func FindWorkflow(projectRoot, name string) (WorkflowDef, error) {
	if name == "" {
		name = "quick"
	}
	all, err := LoadWorkflows(projectRoot)
	if err != nil {
		return WorkflowDef{}, err
	}
	for _, wf := range all {
		if wf.Name == name {
			return wf, nil
		}
	}
	return WorkflowDef{}, fmt.Errorf("unknown workflow %q", name)
}

// RenderPrompt expands {{task}} and {{error}} placeholders.
func RenderPrompt(tmpl, task, prevError string) string {
	out := strings.ReplaceAll(tmpl, "{{task}}", task)
	if strings.Contains(out, "{{error}}") {
		out = strings.ReplaceAll(out, "{{error}}", prevError)
	} else if prevError != "" {
		out += "\n\nPrevious check failed with error:\n" + prevError
	}
	return out
}
