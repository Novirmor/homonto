package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The examples walk each workflow once, end to end, through the real
// binaries' commands: the readable account of what onto and to do. The crash
// and model tests above check the same commands exhaustively.

func (w *workspace) ok(engine string, args ...string) string {
	w.t.Helper()
	code, out := w.run(engine, 0, args...)
	if code != 0 {
		w.t.Fatalf("%s %s: exit %d\n%s", engine, strings.Join(args, " "), code, out)
	}
	return out
}

func (w *workspace) refuses(engine string, args ...string) {
	w.t.Helper()
	if code, out := w.run(engine, 0, args...); code == 0 {
		w.t.Fatalf("%s %s must refuse\n%s", engine, strings.Join(args, " "), out)
	}
}

func (w *workspace) has(rel, text string) {
	w.t.Helper()
	data, err := os.ReadFile(filepath.Join(w.root, rel))
	if err != nil || !strings.Contains(string(data), text) {
		w.t.Fatalf("%s must contain %q: %v\n%s", rel, text, err, data)
	}
}

func (w *workspace) archived(tree, name string) string {
	w.t.Helper()
	dirs, _ := filepath.Glob(filepath.Join(w.root, "docs", tree, "archive", "*-"+name))
	if len(dirs) != 1 {
		w.t.Fatalf("want one archive of %s, found %v", name, dirs)
	}
	rel, _ := filepath.Rel(w.root, dirs[0])
	return rel
}

func (w *workspace) commit(message string) {
	w.t.Helper()
	w.git("add", "-A")
	w.git("commit", "-q", "--allow-empty", "-m", message)
}

func (w *workspace) integrate(name string) {
	w.t.Helper()
	w.git("checkout", "-q", "main")
	w.git("merge", "--no-ff", "-q", "-m", "merge change/"+name, "change/"+name)
	w.ok("onto", "complete-integration", name, "--receipt", "merge:"+w.git("rev-parse", "HEAD"))
	w.commit("record " + name + " integration")
}

