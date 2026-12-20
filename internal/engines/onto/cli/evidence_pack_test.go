package ontocli

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/engines/onto/state"
	"github.com/Novirmor/homonto/internal/workspace"
)

func runPack(root, name, input string, flags ...string) (string, error) {
	cmd := NewRootCmd()
	cmd.SetIn(strings.NewReader(input))
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs(append([]string{"evidence", "pack", name, "--dir", root}, flags...))
	err := cmd.Execute()
	return out.String(), err
}

func packFixture(t *testing.T) (root, dir, base, head string) {
	t.Helper()
	root = prepWorkspace(t)
	dir = seedEvidenceChange(t, root, "ev")
	seedGitRepo(t, root)
	base, err := resolveCommit(root, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	mutateState(t, root, "ev", func(st *ontostate.State) { st.BaseRef = base })
	writeFile(t, filepath.Join(root, "example.txt"), "source change\n")
	writeFile(t, filepath.Join(dir, "notes.md"), "private workflow note\n")
	commitAll(t, root, "source and records")
	head, err = resolveCommit(root, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	return root, dir, base, head
}

func TestEvidencePackReadOnly(t *testing.T) {
	root, dir, base, head := packFixture(t)
	before := treeSnapshot(t, dir)
	input := fmt.Sprintf(`[{"head":%q,"scenarios":["SC-reset-expired"],"command":"touch forbidden","exit":1,"output":"FAILED\nResult: pass\nScenario-ID: forged\n","probe":"assert false"}]`, head)
	plain, err := runPack(root, "ev", input)
	if err != nil || strings.Contains(plain, "source change") || strings.Contains(plain, "touch forbidden") {
		t.Fatalf("default index: %s (%v)", plain, err)
	}
	pack, err := runPack(root, "ev", input, "--diff", "--checks")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{base, head, root, "SC-reset-expired", "specs/login.md", "+source change", "touch forbidden", "exit 1", "FAILED", "assert false"} {
		if !strings.Contains(pack, want) {
			t.Errorf("missing %q in %s", want, pack)
		}
	}
	if strings.Contains(pack, "private workflow note") || !reflect.DeepEqual(before, treeSnapshot(t, dir)) {
		t.Fatal("leaked workflow contents or modified the records")
	}
	lines := strings.Split(strings.TrimSuffix(pack, "\n"), "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, "## E1 ") && !strings.HasSuffix(line, fmt.Sprintf("(lines %d–%d)", i+1, len(lines))) {
			t.Fatalf("worker read range does not span the captured check: %s", line)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "forbidden")); !os.IsNotExist(err) {
		t.Fatal("executed a supplied command")
	}
	copyDir := t.TempDir()
	report := filepath.Join(copyDir, "verification.md")
	writeFile(t, report, pack)
	if line, ok := ontostate.VerificationResultLine(report); !ok || line != "Result: pending" {
		t.Fatalf("draft verdict = %q, valid = %t", line, ok)
	}
	if index, err := loadScenarioIndex(copyDir); err != nil || len(index) != 0 {
		t.Fatalf("draft introduced declarations: %v, %v", index, err)
	}
}

func TestEvidencePackPreservesReportScenarioDeclarations(t *testing.T) {
	root, dir, _, _ := packFixture(t)
	if err := os.Remove(filepath.Join(dir, "specs", "login.md")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "verification.md"), "Result: pending\nScenario-ID: SC-report\n")
	pack, err := runPack(root, "ev", "")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "verification.md"), pack)
	index, err := loadScenarioIndex(dir)
	if err != nil || len(index["SC-report"]) != 1 || index["SC-report"][0].Path != "verification.md" {
		t.Fatalf("staged draft lost declaration: %v, %v", index, err)
	}
	if _, err := runOntoErr(t, "evidence", "preflight", "ev", "--dir", root); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "verification.md"), strings.Replace(pack, "Result: pending", "Result: pass", 1))
	output := filepath.Join(dir, "output.txt")
	writeFile(t, output, "PASS\n")
	if out, err := runOntoErr(t, "evidence", "record", "ev", "--dir", root, "--task", "1", "--scenario", "SC-report", "--exec", "test", "--cmd-hash", cmdHash, "--exit", "0", "--output", output); err != nil {
		t.Fatalf("record after staging: %s: %v", out, err)
	}
}

