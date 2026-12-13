package pipeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadWorkflowsAndRenderPrompt(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	wfDir := filepath.Join(dir, ".homonto", "factory", "workflows")
	if err := os.MkdirAll(wfDir, 0o755); err != nil {
		t.Fatal(err)
	}
	yamlBody := `
name: fix-and-verify
description: Implement then run tests
steps:
  - id: implement
    prompt: "{{task}}"
  - id: verify
    command: "go test ./..."
    onFail:
      retry: implement
      max: 2
`
	if err := os.WriteFile(filepath.Join(wfDir, "fix-and-verify.yaml"), []byte(yamlBody), 0o644); err != nil {
		t.Fatal(err)
	}

	wf, err := FindWorkflow(dir, "fix-and-verify")
	if err != nil {
		t.Fatal(err)
	}
	if len(wf.Steps) != 2 || wf.Steps[1].OnFail == nil || wf.Steps[1].OnFail.Max != 2 {
		t.Fatalf("unexpected workflow: %+v", wf)
	}

	got := RenderPrompt("Fix: {{task}}", "bug 1", "exit 1")
	if !strings.Contains(got, "Fix: bug 1") || !strings.Contains(got, "exit 1") {
		t.Fatalf("RenderPrompt = %q", got)
	}
}

func TestParseYAMLRejectsInvalid(t *testing.T) {
	t.Parallel()
	for _, doc := range []string{
		"steps:\n  - id: a\n    prompt: x\n",
		"name: x\nsteps:\n  - id: a\n    prompt: x\n    command: y\n",
		"name: x\nsteps:\n  - id: a\n    command: y\n    onFail:\n      retry: missing\n      max: 1\n",
	} {
		if _, err := ParseYAML([]byte(doc)); err == nil {
			t.Errorf("expected error for invalid YAML:\n%s", doc)
		}
	}
}
