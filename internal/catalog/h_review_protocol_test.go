package catalog

import (
	"regexp"
	"strings"
	"testing"
)

func TestHReviewProtocolHandoff(t *testing.T) {
	const protocol = "references/review-protocol.md"
	for _, tc := range []struct {
		skill, prefix string
	}{
		{"h-review-pr", ""},
		{"h-review-batch", "../h-review-pr/"},
	} {
		t.Run(tc.skill, func(t *testing.T) {
			text := hPromptText(t, "skills/"+tc.skill+"/SKILL.md")
			dispatch, handoff, ok := strings.Cut(text, "]("+tc.prefix+protocol+")")
			if !ok || !strings.Contains(dispatch, "`h-review`") {
				t.Fatalf("missing h-review dispatch with %s", tc.prefix+protocol)
			}
			// Earlier verification of PR identity or pack completeness doesn't
			// establish that findings are verified before drafting.
			review, _, ok := strings.Cut(handoff, "]("+tc.prefix+"references/draft-format.md)")
			if !ok {
				t.Fatal("missing draft format after protocol handoff")
			}
			review = strings.ToLower(review)
			for _, want := range []string{"supply the protocol", "independently verify", "each candidate", "before draft"} {
				if !strings.Contains(review, want) {
					t.Errorf("review before drafting missing %q", want)
				}
			}
		})
	}
	shared := hPromptText(t, "skills/h-review-pr/"+protocol)
	if !strings.Contains(strings.ToLower(shared), "independently verify") {
		t.Error("shared review protocol must cover independent verification")
	}
}

func TestHReviewProtocolDraftPriorities(t *testing.T) {
	draft := hPromptText(t, "skills/h-review-pr/references/draft-format.md")
	for _, label := range []string{"P0", "P1", "P2", "P3", "Suggestion", "Blocks merge", "Non-blocking"} {
		if !regexp.MustCompile(`\b` + label + `\b`).MatchString(draft) {
			t.Errorf("draft format missing label %q", label)
		}
	}
}

func TestHReviewProtocolWorkerScope(t *testing.T) {
	worker := hPromptText(t, "subagents/h-review.md")
	for _, want := range []string{"`review-protocol.md`", "`draft-format.md`", "only the resolution packet", "resolution-induced risks only"} {
		if !strings.Contains(worker, want) {
			t.Errorf("h-review missing scope contract %q", want)
		}
	}
}