func TestOntoExample(t *testing.T) {
	t.Parallel()
	w := newWorkspace(t, "onto")
	w.ok("onto", "init")
	for _, d := range []string{"changes", "specs", "adr", "guides"} {
		if info, err := os.Stat(filepath.Join(w.root, "docs", d)); err != nil || !info.IsDir() {
			t.Fatalf("onto init must create docs/%s: %v", d, err)
		}
	}
	w.commit("onto init")
	base := w.git("rev-parse", "HEAD")

	// A full change: every phase is gated on its artifacts and the user's
	// recorded decisions.
	w.ok("onto", "new", "feat-a")
	w.ok("onto", "set", "base-ref", "feat-a", base)
	w.ok("onto", "set", "base-branch", "feat-a", "main")
	a := "docs/changes/feat-a/"
	w.has(a+"onto-state.yaml", "phase: open")
	if _, err := os.Stat(filepath.Join(w.root, a, "tasks.md")); !os.IsNotExist(err) {
		t.Fatal("a full change derives tasks.md from its design; new must not create it")
	}
	w.refuses("onto", "advance", "feat-a") // the proposal is not approved yet
	w.ok("onto", "set", "proposal-approved", "feat-a", "approved")
	w.ok("onto", "advance", "feat-a")
	w.refuses("onto", "advance", "feat-a") // no design.md
	w.write(a+"design.md", "# Design\n")
	w.refuses("onto", "advance", "feat-a") // no tasks.md
	w.write(a+"tasks.md", "- [x] done\n")
	w.ok("onto", "set", "isolation", "feat-a", "branch")
	w.refuses("onto", "advance", "feat-a") // the approach is not confirmed
	w.ok("onto", "set", "approach-confirmed", "feat-a", "confirmed")
	w.ok("onto", "advance", "feat-a")
	w.has(a+"onto-state.yaml", "phase: build")
	w.write(a+"plan.md", "# Plan\n")
	w.ok("onto", "advance", "feat-a")
	w.write(a+"verification.md", "# Verification\nResult: fail\n")
	w.ok("onto", "set", "verify-result", "feat-a", "pass")
	w.commit("feat-a report")
	w.refuses("onto", "advance", "feat-a") // the report and the state disagree
	w.write(a+"verification.md", "# Verification\nResult: pass\n")
	w.commit("feat-a report passes")
	w.ok("onto", "advance", "feat-a")
	w.has(a+"onto-state.yaml", "phase: close")
	w.ok("onto", "set", "guides", "feat-a", "updated")
	w.ok("onto", "set", "integration", "feat-a", "merge")
	w.commit("feat-a close evidence")
	w.refuses("onto", "close", "feat-a") // the close is not confirmed
	w.ok("onto", "set", "close-confirmed", "feat-a", "confirmed")
	w.ok("onto", "merge-deltas", "feat-a")
	w.commit("feat-a enters close")

	// A change that depends on feat-a cannot close before feat-a does.
	w.ok("onto", "new", "feat-b")
	w.ok("onto", "set", "base-ref", "feat-b", base)
	w.ok("onto", "set", "base-branch", "feat-b", "main")
	b := "docs/changes/feat-b/"
	state, _ := os.ReadFile(filepath.Join(w.root, b, "onto-state.yaml"))
	w.write(b+"onto-state.yaml", strings.Replace(string(state), "phase: open", "phase: close", 1))
	w.ok("onto", "set", "deps", "feat-b", "--dep", "feat-a")
	w.ok("onto", "set", "verify-result", "feat-b", "pass")
	w.write(b+"verification.md", "# Verification\nResult: pass\n")
	w.write(b+"design.md", "# Design\nStatus: Confirmed\n")
	w.write(b+"tasks.md", "- [x] done\n")
	w.write(b+"plan.md", "# Plan\n")
	w.ok("onto", "set", "guides", "feat-b", "updated")
	w.ok("onto", "set", "integration", "feat-b", "merge")
	w.ok("onto", "set", "close-confirmed", "feat-b", "confirmed")
	w.ok("onto", "merge-deltas", "feat-b")
	w.commit("feat-b at close, depending on feat-a")
	w.refuses("onto", "close", "feat-b")

	// Close archives feat-a on its change branch; the merge is its receipt.
	w.git("checkout", "-q", "-b", "change/feat-a")
	w.ok("onto", "close", "feat-a")
	w.has(w.archived("changes", "feat-a")+"/onto-state.yaml", "archived: true")
	if _, err := os.Stat(filepath.Join(w.root, a)); !os.IsNotExist(err) {
		t.Fatal("close must move the change into the archive")
	}
	w.commit("archive feat-a")
	w.integrate("feat-a")
	w.git("checkout", "-q", "-b", "change/feat-b")
	w.ok("onto", "close", "feat-b")
	w.archived("changes", "feat-b")
	w.commit("archive feat-b")
	w.integrate("feat-b")

	w.ok("onto", "new", "fix")
	w.ok("onto", "set", "base-ref", "fix", base)
	w.ok("onto", "set", "base-branch", "fix", "main")
	w.write("docs/changes/fix/tasks.md", "- [x] reproduce\n- [x] fix\n")
	w.ok("onto", "set", "isolation", "fix", "branch")
	w.ok("onto", "set", "proposal-approved", "fix", "reviewed")
	w.ok("onto", "advance", "fix")
	w.write("docs/changes/fix/design.md", "Status: Confirmed\n")
	w.write("docs/changes/fix/plan.md", "Reproduce the bug, then fix it.\n")
	w.ok("onto", "set", "approach-confirmed", "fix", "reviewed")
	w.ok("onto", "advance", "fix")
	w.ok("onto", "advance", "fix")
	w.write("docs/changes/fix/verification.md", "# Verification\nResult: pass\n")
	w.ok("onto", "set", "verify-result", "fix", "pass")
	w.commit("fix verified")
	w.ok("onto", "advance", "fix")
	w.ok("onto", "set", "guides", "fix", "updated")
	w.ok("onto", "set", "integration", "fix", "merge")
	w.ok("onto", "set", "close-confirmed", "fix", "confirmed")
	w.ok("onto", "merge-deltas", "fix")
	w.commit("fix enters close")
	w.git("checkout", "-q", "-b", "change/fix")
	w.ok("onto", "close", "fix")
	w.archived("changes", "fix")
	w.commit("archive fix")
	w.integrate("fix")

	w.ok("onto", "doctor")
}

const checkedToPlan = "- [x] Update fixture\n  - Files: app.sh\n  - Change: update output\n  - Verify: run app.sh\nFinal Verify: check output\n"

