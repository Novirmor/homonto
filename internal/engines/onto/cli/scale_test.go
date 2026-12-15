package ontocli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/engines/onto/state"
)

func TestScaleSetRefusesTerminalAndMismatchedState(t *testing.T) {
	for _, kind := range []string{"abandoned", "archived", "identity-mismatch"} {
		t.Run(kind, func(t *testing.T) {
			root := prepWorkspace(t)
			base, err := resolveCommit(root, "HEAD")
			if err != nil {
				t.Fatal(err)
			}
			st := ontostate.State{Change: "c", Phase: "build", Workflow: "full", BaseRef: base}
			want := "terminal"
			switch kind {
			case "abandoned":
				st.Abandoned = true
			case "archived":
				st.Archived = true
			default:
				st.Change, want = "different", "does not match"
			}
			path := filepath.Join(root, "docs", "changes", "c", "onto-state.yaml")
			if err := ontostate.Save(path, st); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := runOnto(t, "scale", "c", "--set", "--dir", root); err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("scale --set accepted %s or gave wrong error: %v", kind, err)
			}
			after, err := os.ReadFile(path)
			if err != nil || string(before) != string(after) {
				t.Fatalf("refused scale changed state: %v", err)
			}
			// Measuring a terminal record is read-only and remains supported.
			_, err = runOnto(t, "scale", "c", "--dir", root)
			if kind == "identity-mismatch" {
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("read accepted mismatched identity: %v", err)
				}
			} else if err != nil {
				t.Fatalf("read-only terminal measurement: %v", err)
			}
		})
	}
}

func TestScaleSetJSONRecordsMeasurement(t *testing.T) {
	root := prepWorkspace(t)
	base, err := resolveCommit(root, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "docs", "changes", "c", "onto-state.yaml")
	if err := ontostate.Save(path, ontostate.State{Change: "c", Phase: "build", Workflow: "light", BaseRef: base}); err != nil {
		t.Fatal(err)
	}
	out, err := runOnto(t, "scale", "c", "--set", "--json", "--dir", root)
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Level    string `json:"level"`
		Recorded bool   `json:"recorded"`
	}
	if err := json.Unmarshal([]byte(out), &result); err != nil || result.Level != "light" || !result.Recorded {
		t.Fatalf("measurement JSON = %q: %v", out, err)
	}
	st, err := ontostate.Load(path)
	if err != nil || st.Verify.Scale != result.Level {
		t.Fatalf("recorded measurement = %+v: %v", st, err)
	}
}

func TestLightScopeReview(t *testing.T) {
	root := prepWorkspace(t)
	base, err := resolveCommit(root, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	seedCloseState(t, root, ontostate.State{Change: "demo", Workflow: "light", Phase: "verify", BaseRef: base})
	report := filepath.Join(root, "docs", "changes", "demo", "verification.md")
	writeFile(t, filepath.Join(root, "source.go"), strings.Repeat("a\n", 200))
	writeFile(t, filepath.Join(root, "source_test.go"), strings.Repeat("test\n", 300))
	commitAll(t, root, "at the threshold plus tests")
	measure := func() string {
		t.Helper()
		out, err := runOnto(t, "scale", "demo", "--dir", root, "--json")
		var result struct {
			Level     string `json:"level"`
			TestLines int    `json:"test_lines"`
			ScopeID   string `json:"scope_id"`
		}
		if err != nil || json.Unmarshal([]byte(out), &result) != nil || result.Level != "light" || result.TestLines != 300 {
			t.Fatalf("scale: %s %v", out, err)
		}
		return result.ScopeID
	}
	if id := measure(); id != "" {
		t.Fatalf("tests alone triggered a review: %s", id)
	}
	writeFile(t, filepath.Join(root, "source.go"), strings.Repeat("a\n", 201))
	commitAll(t, root, "over the threshold")
	pass := func() error {
		_, err := runOnto(t, "set", "verify-result", "demo", "pass", "--dir", root)
		return err
	}
	if err := pass(); err == nil || !strings.Contains(err.Error(), "Light scope:") {
		t.Fatalf("unreviewed pass: %v", err)
	}
	id := measure()
	if id == "" {
		t.Fatal("no scope ID for 201 non-test lines")
	}
	reason := "Light scope: " + id + " One internal table, no contract or permission changes.\n"
	for _, invalid := range []string{"Light scope: " + id + "  \n", "Light scope: " + id + " <reason>\n", reason + reason} {
		writeFile(t, report, "Result: pass\n"+invalid)
		if err := pass(); err == nil || !strings.Contains(err.Error(), "Light scope:") {
			t.Fatalf("accepted invalid rationale %q: %v", invalid, err)
		}
	}
	writeFile(t, report, "Result: pass\n"+reason)
	commitAll(t, root, "record scope decision")
	if err := pass(); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "source.go"), strings.Repeat("b\n", 201))
	commitAll(t, root, "different candidate, same size")
	if err := pass(); err == nil || !strings.Contains(err.Error(), "Light scope:") {
		t.Fatalf("reused a stale decision: %v", err)
	}
}

