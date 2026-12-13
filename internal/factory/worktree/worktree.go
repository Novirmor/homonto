package worktree

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Novirmor/homonto/internal/factory/store"
)

const maxDiffBytes = 512 * 1024

// RunRef identifies a finished run for worktree retention pruning.
type RunRef struct {
	ID           string
	WorktreePath string
	Branch       string
	FinishedAt   time.Time
}

// IsGitRepo reports whether dir is inside a git repository.
func IsGitRepo(dir string) bool {
	cmd := exec.Command("git", "-C", dir, "rev-parse", "--is-inside-work-tree")
	out, err := cmd.Output()
	return err == nil && strings.TrimSpace(string(out)) == "true"
}

// CurrentBranch returns the current branch name (or HEAD commit if detached).
func CurrentBranch(dir string) (string, error) {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--abbrev-ref", "HEAD").Output()
	if err != nil {
		return "", err
	}
	b := strings.TrimSpace(string(out))
	if b == "HEAD" {
		out, err = exec.Command("git", "-C", dir, "rev-parse", "--short", "HEAD").Output()
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(out)), nil
	}
	return b, nil
}

// Create allocates an isolated git worktree for runID under
// <repoRoot>/.homonto/factory/worktrees/<runID>. Non-git directories fall back
// to running directly in repoRoot with an empty branch.
func Create(repoRoot, runID, baseBranch string) (wtPath, branch string, err error) {
	if err := store.ValidateID(runID); err != nil {
		return "", "", err
	}
	if !IsGitRepo(repoRoot) {
		return repoRoot, "", nil
	}
	if baseBranch == "" {
		baseBranch, err = CurrentBranch(repoRoot)
		if err != nil {
			baseBranch = "HEAD"
		}
	}
	wtPath = filepath.Join(repoRoot, ".homonto", "factory", "worktrees", runID)
	branch = "factory/" + runID
	if err := os.MkdirAll(filepath.Dir(wtPath), 0o755); err != nil {
		return "", "", err
	}
	// Clean any stale registration if directory was removed manually.
	_ = exec.Command("git", "-C", repoRoot, "worktree", "prune").Run()
	cmd := exec.Command("git", "-C", repoRoot, "worktree", "add", "-b", branch, wtPath, baseBranch)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", "", fmt.Errorf("worktree add: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return wtPath, branch, nil
}

// HasChanges reports whether worktreePath has uncommitted changes or commits
// ahead of baseBranch.
func HasChanges(worktreePath, baseBranch string) bool {
	if worktreePath == "" || !IsGitRepo(worktreePath) {
		return false
	}
	if out, err := exec.Command("git", "-C", worktreePath, "status", "--porcelain").Output(); err == nil && len(bytes.TrimSpace(out)) > 0 {
		return true
	}
	if baseBranch != "" {
		if err := exec.Command("git", "-C", worktreePath, "diff", "--quiet", baseBranch).Run(); err != nil {
			return true
		}
	}
	return false
}

// Diff returns a bounded unified diff (plus untracked files list) vs baseBranch.
func Diff(worktreePath, baseBranch string) (string, error) {
	if worktreePath == "" {
		return "", nil
	}
	if !IsGitRepo(worktreePath) {
		return "(no worktree — ran in non-git directory)\n", nil
	}
	args := []string{"-C", worktreePath, "diff"}
	if baseBranch != "" {
		args = append(args, baseBranch)
	}
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return "", fmt.Errorf("git diff: %w", err)
	}
	var buf bytes.Buffer
	buf.Write(out)

	untracked, _ := exec.Command("git", "-C", worktreePath, "ls-files", "--others", "--exclude-standard").Output()
	if trimmed := strings.TrimSpace(string(untracked)); trimmed != "" {
		if buf.Len() > 0 {
			buf.WriteByte('\n')
		}
		buf.WriteString("# Untracked files:\n")
		for _, f := range strings.Split(trimmed, "\n") {
			buf.WriteString("#   " + f + "\n")
		}
	}
	if buf.Len() > maxDiffBytes {
		b := buf.Bytes()[:maxDiffBytes]
		return string(b) + "\n\n... (diff truncated at 512 KiB)\n", nil
	}
	return buf.String(), nil
}