func TestToExample(t *testing.T) {
	t.Parallel()
	w := newWorkspace(t, "to")
	w.ok("to", "init")
	w.commit("to init")

	w.ok("to", "new", "feat-a")
	a := "docs/tasks/feat-a/"
	w.has(a+"to-state.yaml", "phase: plan")
	w.refuses("to", "done", "feat-a", "--verified") // still at plan
	w.ok("to", "phase", "feat-a")
	w.refuses("to", "done", "feat-a")  // --verified is required
	w.refuses("to", "phase", "feat-a") // done is the only way on
	w.write(a+"plan.md", "# plan\n- [ ] step\n")
	if out := w.ok("to", "handoff", "feat-a"); !strings.Contains(out, "phase: do") {
		t.Fatalf("handoff must report the phase:\n%s", out)
	}
	w.refuses("to", "done", "feat-a", "--verified", "--evidence", "verify command passed")
	w.write(a+"plan.md", checkedToPlan)
	w.refuses("to", "done", "feat-a", "--verified")
	w.ok("to", "done", "feat-a", "--verified", "--evidence", "verify command passed")
	archive := w.archived("tasks", "feat-a")
	w.has(archive+"/to-state.yaml", "phase: done")
	w.has(archive+"/to-state.yaml", "verify command passed")
	w.refuses("to", "phase", "feat-a")
	w.ok("to", "new", "feat-a") // the name is free again
	w.ok("to", "abandon", "feat-a")
	w.commit("feat-a")

	// A change scoped to a declared repository cannot finish while that
	// repository has uncommitted work.
	svc := &workspace{t: t, root: t.TempDir(), home: w.home}
	svc.write("tracked", "baseline\n")
	svc.git("init", "-q", "-b", "main")
	svc.commit("init")
	config, _ := os.ReadFile(filepath.Join(w.root, "homonto.toml"))
	w.write("homonto.toml", string(config)+"\n[repos]\nservice = \""+svc.root+"\"\n")
	w.commit("declare service")
	w.ok("to", "new", "coordinated", "--repo", "service")
	w.has("docs/tasks/coordinated/to-state.yaml", "service")
	if _, err := os.Stat(filepath.Join(svc.root, "docs")); !os.IsNotExist(err) {
		t.Fatal("the records of a scoped change stay in the config repository")
	}
	w.ok("to", "phase", "coordinated")
	w.write("docs/tasks/coordinated/plan.md", checkedToPlan)
	w.commit("coordinated at do")
	svc.write("dirty", "dirty\n")
	w.refuses("to", "done", "coordinated", "--verified", "--evidence", "checks passed")
	svc.commit("clean")
	w.ok("to", "done", "coordinated", "--verified", "--evidence", "checks passed")
	w.commit("coordinated done")

	// Doctor reports a change stuck between its terminal state and its
	// archive, quietly when asked; done finishes the move.
	w.ok("to", "doctor")
	w.ok("to", "new", "feat-c")
	w.write("docs/tasks/feat-c/to-state.yaml", "change: feat-c\nphase: done\nverified: true\nfinished: \"2026-01-01\"\n")
	w.refuses("to", "doctor")
	if code, out := w.run("to", 0, "doctor", "--quiet"); code == 0 || out != "" {
		t.Fatalf("doctor --quiet must fail silently: exit %d, %q", code, out)
	}
	w.ok("to", "done", "feat-c", "--verified")
	w.archived("tasks", "feat-c")
	w.ok("to", "doctor")
	if out := strings.TrimSpace(w.ok("to", "status", "--json")); out != "[]" {
		t.Fatalf("nothing is active after every change finished: %s", out)
	}
}

// The h workflow installs no engine: onto and to refuse to start on it.
func TestEnginesNeedTheirOwnDeclaration(t *testing.T) {
	t.Parallel()
	w := newWorkspace(t)
	w.write("homonto.toml", "[workflows.h]\nsource = \"builtin:h\"\nscope = \"project\"\n")
	w.write(".homonto/catalog/skills/h-review-pr/SKILL.md", "installed\n")
	w.refuses("onto", "init")
	w.refuses("to", "init")
	if w.exists("docs") {
		t.Fatal("a refused init created records")
	}
}
