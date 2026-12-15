package engine

import "testing"

func ontoWorkspace(t *testing.T) *workspace { return newWorkspace(t, "onto") }

func head(w *workspace) []string { return []string{w.git("rev-parse", "HEAD")} }

// ontoFull takes one full-workflow change from new to an integrated archive.
func ontoFull(name string) []step {
	dir := "docs/changes/" + name + "/"
	return []step{
		cmd("onto", "new", name),
		{engine: "onto", args: []string{"set", "base-ref", name}, argsOf: head},
		same(cmd("onto", "set", "base-branch", name, "main")),
		same(cmd("onto", "set", "proposal-approved", name, "approved")),
		cmd("onto", "advance", name),
		file(dir+"design.md", "# Design\n"),
		file(dir+"tasks.md", "- [x] done\n"),
		same(cmd("onto", "set", "isolation", name, "branch")),
		same(cmd("onto", "set", "approach-confirmed", name, "confirmed")),
		cmd("onto", "advance", name),
		file(dir+"plan.md", "# Plan\n"),
		cmd("onto", "advance", name),
		file(dir+"verification.md", "# Verification\nResult: pass\n"),
		commit(name + " artifacts"),
		cmd("onto", "set", "verify-result", name, "pass"),
		commit(name + " verified"),
		cmd("onto", "advance", name),
		same(cmd("onto", "set", "guides", name, "updated")),
		same(cmd("onto", "set", "integration", name, "merge")),
		same(cmd("onto", "set", "close-confirmed", name, "confirmed")),
		cmd("onto", "merge-deltas", name),
		commit(name + " enters close"),
		user(func(w *workspace) { w.git("checkout", "-q", "-b", "change/"+name) }),
		cmd("onto", "close", name),
		commit("archive " + name),
		user(func(w *workspace) {
			w.git("checkout", "-q", "main")
			w.git("merge", "--no-ff", "-q", "-m", "merge change/"+name, "change/"+name)
		}),
		{engine: "onto", args: []string{"complete-integration", name, "--receipt"}, argsOf: func(w *workspace) []string {
			return []string{"merge:" + w.git("rev-parse", "HEAD")}
		}},
		commit("record " + name + " integration"),
	}
}

func TestOntoSurvivesACrashAtEveryWrite(t *testing.T) {
	t.Parallel()
	script := append([]step{cmd("onto", "init"), commit("onto init")}, ontoFull("feat")...)
	interrupt(t, ontoWorkspace, cmd("onto", "status"), script)
}

// ontoLight takes one light (preset) change from new to an integrated archive.
func ontoLight(name string) []step {
	dir := "docs/changes/" + name + "/"
	return []step{
		cmd("onto", "new", name, "--workflow", "light"),
		{covered: true, engine: "onto", args: []string{"set", "base-ref", name}, argsOf: head},
		same(cmd("onto", "set", "base-branch", name, "main")),
		file(dir+"tasks.md", "- [x] reproduce\n- [x] fix\n"),
		same(cmd("onto", "set", "isolation", name, "branch")),
		cmd("onto", "advance", name, "--to", "build"),
		same(cmd("onto", "advance", name)),
		file(dir+"verification.md", "# Verification\nResult: pass\n"),
		same(cmd("onto", "set", "verify-result", name, "pass")),
		commit(name + " verified"),
		same(cmd("onto", "advance", name)),
		same(cmd("onto", "set", "integration", name, "merge")),
		same(cmd("onto", "set", "close-confirmed", name, "confirmed")),
		same(cmd("onto", "merge-deltas", name)),
		commit(name + " enters close"),
		user(func(w *workspace) { w.git("checkout", "-q", "-b", "change/"+name) }),
		same(cmd("onto", "close", name)),
		commit("archive " + name),
		user(func(w *workspace) {
			w.git("checkout", "-q", "main")
			w.git("merge", "--no-ff", "-q", "-m", "merge change/"+name, "change/"+name)
		}),
		{covered: true, engine: "onto", args: []string{"complete-integration", name, "--receipt"}, argsOf: func(w *workspace) []string {
			return []string{"merge:" + w.git("rev-parse", "HEAD")}
		}},
		commit("record " + name + " integration"),
	}
}

func TestOntoLightSurvivesACrashAtEveryWrite(t *testing.T) {
	t.Parallel()
	script := append([]step{cmd("onto", "init"), commit("onto init")}, ontoLight("fix")...)
	interrupt(t, ontoWorkspace, cmd("onto", "status"), script)
}

func TestOntoAbandonSurvivesACrashAtEveryWrite(t *testing.T) {
	t.Parallel()
	interrupt(t, ontoWorkspace, cmd("onto", "status"), []step{
		cmd("onto", "init"),
		commit("onto init"),
		cmd("onto", "new", "feat"),
		cmd("onto", "abandon", "feat"),
	})
}

// Conversion between the engines moves a change across trees: a crash in
// the middle must never leave it in both, or in neither.
func TestConversionSurvivesACrashAtEveryWrite(t *testing.T) {
	t.Parallel()
	both := func(t *testing.T) *workspace { return newWorkspace(t, "onto", "to") }
	interrupt(t, both, cmd("to", "status", "--json"), []step{
		cmd("onto", "init"),
		commit("onto init"),
		cmd("to", "new", "feat"),
		cmd("to", "phase", "feat"),
		file("docs/tasks/feat/plan.md", checkedToPlan),
		commit("feat planned"),
		cmd("to", "promote", "feat", "--yes"),
		commit("feat promoted"),
		cmd("onto", "demote", "feat", "--yes"),
		commit("feat demoted"),
		cmd("to", "done", "feat", "--verified", "--evidence", "tests pass"),
	})
}
