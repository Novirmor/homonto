package ontostate

import (
	"os"
	"path/filepath"
	"testing"
)

// deriveFixture writes the named files (path → content) into a temp change
// dir and returns it.
func deriveFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// TestDeriveWorkingPhase_EvidenceTable exercises the dispatcher's evidence
// table row by row — first match from the top wins.
func TestDeriveWorkingPhase_EvidenceTable(t *testing.T) {
	cases := []struct {
		name  string
		st    State
		files map[string]string
		want  string
	}{
		{
			"archived wins over everything",
			State{Archived: true, Phase: "close", Workflow: "full"},
			map[string]string{"design.md": "Status: Under revision\n"},
			"done",
		},
		{
			"under revision wins over confirmed evidence",
			State{Phase: "build", Workflow: "full"},
			map[string]string{"proposal.md": "p", "design.md": "Status: Under revision\n", "tasks.md": "- [x] a\n", "verification.md": "Result: pass\n"},
			"design",
		},
		{
			"verification pass derives close",
			State{Phase: "verify", Workflow: "full", Verify: Verify{Result: "pass"}},
			map[string]string{"proposal.md": "p", "design.md": "Status: Confirmed\n", "tasks.md": "- [x] a\n", "verification.md": "Result: pass\n"},
			"close",
		},
		{
			"report pass without state pass stays verify",
			State{Phase: "verify", Workflow: "full", Verify: Verify{Result: "pending"}},
			map[string]string{"proposal.md": "p", "design.md": "Status: Confirmed\n", "tasks.md": "- [x] a\n", "verification.md": "Result: pass\n"},
			"verify",
		},
		{
			"all tasks checked derives verify",
			State{Phase: "build", Workflow: "full"},
			map[string]string{"proposal.md": "p", "design.md": "Status: Confirmed\n", "tasks.md": "- [x] a\n- [x] b\n"},
			"verify",
		},
		{
			"confirmed design derives build",
			State{Phase: "design", Workflow: "full"},
			map[string]string{"proposal.md": "p", "design.md": "Status: Confirmed\n", "tasks.md": "- [ ] a\n"},
			"build",
		},
		{
			"design template is not confirmation",
			State{Phase: "design", Workflow: "full"},
			map[string]string{"design.md": "Status: Confirmed | Under revision\n", "tasks.md": "- [ ] a\n"},
			"design",
		},
		{
			"revision template cannot override verification",
			State{Phase: "verify", Workflow: "full", Verify: Verify{Result: "pass"}},
			map[string]string{"design.md": "Status: Under revision | Confirmed\n", "verification.md": "Result: pass\n"},
			"close",
		},
		{
			"full incomplete tasks derive design",
			State{Phase: "build", Workflow: "full"},
			map[string]string{"proposal.md": "p", "tasks.md": "- [ ] a\n"},
			"design",
		},
		{
			"full unconfirmed design draft derives design",
			State{Phase: "build", Workflow: "full"},
			map[string]string{"proposal.md": "p", "design.md": "Status: Draft\n"},
			"design",
		},
		{
			"full proposal-only trusts claimed open",
			State{Phase: "open", Workflow: "full"},
			map[string]string{"proposal.md": "p"},
			"open",
		},
		{
			"full proposal-only trusts claimed design",
			State{Phase: "design", Workflow: "full"},
			map[string]string{"proposal.md": "p"},
			"design",
		},
		{
			"full proposal-only with late claim falls to open",
			State{Phase: "verify", Workflow: "full"},
			map[string]string{"proposal.md": "p"},
			"open",
		},
		{
			"missing proposal derives open",
			State{Phase: "design", Workflow: "full"},
			map[string]string{},
			"open",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := deriveFixture(t, tc.files)
			if got := DeriveWorkingPhase(dir, tc.st); got != tc.want {
				t.Errorf("DeriveWorkingPhase = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestResultLineIsPassRequiresDelimitedPassValue(t *testing.T) {
	for _, line := range []string{"Result: pass", "Result: pass (2 accepted deviations)"} {
		if !ResultLineIsPass(line) {
			t.Errorf("ResultLineIsPass(%q) = false, want true", line)
		}
	}
	for _, line := range []string{
		"Result: passing",
		"Result: pass(2 accepted deviations)",
		"Result: pass | fail",
		"Result: pass anything",
		"Result: pass (0 accepted deviations)",
		"Result: fail",
	} {
		if ResultLineIsPass(line) {
			t.Errorf("ResultLineIsPass(%q) = true, want false", line)
		}
	}
}

func TestVerificationResultLineRejectsDuplicateMarkers(t *testing.T) {
	for _, report := range []string{
		"Result: pass\nResult: fail\n",
		"Result: fail\nResult: pass\n",
		"Result: pass\nResult: pass\n",
	} {
		path := filepath.Join(deriveFixture(t, map[string]string{"verification.md": report}), "verification.md")
		if line, ok := VerificationResultLine(path); ok {
			t.Errorf("VerificationResultLine(%q) = %q, true; want contradictory evidence rejected", report, line)
		}
	}
}

func TestDeriveWorkingPhase_MissingRequiredIntegrationStaysClose(t *testing.T) {
	dir := deriveFixture(t, nil)
	st := State{Change: "c", Phase: "close", Archived: true, Integration: "merge", BaseBranch: "main", IntegrationRequired: true}
	if got := DeriveWorkingPhase(dir, st); got != "close" {
		t.Fatalf("derived phase = %q, want close", got)
	}
}
