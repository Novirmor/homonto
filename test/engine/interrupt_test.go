package engine

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/writepoint"
)

func TestNewKeepsUnrelatedFilesDuringRecovery(t *testing.T) {
	t.Parallel()
	for engine, dir := range map[string]string{"to": "tasks", "onto": "changes"} {
		t.Run(engine, func(t *testing.T) {
			t.Parallel()
			w := newWorkspace(t, engine)
			w.ok(engine, "init")
			archive := "docs/" + dir + "/archive/2026-01-01-other/"
			content := "user content\n"
			pending := fmt.Sprintf(".homonto-write-%x-123.tmp", sha256.Sum256([]byte(content)))
			w.write(archive+".homonto-123", content)
			w.write(archive+pending, content)
			w.git("add", "-A")
			w.git("commit", "-qm", "archive")
			w.write(archive+".homonto-456", content)
			w.write(archive+"notes/"+pending, content)
			edited := strings.TrimSuffix(pending, "123.tmp") + "456.tmp"
			w.write(archive+edited, "edited after interruption")
			w.ok(engine, "new", "unrelated")
			w.has(archive+edited, "edited after interruption")
			for _, name := range []string{".homonto-123", ".homonto-456", pending, "notes/" + pending} {
				w.has(archive+name, content)
			}
		})
	}
}

// interrupt runs script to the end once, then once more for every write point
// of every command: that command stops there as a crash would, status must
// still read the records, the command is retried (it may refuse), and the
// rest of the script must succeed and end with the same records.
func interrupt(t *testing.T, setup func(*testing.T) *workspace, status step, script []step) {
	t.Helper()
	clean := setup(t)
	for _, s := range script {
		clean.do(s)
	}
	want := clean.records()
	for i, s := range script {
		if s.user != nil || s.covered {
			continue
		}
		t.Run(fmt.Sprintf("%02d %s", i, s), func(t *testing.T) {
			t.Parallel()
			interruptStep(t, setup, status, script, i, want)
		})
	}
}

func interruptStep(t *testing.T, setup func(*testing.T) *workspace, status step, script []step, i int, want string) {
	s := script[i]
	// Build the prefix once and restore it, at the same path because records
	// hold absolute paths, before each stop.
	w := setup(t)
	for _, before := range script[:i] {
		w.do(before)
	}
	saved := filepath.Join(t.TempDir(), "saved")
	if out, err := exec.Command("cp", "-a", w.root, saved).CombinedOutput(); err != nil {
		t.Fatalf("saving the workspace: %v\n%s", err, out)
	}
	for n := 1; ; n++ {
		if n > 1 {
			if err := os.RemoveAll(w.root); err != nil {
				t.Fatal(err)
			}
			if out, err := exec.Command("cp", "-a", saved, w.root).CombinedOutput(); err != nil {
				t.Fatalf("restoring the workspace: %v\n%s", err, out)
			}
		}
		code, out := w.run(s.engine, n, s.argv(w)...)
		if code != writepoint.ExitCode {
			if code != 0 {
				t.Errorf("with write point %d armed: exit %d\n%s", n, code, out)
			}
			return
		}
		at := strings.TrimSpace(out[strings.LastIndex(out, "writepoint "):])
		at = strings.ReplaceAll(at, w.root, "$ROOT")
		if code, out := w.run(status.engine, 0, status.args...); code != 0 {
			t.Errorf("stopped at %s: %s cannot read the records: exit %d\n%s", at, status, code, out)
			continue
		}
		_, retry := w.run(s.engine, 0, s.argv(w)...) // the retry may refuse; the rest decides
		failed := false
		for _, after := range script[i+1:] {
			if after.user != nil {
				after.user(w)
				continue
			}
			if code, out := w.run(after.engine, 0, after.argv(w)...); code != 0 {
				t.Errorf("stopped at %s: then %s fails: exit %d\n%s\n(the retry said: %s)", at, after, code, out, strings.TrimSpace(retry))
				failed = true
				break
			}
		}
		if failed {
			continue
		}
		if got := w.records(); got != want {
			t.Errorf("stopped at %s: the records differ from an uninterrupted run\n%s", at, firstDiff(want, got))
		}
		if strays := w.strays(); len(strays) > 0 {
			t.Errorf("stopped at %s: the temp files of an interrupted write remain: %v", at, strays)
		}
	}
}

func toWorkspace(t *testing.T) *workspace { return newWorkspace(t, "to") }

func TestToSurvivesACrashAtEveryWrite(t *testing.T) {
	t.Parallel()
	status := cmd("to", "status", "--json")
	t.Run("done", func(t *testing.T) {
		t.Parallel()
		interrupt(t, toWorkspace, status, []step{
			cmd("to", "new", "feat"),
			cmd("to", "phase", "feat"),
			file("docs/tasks/feat/plan.md", checkedToPlan),
			cmd("to", "done", "feat", "--verified", "--evidence", "tests pass"),
		})
	})
	t.Run("abandon", func(t *testing.T) {
		t.Parallel()
		interrupt(t, toWorkspace, status, []step{
			cmd("to", "new", "feat"),
			cmd("to", "abandon", "feat"),
		})
	})
}
