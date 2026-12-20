package plan

import (
	"strings"
	"testing"
)

func TestPlanContractFindings(t *testing.T) {
	t.Run("tasks after verification are not hidden", func(t *testing.T) {
		plan := "- [x] first\n  - Files: a\n  - Change: update\n  - Verify: test\nFinal Verify: test\n## Verification\n- [ ] example output\n## More work\n- [ ] second\n  - Files: b\n  - Change: update\n  - Verify: test\n"
		if !HasUncheckedTask(plan) || Summarize(plan).Total != 2 || Summarize(plan).FirstUncheckedLine != 9 {
			t.Fatalf("lost task after verification: %+v", Summarize(plan))
		}
		if findings := Findings(plan); len(findings) != 0 {
			t.Fatal(findings)
		}
		if got, err := Scan(strings.NewReader(plan)); err != nil || got != Summarize(plan) {
			t.Fatalf("streamed progress = %+v, %v", got, err)
		}
	})
	t.Run("nested outcomes have independent contracts", func(t *testing.T) {
		plan := `- [x] parent
  - Files: a.go
  - Change: add handler
  - Verify: go test ./...
  - [ ] child
    - Files: b.go
    - Change: register handler
    - Verify: go test ./...
Final Verify: go test ./...
`
		if findings := Findings(plan); len(findings) != 0 {
			t.Fatal(findings)
		}
		blocks := TaskBlocks(Lines(plan))
		progress := Summarize(plan)
		if len(blocks) != 2 || !blocks[1].Unchecked || blocks[1].Start+1 != progress.FirstUncheckedLine {
			t.Fatalf("handoff blocks %v disagree with progress %+v", blocks, progress)
		}
	})

	t.Run("plus bullets carry the contract", func(t *testing.T) {
		plan := `+ [x] outcome
  + Files: a.go
  + Change: add handler
  + Verify: go test ./...
Final Verify: go test ./...
`
		if findings := Findings(plan); len(findings) != 0 {
			t.Fatal(findings)
		}
	})

	t.Run("complete checked and unchecked tasks", func(t *testing.T) {
		plan := `# Goal
- [x] first outcome
  - Files: internal/first.go
  - Change: preserve the first contract
  - Verify: go test ./internal/engines/to/cli
- [ ] second outcome
  - Files: internal/second.go
  - Change: add the second contract
  - Verify: go test ./internal/engines/to/cli
Final Verify: go test ./...
`
		if findings := Findings(plan); len(findings) != 0 {
			t.Fatalf("Findings() = %v, want no findings", findings)
		}
	})

	t.Run("reports canonical missing labels", func(t *testing.T) {
		plan := `# Goal
- [ ] incomplete outcome
  - Files: internal/example.go
Final Verify:
`
		got := strings.Join(Findings(plan), "\n")
		for _, want := range []string{"`Change:`", "`Verify:`", "non-empty `Final Verify:`"} {
			if !strings.Contains(got, want) {
				t.Errorf("findings %q missing %q", got, want)
			}
		}
	})
}
