package tocli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/engines/to/state"
)

const completedPlan = `- [x] Confirm the requested behavior
  - Files: example.go
  - Change: handle the empty input
  - Verify: go test ./...
Final Verify: go test ./...
`

func TestDoneRequiresACompletedOutcomeAndEvidence(t *testing.T) {
	for _, tc := range []struct{ name, plan, evidence, want string }{
		{"empty", "", "passed", "plan.md"},
		{"incomplete", completedPlan + "- [ ] remaining\n", "passed", "unchecked"},
		{"incomplete after verification", completedPlan + "## Verification\noutput\n## Follow-up\n- [ ] remaining\n", "passed", "unchecked"},
		{"missing contract", "- [x] update output\nFinal Verify: check\n", "passed", "Files:"},
		{"nested task missing contract", strings.Replace(completedPlan, "Final Verify:", "  - [x] child\nFinal Verify:", 1), "passed", "plan task on line 5"},
		{"parent borrowing child contract", "- [x] parent\n  - [x] child\n    - Files: a.go\n    - Change: fix output\n    - Verify: check\nFinal Verify: check\n", "passed", "plan task on line 1"},
		{"empty outcome", "- [x]   \nFinal Verify: check\n", "passed", "outcome"},
		{"missing final check", strings.Split(completedPlan, "Final Verify:")[0], "passed", "Final Verify:"},
		{"missing evidence", completedPlan, " \t", "--evidence"},
		{"empty reason", "No changes:   \nFinal Verify: check\n", "passed", "No changes:"},
		{"unfinished no-op", "No changes: already fixed\n- [ ] fix it\nFinal Verify: check\n", "passed", "unchecked"},
		{"example only", "```md\n" + completedPlan + "```\n", "passed", "plan.md"},
		{"output only", "## Verification\n" + completedPlan, "passed", "plan.md"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := setUpGatedWorkspace(t)
			run(t, false, "new", "demo", "--dir", root)
			run(t, false, "phase", "demo", "--dir", root)
			writeFile(t, planPath(root, "demo"), tc.plan)
			before, err := os.ReadFile(statePath(root, "demo"))
			if err != nil {
				t.Fatal(err)
			}
			out := runErr(t, "done", "demo", "--verified", "--evidence", tc.evidence, "--dir", root)
			if !strings.Contains(out, tc.want) {
				t.Fatalf("expected %q in %q", tc.want, out)
			}
			after, err := os.ReadFile(statePath(root, "demo"))
			if err != nil || !bytes.Equal(before, after) || findArchived(root, "demo") != "" {
				t.Fatalf("refusal changed the task: %v", err)
			}
		})
	}
}

func TestDoneAllowsVerifiedNoChange(t *testing.T) {
	root := setUpGatedWorkspace(t)
	run(t, false, "new", "demo", "--dir", root)
	run(t, false, "phase", "demo", "--dir", root)
	writeFile(t, planPath(root, "demo"), "No changes: current parser already rejects blank input.\nFinal Verify: go test -run TestBlank\n")
	run(t, false, "doctor", "--dir", root)
	run(t, false, "done", "demo", "--verified", "--evidence", "TestBlank passed", "--dir", root)
	if findArchived(root, "demo") == "" {
		t.Fatal("missing no-change archive")
	}
}

