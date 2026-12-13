package scheduler

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/Novirmor/homonto/internal/factory/runner"
	"github.com/Novirmor/homonto/internal/factory/store"
)

func initGitProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "user.email", "test@example.com"},
		{"config", "user.name", "Test"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("init\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"add", "README.md"},
		{"commit", "-q", "-m", "init"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	return dir
}

func waitTerminal(t *testing.T, sched *Scheduler, projID, runID string) store.RunRecord {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		r, ok, err := sched.GetRun(projID, runID)
		if err == nil && ok && r.Status.IsTerminal() {
			return r
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for run %s", runID)
	return store.RunRecord{}
}

func TestSchedulerDryRunAndVariantsPick(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	reg, err := store.OpenRegistry(filepath.Join(root, "factory.json"))
	if err != nil {
		t.Fatal(err)
	}
	projDir := initGitProject(t)
	entry, err := reg.Register(projDir)
	if err != nil {
		t.Fatal(err)
	}

	sched := New(reg, runner.DefaultRegistry(), Options{DryRun: true, MaxParallel: 2})
	defer func() { _ = sched.Shutdown(context.Background()) }()

	runs, err := sched.Submit(SubmitRequest{
		ProjectID: entry.ID,
		Task:      "Add --json flag",
		Workflow:  "quick",
		Runner:    "mock",
		Variants:  2,
		DryRun:    true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[0].GroupID == "" || runs[0].GroupID != runs[1].GroupID {
		t.Fatalf("expected 2 grouped variants, got %+v", runs)
	}

	r1 := waitTerminal(t, sched, entry.ID, runs[0].ID)
	r2 := waitTerminal(t, sched, entry.ID, runs[1].ID)
	if r1.Status != store.StatusReview || r2.Status != store.StatusReview {
		t.Fatalf("expected both variants in review (has dry-run diff), got %s / %s", r1.Status, r2.Status)
	}

	winner, err := sched.PickVariant(entry.ID, r1.GroupID, r1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if winner.ID != r1.ID {
		t.Fatalf("winner = %q, want %q", winner.ID, r1.ID)
	}
	loser, _, _ := sched.GetRun(entry.ID, r2.ID)
	if !loser.Archived || loser.WorktreePath != "" {
		t.Fatalf("loser should be archived and worktree removed: %+v", loser)
	}
}

func TestSchedulerRetryLoopAndRecovery(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	reg, err := store.OpenRegistry(filepath.Join(root, "factory.json"))
	if err != nil {
		t.Fatal(err)
	}
	projDir := initGitProject(t)
	wfDir := filepath.Join(projDir, ".homonto", "factory", "workflows")
	if err := os.MkdirAll(wfDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// check step fails once (until marker file exists), then passes on retry.
	wfYAML := `
name: retry-test
steps:
  - id: fix
    prompt: "fix"
  - id: check
    command: "test -f .passed || (touch .passed && exit 1)"
    onFail:
      retry: fix
      max: 2
`
	if err := os.WriteFile(filepath.Join(wfDir, "retry-test.yaml"), []byte(wfYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	entry, err := reg.Register(projDir)
	if err != nil {
		t.Fatal(err)
	}

	sched := New(reg, runner.DefaultRegistry(), Options{DryRun: true, MaxParallel: 1})
	defer func() { _ = sched.Shutdown(context.Background()) }()

	runs, err := sched.Submit(SubmitRequest{
		ProjectID: entry.ID,
		Task:      "Retry task",
		Workflow:  "retry-test",
		Runner:    "mock",
	})
	if err != nil {
		t.Fatal(err)
	}
	done := waitTerminal(t, sched, entry.ID, runs[0].ID)
	if done.Status != store.StatusReview && done.Status != store.StatusDone {
		t.Fatalf("expected retry workflow to succeed, got %s: %s", done.Status, done.Error)
	}
	if done.Steps[0].Attempts != 2 || done.Steps[1].Attempts != 2 {
		t.Fatalf("expected 2 attempts on both steps, got %+v", done.Steps)
	}
}
