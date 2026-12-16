package ontocli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Novirmor/homonto/internal/engines/onto/state"
)

func TestNextRoutesWithoutChangingTheRecordedPhase(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, workflow, phase, derived, skill, action, blocker string }{
		{"empty preset", "light", "open", "build", "onto-light", "setup", ""},
		{"missing setup", "light", "build", "build", "onto-light", "setup", "tasks"},
		{"inline build", "light", "build", "build", "onto-light", "resolve", "tasks"},
		{"inline repair", "light", "verify", "build", "onto-light", "repair", "verify-result"},
		{"full design revision", "full", "build", "design", "onto-design", "repair", "tasks"},
		{"files ahead", "full", "open", "build", "onto-open", "resolve", "proposal-approved"},
		{"execution advice", "full", "build", "verify", "onto-build", "review-exit", ""},
		{"missing plan", "full", "verify", "verify", "onto-build", "repair", "missing-plan.md"},
		{"stale pass", "full", "close", "close", "onto-verify", "repair", "verify-result"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := prepWorkspace(t)
			seedChange(t, root, "demo", tc.phase)
			dir := filepath.Join(changesDir(root), "demo")
			base, err := gitOutput(t, root, "rev-parse", "HEAD")
			if err != nil {
				t.Fatal(err)
			}
			mutateState(t, root, "demo", func(st *ontostate.State) {
				st.Workflow = tc.workflow
				if tc.name == "inline repair" || tc.name == "inline build" {
					st.ProposalApproved, st.Isolation = "reviewed", "branch"
				}
				if tc.name == "stale pass" {
					st.Verify.Result = "pass"
					st.Verify.Heads = map[string]string{"": base}
				}
			})
			if tc.workflow == "light" {
				for _, file := range []string{"design.md", "plan.md"} {
					if err := os.Remove(filepath.Join(dir, file)); err != nil && !os.IsNotExist(err) {
						t.Fatal(err)
					}
				}
				writeFile(t, filepath.Join(dir, "tasks.md"), "")
			} else {
				writeFile(t, filepath.Join(dir, "design.md"), "Status: Confirmed\n")
			}
			switch tc.name {
			case "inline repair", "inline build":
				writeFile(t, filepath.Join(dir, "proposal.md"), "Fix blank titles\n")
				writeFile(t, filepath.Join(dir, "tasks.md"), "- [ ] 1.1 Repair title [trace #1]\n")
			case "full design revision":
				writeFile(t, filepath.Join(dir, "design.md"), "Status: Under revision\n")
			case "execution advice", "missing plan":
				writeFile(t, filepath.Join(dir, "tasks.md"), "- [x] 1.1 Finished [trace #1]\n")
				if tc.name == "missing plan" {
					if err := os.Remove(filepath.Join(dir, "plan.md")); err != nil {
						t.Fatal(err)
					}
				}
			case "stale pass":
				writeFile(t, filepath.Join(dir, "verification.md"), "Result: pass\n")
				writeFile(t, filepath.Join(root, "source"), "edit after verification\n")
				commitAll(t, root, "change verified source")
			}
			before := treeSnapshot(t, dir)
			out, err := runOnto(t, "next", "demo", "--json", "--dir", root)
			var got struct {
				Workflow, Phase, Skill, Action, Blocker string
				Derived                                 string `json:"derived_phase"`
			}
			if err != nil || json.Unmarshal([]byte(out), &got) != nil || got.Workflow != tc.workflow || got.Phase != tc.phase || got.Derived != tc.derived || got.Skill != tc.skill || got.Action != tc.action || got.Blocker != tc.blocker {
				t.Fatalf("next: %s (%v), want %+v", out, err, tc)
			}
			if !reflect.DeepEqual(before, treeSnapshot(t, dir)) {
				t.Fatal("next changed workflow records")
			}
		})
	}
}

func TestNextRejectsUnrelatedOrUnsafeRecords(t *testing.T) {
	t.Parallel()
	root := prepWorkspace(t)
	seedChange(t, root, "demo", "open")
	mutateState(t, root, "demo", func(st *ontostate.State) { st.Change = "other" })
	if out, err := runOnto(t, "next", "demo", "--json", "--dir", root); err == nil {
		t.Fatalf("recommended work for a different change: %s", out)
	}
	mutateState(t, root, "demo", func(st *ontostate.State) { st.Change = "demo" })
	if err := os.Symlink(filepath.Join(root, "homonto.toml"), filepath.Join(changesDir(root), "demo", "tasks.md")); err != nil {
		t.Fatal(err)
	}
	if out, err := runOnto(t, "next", "demo", "--dir", root); err == nil {
		t.Fatalf("followed symlinked task evidence: %s", out)
	}
}