func TestDoneRetryPreservesTheOriginalCompletion(t *testing.T) {
	root := setUpGatedWorkspace(t)
	initRepo(t, root)
	run(t, false, "new", "demo", "--dir", root)
	run(t, false, "phase", "demo", "--dir", root)
	writeFile(t, planPath(root, "demo"), completedPlan)
	head, err := repoGitOutput(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	run(t, false, "done", "demo", "--verified", "--evidence", "original result", "--dir", root)
	// Restore the terminal-but-active layout left by a crash before rename.
	if err := os.Rename(findArchived(root, "demo"), changeDir(root, "demo")); err != nil {
		t.Fatal(err)
	}
	git(t, root, "commit", "--allow-empty", "-m", "later commit")
	run(t, false, "done", "demo", "--verified", "--evidence", "replacement", "--dir", root)
	st, err := tostate.Load(filepath.Join(findArchived(root, "demo"), tostate.FileName))
	if err != nil || st.Evidence != "original result" || st.CompletionHeads[""] != strings.TrimSpace(string(head)) {
		t.Fatalf("retry changed completion: %+v, %v", st, err)
	}
}

// runErr drives the root command expecting failure and returns the error
// message (cobra is silenced, so the diagnostic lives in err, not stdout).
func runErr(t *testing.T, args ...string) string {
	t.Helper()
	cmd := NewRootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	if err == nil {
		t.Fatalf("execute %v = nil, want error; output: %s", args, out.String())
	}
	return err.Error()
}

// TestPhase_TerminalRefuses verifies a terminal change refuses phase. Uses
// the wedge pattern (terminal-but-active) so loadChange finds the state
// rather than reporting it archived.
func TestPhase_TerminalRefuses(t *testing.T) {
	dir := setUpGatedWorkspace(t)
	run(t, false, "new", "gone", "--dir", dir)
	run(t, false, "abandon", "gone", "--dir", dir)
	// Re-create the active directory with a terminal state (wedge pattern).
	if err := tostate.Save(statePath(dir, "gone"), tostate.State{
		Change: "gone", Phase: tostate.PhaseAbandoned, Finished: "2030-01-01",
	}); err != nil {
		t.Fatal(err)
	}
	out := runErr(t, "phase", "gone", "--dir", dir)
	if !strings.Contains(out, "terminal") {
		t.Errorf("phase-terminal error %q missing 'terminal'", out)
	}
}

// TestAbandon_FromDoneRefuses verifies abandon cannot unwind a finished
// change; the diagnostic must point at `to done --verified`.
func TestAbandon_FromDoneRefuses(t *testing.T) {
	dir := setUpGatedWorkspace(t)
	run(t, false, "new", "finished", "--dir", dir)
	run(t, false, "phase", "finished", "--dir", dir)
	// Drop a done-but-active state (without going through the archive) so
	// abandon sees PhaseDone in the active tree.
	if err := tostate.Save(statePath(dir, "finished"), tostate.State{
		Change: "finished", Phase: tostate.PhaseDone, Verified: true, Finished: "2030-01-01",
	}); err != nil {
		t.Fatal(err)
	}
	out := runErr(t, "abandon", "finished", "--dir", dir)
	for _, want := range []string{"done", "to done", "--verified"} {
		if !strings.Contains(out, want) {
			t.Errorf("abandon-from-done error %q missing %q", out, want)
		}
	}
}

// TestLifecycle_JSONShapeForTerminalCommands verifies the JSON envelope of the
// terminal-move commands carries the expected fields (the consumers that
// parse this output rely on the exact shape).
func TestLifecycle_JSONShapeForTerminalCommands(t *testing.T) {
	dir := setUpGatedWorkspace(t)
	run(t, false, "new", "j", "--dir", dir)
	run(t, false, "phase", "j", "--dir", dir)
	writeFile(t, planPath(dir, "j"), completedPlan)

	doneJSON := run(t, false, "done", "j", "--verified", "--evidence", "go test passed", "--json", "--dir", dir)
	for _, want := range []string{`"change":`, `"archived":`, `"phase": "done"`, `"verified": true`, `"delivery": "unknown"`} {
		if !strings.Contains(doneJSON, want) {
			t.Errorf("done JSON %q missing %s", doneJSON, want)
		}
	}

	run(t, false, "new", "k", "--dir", dir)
	abandonJSON := run(t, false, "abandon", "k", "--json", "--dir", dir)
	for _, want := range []string{`"change":`, `"archived":`, `"phase": "abandoned"`} {
		if !strings.Contains(abandonJSON, want) {
			t.Errorf("abandon JSON %q missing %s", abandonJSON, want)
		}
	}
}

// TestPhase_JSONShapeVerifiesFromAndTo verifies the phase JSON carries both
// the from and to phase (the audit's "shape" ask).
func TestPhase_JSONShapeVerifiesFromAndTo(t *testing.T) {
	dir := setUpGatedWorkspace(t)
	run(t, false, "new", "p", "--dir", dir)
	out := run(t, false, "phase", "p", "--json", "--dir", dir)
	for _, want := range []string{`"from": "plan"`, `"to": "do"`} {
		if !strings.Contains(out, want) {
			t.Errorf("phase JSON %q missing %s", out, want)
		}
	}
}

// TestDone_EvidenceRecordedVerbatimUnchangedBySpecialChars verifies the
// evidence string is stored verbatim, including characters a YAML emitter
// might otherwise reflow.
func TestDone_EvidenceRecordedVerbatimUnchangedBySpecialChars(t *testing.T) {
	dir := setUpGatedWorkspace(t)
	run(t, false, "new", "e", "--dir", dir)
	run(t, false, "phase", "e", "--dir", dir)
	writeFile(t, planPath(dir, "e"), completedPlan)
	const evidence = "`go test ./...` — passed: 42/42 (no skips)"
	run(t, false, "done", "e", "--verified", "--evidence", evidence, "--dir", dir)

	st, err := tostate.Load(filepath.Join(findArchived(dir, "e"), tostate.FileName))
	if err != nil {
		t.Fatalf("loading archived state: %v", err)
	}
	if st.Evidence != evidence {
		t.Errorf("evidence = %q, want %q verbatim", st.Evidence, evidence)
	}
}