// DiffStat returns git diff --stat vs baseBranch.
func DiffStat(worktreePath, baseBranch string) (string, error) {
	if worktreePath == "" || !IsGitRepo(worktreePath) {
		return "", nil
	}
	args := []string{"-C", worktreePath, "diff", "--stat"}
	if baseBranch != "" {
		args = append(args, baseBranch)
	}
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// Remove deletes the worktree checkout and its factory branch.
func Remove(repoRoot, worktreePath, branch string) error {
	if worktreePath != "" && worktreePath != repoRoot {
		if err := exec.Command("git", "-C", repoRoot, "worktree", "remove", "--force", worktreePath).Run(); err != nil {
			_ = os.RemoveAll(worktreePath)
			_ = exec.Command("git", "-C", repoRoot, "worktree", "prune").Run()
		}
	}
	if branch != "" && strings.HasPrefix(branch, "factory/") {
		_ = exec.Command("git", "-C", repoRoot, "branch", "-D", branch).Run()
	}
	return nil
}

// PruneRetention removes the oldest finished worktrees beyond retention.
// retention <= 0 disables automatic pruning. Returns the pruned run IDs.
func PruneRetention(repoRoot string, finished []RunRef, retention int) ([]string, error) {
	if retention <= 0 || len(finished) <= retention {
		return nil, nil
	}
	sorted := append([]RunRef(nil), finished...)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].FinishedAt.After(sorted[j].FinishedAt)
	})
	var pruned []string
	for _, ref := range sorted[retention:] {
		if ref.WorktreePath == "" || ref.WorktreePath == repoRoot {
			continue
		}
		if _, err := os.Stat(ref.WorktreePath); errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err := Remove(repoRoot, ref.WorktreePath, ref.Branch); err == nil {
			pruned = append(pruned, ref.ID)
		}
	}
	return pruned, nil
}

// CreateDraftPR commits any uncommitted worktree changes, pushes the branch,
// and opens a draft PR via `gh pr create --draft`. It never merges.
func CreateDraftPR(ctx context.Context, worktreePath, branch, baseBranch, title, body string, dryRun bool) (string, error) {
	if worktreePath == "" || branch == "" {
		return "", errors.New("worktree and branch are required to create a PR")
	}
	if dryRun {
		return fmt.Sprintf("https://github.com/example/dry-run/pull/0#%s", branch), nil
	}
	if statusOut, err := exec.CommandContext(ctx, "git", "-C", worktreePath, "status", "--porcelain").Output(); err == nil && len(bytes.TrimSpace(statusOut)) > 0 {
		if out, err := exec.CommandContext(ctx, "git", "-C", worktreePath, "add", "-A").CombinedOutput(); err != nil {
			return "", fmt.Errorf("git add: %w: %s", err, strings.TrimSpace(string(out)))
		}
		msg := title
		if msg == "" {
			msg = "factory: " + branch
		}
		if out, err := exec.CommandContext(ctx, "git", "-C", worktreePath, "commit", "-m", msg).CombinedOutput(); err != nil {
			return "", fmt.Errorf("git commit: %w: %s", err, strings.TrimSpace(string(out)))
		}
	}
	if out, err := exec.CommandContext(ctx, "git", "-C", worktreePath, "push", "-u", "origin", branch).CombinedOutput(); err != nil {
		return "", fmt.Errorf("git push: %w: %s", err, strings.TrimSpace(string(out)))
	}
	args := []string{"pr", "create", "--draft", "--head", branch, "--title", title, "--body", body}
	if baseBranch != "" {
		args = append(args, "--base", baseBranch)
	}
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.Dir = worktreePath
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("gh pr create: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}