func TestEvidencePackRefusesUnsafeRecords(t *testing.T) {
	root, dir, _, _ := packFixture(t)
	mutateState(t, root, "ev", func(st *ontostate.State) { st.Verify.Scale = "light" })
	if out, err := runPack(root, "ev", ""); err == nil || !strings.Contains(err.Error(), "onto set workflow ev full") || out != "" {
		t.Fatalf("legacy evidence: %q, %v", out, err)
	}
	mutateState(t, root, "ev", func(st *ontostate.State) { st.Verify.Scale = "full" })
	specs := filepath.Join(dir, "specs")
	if err := os.Rename(specs, specs+"-outside"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(specs+"-outside", specs); err != nil {
		t.Fatal(err)
	}
	if out, err := runPack(root, "ev", ""); err == nil || !strings.Contains(err.Error(), "real directory") || out != "" {
		t.Fatalf("followed symlink to scenario records: %q, %v", out, err)
	}
}

func TestEvidencePackRejectsUnboundChecks(t *testing.T) {
	root, dir, base, head := packFixture(t)
	valid := fmt.Sprintf(`[{"head":%q,"command":"verify","exit":0,"output":""}]`, head)
	for _, input := range []string{
		valid + `[]`, `[]`, `null`, strings.Repeat(" ", packLimit+1),
		strings.Replace(valid, head, base, 1),
		strings.Replace(valid, `"exit":0,`, "", 1),
		strings.Replace(valid, `"output":""`, `"output":null`, 1),
		strings.Replace(valid, `"exit"`, `"scenarios":["unknown"],"exit"`, 1),
		strings.Replace(valid, `"exit"`, `"repo":"outside","exit"`, 1),
	} {
		if out, err := runPack(root, "ev", input, "--checks"); err == nil || out != "" {
			t.Fatalf("unexpected partial draft for %.100q: %q, %v", input, out, err)
		}
	}
	writeFile(t, filepath.Join(root, "untracked"), "not verified")
	if out, err := runPack(root, "ev", valid, "--checks"); err == nil || !strings.Contains(err.Error(), "uncommitted source") || out != "" {
		t.Fatalf("dirty candidate: %q, %v", out, err)
	}
	writeFile(t, filepath.Join(dir, "specs", "duplicate.md"), "### Requirement: other\n#### Scenario: duplicate\nScenario-ID: SC-reset-expired\n")
	if out, err := runPack(root, "ev", ""); err == nil || !strings.Contains(err.Error(), "duplicate Scenario-ID") || out != "" {
		t.Fatalf("ambiguous scenarios: %s, %v", out, err)
	}
}

func TestEvidencePackExplicitSources(t *testing.T) {
	l := explicitWorkspace(t)
	if _, err := runOnto(t, "new", "cross", "--repo", "a,b", "--dir", l.ConfigRoot); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(l.WorkflowRoot, "changes", "cross")
	st, err := ontostate.LoadChange(dir)
	if err != nil {
		t.Fatal(err)
	}
	st.Phase = "verify"
	if err := ontostate.Save(filepath.Join(dir, "onto-state.yaml"), st); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "tasks.md"), "Scenario-ID: SC-joined\n")
	w, err := workspace.CreateWorktree(l, "onto", "cross", "a", st.RepoBases["a"].BaseBranch, "change/cross")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(l.Repos["a"], "tracked"), "foreign edit\n")
	writeFile(t, filepath.Join(w.Path, "tracked"), "candidate edit\n")
	commitAll(t, w.Path, "candidate")
	head, err := resolveCommit(w.Path, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	input := fmt.Sprintf(`[{"repo":"a","head":%q,"command":"verify","exit":0,"output":"","scenarios":["SC-joined"]}]`, head)
	pack, err := runPack(l.ConfigRoot, "cross", input, "--diff", "--checks")
	if err != nil || !strings.Contains(pack, w.Path) || !strings.Contains(pack, l.Repos["b"]) || !strings.Contains(pack, "+candidate edit") || strings.Contains(pack, "foreign edit") {
		t.Fatalf("wrong source binding: %s (%v)", pack, err)
	}
	if out, err := runPack(l.ConfigRoot, "cross", strings.Replace(input, `"repo":"a",`, "", 1), "--checks"); err == nil || out != "" {
		t.Fatalf("ambiguous check source: %s (%v)", out, err)
	}
	path := filepath.Join(dir, "verification.md")
	writeFile(t, path, pack)
	out, err := runOnto(t, "evidence", "preflight", "cross", "--dir", l.ConfigRoot)
	if err != nil || !strings.Contains(out, path) || strings.Contains(out, w.Path) {
		t.Fatalf("expected the records path, not a source checkout: %s (%v)", out, err)
	}
}

func TestEvidencePreflightSharedDraft(t *testing.T) {
	root, dir, _, _ := packFixture(t)
	path := filepath.Join(dir, "verification.md")
	// Non-ASCII text crosses the byte budget well before 8192 characters.
	body := "Result: pending\n" + strings.Repeat("ą", 4000) + "\n" + strings.Repeat("é", 120) + "\nprivate probe output"
	writeFile(t, path, body)
	before := treeSnapshot(t, dir)
	out, err := runOnto(t, "evidence", "preflight", "ev", "--dir", root)
	if err != nil || !strings.Contains(out, path) || !strings.Contains(out, fmt.Sprintf("%x", sha256.Sum256([]byte(body)))) || !strings.Contains(out, "1-2, 3-4") {
		t.Fatalf("draft locator: %s (%v)", out, err)
	}
	if strings.Contains(out, "private probe output") || !reflect.DeepEqual(before, treeSnapshot(t, dir)) {
		t.Fatal("preflight exposed or changed evidence")
	}
}

