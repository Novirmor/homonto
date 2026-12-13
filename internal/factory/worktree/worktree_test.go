package worktree

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func initRepo(t *testing.T) string {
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
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hello\n"), 0o644); err != nil {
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

func TestCreateDiffRemoveAndRetention(t *testing.T) {
	t.Parallel()
	repo := initRepo(t)
	base, err := CurrentBranch(repo)
	if err != nil {
		t.Fatal(err)
	}

	wt1, br1, err := Create(repo, "run-1", base)
	if err != nil {
		t.Fatal(err)
	}
	if br1 != "factory/run-1" {
		t.Fatalf("branch = %q", br1)
	}
	if HasChanges(wt1, base) {
		t.Fatal("fresh worktree should have no changes")
	}

	if err := os.WriteFile(filepath.Join(wt1, "README.md"), []byte("updated\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !HasChanges(wt1, base) {
		t.Fatal("modified worktree should report HasChanges=true")
	}
	diff, err := Diff(wt1, base)
	if err != nil || !strings.Contains(diff, "+updated") {
		t.Fatalf("Diff = %q, err=%v", diff, err)
	}

	wt2, br2, err := Create(repo, "run-2", base)
	if err != nil {
		t.Fatal(err)
	}

	pruned, err := PruneRetention(repo, []RunRef{
		{ID: "run-1", WorktreePath: wt1, Branch: br1, FinishedAt: time.Now().Add(-time.Hour)},
		{ID: "run-2", WorktreePath: wt2, Branch: br2, FinishedAt: time.Now()},
	}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(pruned) != 1 || pruned[0] != "run-1" {
		t.Fatalf("pruned = %v, want [run-1]", pruned)
	}
	if _, err := os.Stat(wt1); !os.IsNotExist(err) {
		t.Fatalf("wt1 should be removed, err=%v", err)
	}
	if _, err := os.Stat(wt2); err != nil {
		t.Fatalf("wt2 should be kept, err=%v", err)
	}

	// Dry-run draft PR returns synthetic URL.
	url, err := CreateDraftPR(context.Background(), wt2, br2, base, "Test PR", "Body", true)
	if err != nil || !strings.Contains(url, "dry-run") {
		t.Fatalf("CreateDraftPR dry-run = %q, err=%v", url, err)
	}
}

func TestNonGitFallback(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	wt, br, err := Create(dir, "run-x", "")
	if err != nil {
		t.Fatal(err)
	}
	if wt != dir || br != "" {
		t.Fatalf("got (%q, %q), want (%q, \"\")", wt, br, dir)
	}
}
