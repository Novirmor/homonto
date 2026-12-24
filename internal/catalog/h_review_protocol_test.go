package catalog

import (
	"regexp"
	"strings"
	"testing"
)

// Both review commands hand the worker the shared protocol after the dispatch
// and before the draft, so candidates are challenged before anything is written.
func TestHReviewProtocolHandoff(t *testing.T) {
	t.Parallel()
	const protocol = "references/review-protocol.md"
	for _, tc := range []struct{ skill, prefix string }{
		{"h-review-pr", ""},
		{"h-review-batch", "../h-review-pr/"},
	} {
		t.Run(tc.skill, func(t *testing.T) {
			t.Parallel()
			text := hPromptText(t, "skills/"+tc.skill+"/SKILL.md")
			dispatch, handoff, ok := strings.Cut(text, "]("+tc.prefix+protocol+")")
			if !ok || !strings.Contains(dispatch, "`h-review`") {
				t.Fatalf("missing h-review dispatch before %s", tc.prefix+protocol)
			}
			// Earlier verification of PR identity or pack completeness doesn't
			// establish that findings are verified before drafting.
			_, draft, ok := strings.Cut(handoff, "]("+tc.prefix+"references/draft-format.md)")
			if !ok {
				t.Fatal("missing draft format after protocol handoff")
			}
			if strings.Contains(draft, "]("+tc.prefix+protocol+")") {
				t.Fatal("the protocol is first handed off after the draft format")
			}
		})
	}
	// One protocol serves both commands and names who does what.
	for _, section := range []string{"## Coordinator: choose the scope", "## Worker: trace behavior", "## Coordinator: independently verify before drafting"} {
		if !strings.Contains(hPromptText(t, "skills/h-review-pr/"+protocol), section) {
			t.Errorf("the shared review protocol lost %q", section)
		}
	}
}

func TestHReviewProtocolDraftPriorities(t *testing.T) {
	t.Parallel()
	draft := hPromptText(t, "skills/h-review-pr/references/draft-format.md")
	for _, label := range []string{"P0", "P1", "P2", "P3", "Suggestion", "Blocks merge", "Non-blocking"} {
		if !regexp.MustCompile(`\b` + label + `\b`).MatchString(draft) {
			t.Errorf("draft format missing label %q", label)
		}
	}
}

// The worker is told which protocol and rubric to read.
func TestHReviewProtocolWorkerScope(t *testing.T) {
	t.Parallel()
	worker := hPromptText(t, "subagents/h-review.md")
	for _, want := range []string{"`review-protocol.md`", "`draft-format.md`"} {
		if !strings.Contains(worker, want) {
			t.Errorf("h-review missing %q", want)
		}
	}
}