func TestLightScaleCannotSkipReview(t *testing.T) {
	root := prepWorkspace(t)
	base, err := resolveCommit(root, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	st := ontostate.State{Change: "demo", Workflow: "light", Phase: "verify", BaseRef: base, BaseBranch: seedBaseBranch(t, root),
		Verify: ontostate.Verify{Scale: "light", Result: "pass"}, Integration: "pr", CloseConfirmed: "reviewed", Close: ontostate.Close{Merged: true}}
	seedCloseState(t, root, st)
	checkoutChangeBranch(t, root, "demo")
	for _, name := range []string{"a", "b", "c", "d", "e", "f"} {
		writeFile(t, filepath.Join(root, name), "x\n")
	}
	commitAll(t, root, "six files and previously recorded pass")
	if out, err := runOnto(t, "gate", "demo", "--json", "--dir", root); err != nil || !strings.Contains(out, "Light scope:") {
		t.Fatalf("gate missed the stale pass: %s %v", out, err)
	}
	for _, command := range []string{"advance", "merge-deltas", "close"} {
		if command == "merge-deltas" {
			mutateState(t, root, "demo", func(st *ontostate.State) { st.Phase = "close" })
			commitAll(t, root, "resume close")
		}
		if _, err := runOnto(t, command, "demo", "--dir", root); err == nil || !strings.Contains(err.Error(), "Light scope:") {
			t.Errorf("%s did not recheck light eligibility: %v", command, err)
		}
	}
	if _, err := runOnto(t, "set", "workflow", "demo", "full", "--dir", root); err != nil {
		t.Fatal(err)
	}
	st, err = ontostate.LoadChange(filepath.Join(root, "docs", "changes", "demo"))
	if err != nil || st.Phase != "design" || st.Verify.Result != "pending" || st.Verify.Scale != "full" {
		t.Fatalf("escalation failed to reset the pass: %+v %v", st, err)
	}
}

func TestLightScopeAcrossRepositories(t *testing.T) {
	l := explicitWorkspace(t)
	root := l.ConfigRoot
	if _, err := runOnto(t, "new", "cross", "--workflow", "light", "--repo", "b,a", "--dir", root); err != nil {
		t.Fatal(err)
	}
	for _, alias := range []string{"b", "a"} {
		dir := l.Repos[alias]
		writeFile(t, filepath.Join(dir, "data.tsv"), strings.Repeat("1\n", 101))
		commitAll(t, dir, "change a table")
	}
	changeDir := filepath.Join(l.WorkflowRoot, "changes", "cross")
	st, err := ontostate.LoadChange(changeDir)
	if err != nil {
		t.Fatal(err)
	}
	m, err := stateDiffScale(root, st, nil)
	if err != nil || m.ScopeID == "" || m.Lines != 202 || m.Files != 2 {
		t.Fatalf("measurement = %+v, %v", m, err)
	}
	if _, err := runOnto(t, "set", "verify-result", "cross", "pass", "--dir", root); err == nil || !strings.Contains(err.Error(), m.ScopeID) {
		t.Fatalf("expected combined review: %v", err)
	}
	writeFile(t, filepath.Join(changeDir, "verification.md"), "Result: pass\nLight scope: "+m.ScopeID+" Mirrored lookup data; no contract changes.\n")
	if _, err := runOnto(t, "set", "verify-result", "cross", "pass", "--dir", root); err != nil {
		t.Fatal(err)
	}
}

func TestIsTestPath(t *testing.T) {
	tests := map[string]bool{
		"internal/x/foo.go":      false,
		"internal/x/foo_test.go": true,
		"src/app.spec.ts":        true,
		"src/app.test.js":        true,
		"test/docker/run.sh":     true,
		"tests/e2e/a.py":         true,
		"test_helpers.py":        true,
		"cmd/main.go":            false,
	}
	for path, want := range tests {
		if got := isTestPath(path); got != want {
			t.Errorf("isTestPath(%q) = %v, want %v", path, got, want)
		}
	}
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestDiffScale_SizeSignalsReview(t *testing.T) {
	dir := t.TempDir()
	gitRun(t, dir, "init")
	gitRun(t, dir, "config", "user.email", "d@e.com")
	gitRun(t, dir, "config", "user.name", "d")
	os.WriteFile(filepath.Join(dir, "base.txt"), []byte("base\n"), 0o644)
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-m", "base")
	base := func() string {
		out, _ := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
		return string(out[:len(out)-1])
	}()

	// A small change does not require the additional scope decision.
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one line\n"), 0o644)
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-m", "small")
	if m, _, err := diffScale(dir, base, "HEAD"); err != nil || m.needsReview() || m.Files != 1 {
		t.Fatalf("small diff = %+v, %v", m, err)
	}

	// Many files trigger review; a _test.go file does not count toward the signal.
	for i := 0; i < 8; i++ {
		os.WriteFile(filepath.Join(dir, "f"+string(rune('a'+i))+".txt"), []byte("x\n"), 0o644)
	}
	os.WriteFile(filepath.Join(dir, "z_test.go"), []byte("package z\n"), 0o644)
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-m", "big")
	m, _, err := diffScale(dir, base, "HEAD")
	if err != nil || !m.needsReview() {
		t.Fatalf("big diff = %+v (err %v), want review", m, err)
	}
	if m.Files != 9 { // a.txt + 8 f*.txt; z_test.go excluded
		t.Errorf("non-test file count = %d, want 9 (test file excluded)", m.Files)
	}
}

func TestSetVerifyResultFail_IncrementsRounds(t *testing.T) {
	root := prepWorkspace(t)
	seedChange(t, root, "c", "verify")
	for i := 0; i < 2; i++ {
		if _, err := runOnto(t, "set", "verify-result", "c", "fail", "--dir", root); err != nil {
			t.Fatalf("set verify-result fail: %v", err)
		}
	}
	// pass must NOT increment.
	if _, err := runOnto(t, "set", "verify-result", "c", "pass", "--dir", root); err != nil {
		t.Fatal(err)
	}
	st, err := ontostate.LoadChange(filepath.Join(root, "docs", "changes", "c"))
	if err != nil {
		t.Fatal(err)
	}
	if st.Observed.VerifyRounds != 2 {
		t.Errorf("verify_rounds = %d, want 2 (each fail increments, pass does not)", st.Observed.VerifyRounds)
	}
}

func TestSetBuildPause_SetAndClear(t *testing.T) {
	root := prepWorkspace(t)
	seedChange(t, root, "c", "build")
	if _, err := runOnto(t, "set", "build-pause", "c", "plan-ready", "--dir", root); err != nil {
		t.Fatal(err)
	}
	load := func() ontostate.State {
		st, _ := ontostate.LoadChange(filepath.Join(root, "docs", "changes", "c"))
		return st
	}
	if load().BuildPause != "plan-ready" {
		t.Fatal("build-pause not set")
	}
	if _, err := runOnto(t, "set", "build-pause", "c", "clear", "--dir", root); err != nil {
		t.Fatal(err)
	}
	if load().BuildPause != "" {
		t.Error("build-pause clear did not empty the field")
	}
}

func TestScaleSetWaitsForOntoWorkspaceLock(t *testing.T) {
	root := prepWorkspace(t)
	seedChange(t, root, "c", "build")
	unlock, err := lockOnto(root)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	_, err = runOnto(t, "scale", "c", "--set", "--dir", root)
	if err == nil || !strings.Contains(err.Error(), "in progress") {
		t.Fatalf("scale --set while locked = %v, want lock error", err)
	}
}
