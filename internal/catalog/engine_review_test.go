package catalog

import (
	"strings"
	"testing"
)

// Every engine hands the final skeptics the integrated candidate through the
// shared whole-change assignment, which names each lens a skeptic can receive.
func TestEngineFinalReviewAssignments(t *testing.T) {
	t.Parallel()
	const assignment = "homonto/references/final-skeptic.md#whole-change-review"
	for _, file := range []string{
		"skills/to-done/SKILL.md",
		"skills/no/references/execution.md",
		"skills/onto-verify/references/adversarial.md",
	} {
		if !strings.Contains(hPromptText(t, file), assignment) {
			t.Errorf("%s does not hand off the integrated candidate for final review", file)
		}
	}
	shared := hPromptText(t, "skills/homonto/references/final-skeptic.md")
	for _, lens := range []string{"**Conformance:**", "**Robustness:**", "**Combined:**", "**Named risk:**"} {
		if !strings.Contains(shared, lens) {
			t.Errorf("the whole-change assignment lost %q", lens)
		}
	}
}
