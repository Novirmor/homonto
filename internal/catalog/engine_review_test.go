package catalog

import (
	"strings"
	"testing"
)

func TestEngineTaskReviewScope(t *testing.T) {
	for file, required := range map[string][]string{
		"skills/onto-build/SKILL.md": {
			"one read-only `onto-reviewer` per task", "including the last task",
			"explicit independent review requirements",
		},
		"skills/onto-build/references/subagent-protocol.md": {
			"exact task diff", "acceptance criteria", "verification results",
		},
		"skills/to-do/SKILL.md": {
			"one read-only `to-reviewer` per task", "exact candidate diff",
		},
		"skills/no/references/execution.md": {
			"one read-only `no-reviewer` per outcome", "exact candidate diff",
		},
	} {
		text := hPromptText(t, file)
		for _, want := range required {
			if !strings.Contains(text, want) {
				t.Errorf("%s missing task review boundary %q", file, want)
			}
		}
		for _, old := range []string{
			"always the final diff", "overall diff on the final task",
			"several reviewers at once", "one diff with a distinct lens each",
		} {
			if strings.Contains(text, old) {
				t.Errorf("%s expands task review with %q", file, old)
			}
		}
	}
	for _, engine := range []string{"onto", "to", "no"} {
		text := hPromptText(t, "subagents/"+engine+"-reviewer.md")
		for _, want := range []string{"direct dependencies", "immediate caller or consumer", "catch a plausible wrong result", "adjacent regressions"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s task reviewer missing %q", engine, want)
			}
		}
	}
}

func TestEngineFinalReviewAssignments(t *testing.T) {
	for _, file := range []string{
		"skills/to-done/SKILL.md",
		"skills/no/references/execution.md",
		"skills/onto-verify/references/adversarial.md",
	} {
		if !strings.Contains(hPromptText(t, file), "homonto/references/final-skeptic.md#whole-change-review") {
			t.Errorf("%s does not hand off the integrated candidate for final review", file)
		}
	}
	for _, engine := range []string{"onto", "to", "no"} {
		text := hPromptText(t, "subagents/"+engine+"-skeptic.md")
		if !strings.Contains(text, "For a named risk, trace only its failure path") || strings.Contains(text, "in that order, one pass") {
			t.Errorf("%s skeptic must honor a distinct third lens", engine)
		}
	}
}