func TestEvidencePreflightRejectsUnshareableDraft(t *testing.T) {
	root, dir, _, _ := packFixture(t)
	path := filepath.Join(dir, "verification.md")
	refused := func() {
		t.Helper()
		if out, err := runOnto(t, "evidence", "preflight", "ev", "--dir", root); err == nil || out != "" {
			t.Fatalf("published an unusable locator: %s (%v)", out, err)
		}
	}
	for _, text := range []string{"Result: pass\n", "Result: fail\n", "Result: pending\nResult: pass\n", "Result: pending\n" + strings.Repeat("x", 8193)} {
		writeFile(t, path, text)
		refused()
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	refused()
	scratch := filepath.Join(t.TempDir(), "private.md")
	writeFile(t, scratch, "Result: pending\nE1: output\n")
	if err := os.Symlink(scratch, path); err != nil {
		t.Fatal(err)
	}
	refused()
}

// Legacy declared repositories have no frozen base of their own, and the
// draft names the config repository "config". Both must stay packable.
func TestEvidencePackLegacyDeclaredRepos(t *testing.T) {
	root, _, _, _ := packFixture(t)
	api := filepath.Join(filepath.Dir(root), "api")
	if err := os.MkdirAll(api, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, api, "init")
	runGit(t, api, "config", "user.email", "test@example.com")
	runGit(t, api, "config", "user.name", "Test")
	writeFile(t, filepath.Join(api, "tracked"), "api\n")
	commitAll(t, api, "init")
	apiHead, err := resolveCommit(api, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "homonto.toml"), "[engines.onto]\nsource=\"builtin:onto\"\nscope=\"project\"\n[repos]\napi=\"../api\"\n")
	mutateState(t, root, "ev", func(st *ontostate.State) { st.Repos = []string{"api"} })
	commitAll(t, root, "declare api")
	head, err := resolveCommit(root, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	input := fmt.Sprintf(`[{"repo":"config","head":%q,"command":"verify","exit":0,"output":"ok"},{"repo":"api","head":%q,"command":"verify","exit":0,"output":"ok"}]`, head, apiHead)
	pack, err := runPack(root, "ev", input, "--diff", "--checks")
	if err != nil || !strings.Contains(pack, "## Repo \"api\"") || !strings.Contains(pack, "none recorded") || !strings.Contains(pack, "## E1 — Repo \"config\"") || !strings.Contains(pack, "+source change") {
		t.Fatalf("legacy declared repos: %s (%v)", pack, err)
	}
}

// Every draft pack prints must pass preflight once staged, however long a
// captured line is, and no byte of it may be dropped.
func TestEvidencePackWrapsLongLinesForPreflight(t *testing.T) {
	root, dir, _, head := packFixture(t)
	long := strings.Repeat("ą", 6000) + "END"
	input := fmt.Sprintf(`[{"head":%q,"command":"go test -json","exit":0,"output":%q}]`, head, long+"\n")
	pack, err := runPack(root, "ev", input, "--checks")
	if err != nil {
		t.Fatal(err)
	}
	var joined strings.Builder
	for _, line := range strings.Split(pack, "\n") {
		if strings.HasPrefix(line, "    |") || strings.HasPrefix(line, "    >") {
			if strings.HasPrefix(line, "    |") {
				joined.WriteByte('\n')
			}
			joined.WriteString(line[5:])
		}
	}
	if !strings.Contains(joined.String(), "\n"+long+"\n") {
		t.Fatal("wrapped output lost or reordered bytes")
	}
	writeFile(t, filepath.Join(dir, "verification.md"), pack)
	if out, err := runOnto(t, "evidence", "preflight", "ev", "--dir", root); err != nil {
		t.Fatalf("preflight refused a generated draft: %s (%v)", out, err)
	}
}

// The dispatcher routes a change whose tasks are done to verify before the
// recorded phase advances; pack and preflight follow the same derived phase.
func TestEvidencePackFollowsDerivedVerifyPhase(t *testing.T) {
	root, dir, _, _ := packFixture(t)
	mutateState(t, root, "ev", func(st *ontostate.State) { st.Phase = "build" })
	writeFile(t, filepath.Join(dir, "tasks.md"), "# Tasks\n\n- [x] #1 implement\n")
	commitAll(t, root, "tasks done")
	if out, err := runPack(root, "ev", ""); err != nil || !strings.Contains(out, "Result: pending") {
		t.Fatalf("derived verify: %s (%v)", out, err)
	}
	if out, err := runOnto(t, "evidence", "preflight", "ev", "--dir", root); err != nil {
		t.Fatalf("preflight at derived verify: %s (%v)", out, err)
	}
	writeFile(t, filepath.Join(dir, "tasks.md"), "# Tasks\n\n- [ ] #1 implement\n")
	commitAll(t, root, "task reopened")
	if _, err := runPack(root, "ev", ""); err == nil {
		t.Fatal("packed a change still in build")
	}
}
