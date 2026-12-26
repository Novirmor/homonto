package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"github.com/Novirmor/homonto/internal/fsutil"
	"github.com/Novirmor/homonto/internal/writepoint"
)

func historyTree(l Layout, ref string) (map[string]string, error) {
	out, err := historyGit(l, "ls-tree", "-r", "-z", ref)
	if err != nil {
		return nil, err
	}
	files := make(map[string]string)
	for _, entry := range strings.Split(string(out), "\x00") {
		if entry == "" {
			continue
		}
		meta, path, ok := strings.Cut(entry, "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 {
			return nil, fmt.Errorf("workspace history: malformed Git tree")
		}
		if !ownedHistoryPath(path) && path != ownershipFile && path != ".gitignore" {
			continue
		}
		if fields[1] != "blob" || (fields[0] != "100644" && fields[0] != "100755") {
			return nil, fmt.Errorf("workspace history: unsupported tracked record %s", path)
		}
		files[path] = fields[0] + ":" + fields[2]
	}
	return files, nil
}

func historyHead(l Layout) (string, error) {
	out, err := historyGit(l, "rev-parse", "--verify", "HEAD")
	if err == nil {
		return strings.TrimSpace(string(out)), nil
	}
	// Only an unborn symbolic branch counts as no HEAD, not corrupt Git data.
	ref, symErr := historyGit(l, "symbolic-ref", "-q", "HEAD")
	if symErr == nil {
		_, refErr := historyGit(l, "show-ref", "--verify", "--quiet", strings.TrimSpace(string(ref)))
		var exit *exec.ExitError
		if errors.As(refErr, &exit) && exit.ExitCode() == 1 {
			return "", nil
		}
	}
	return "", err
}

// A clean index is mandatory at entry. Recovery alone may reuse staged paths,
// and only when their exact blobs match the journal; unrelated staging is never
// reset, stashed, or folded into a history commit.
func historyIndex(l Layout, pending map[string]string) error {
	for _, state := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge", "rebase-apply", "sequencer", "index.lock"} {
		if _, err := os.Lstat(filepath.Join(l.WorkflowRoot, ".git", state)); err == nil {
			return fmt.Errorf("workspace history: Git operation or index lock present: %s", state)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	unmerged, err := historyGit(l, "ls-files", "--unmerged", "-z")
	if err != nil {
		return err
	}
	if len(unmerged) != 0 {
		return fmt.Errorf("workspace history: index has unresolved conflicts")
	}
	out, err := historyGit(l, "diff", "--cached", "--name-only", "--no-renames", "-z")
	if err != nil {
		return err
	}
	for _, p := range strings.Split(string(out), "\x00") {
		if p == "" {
			continue
		}
		expected, ok := pending[p]
		if !ok {
			return fmt.Errorf("workspace history: index contains staged path %q; unstage it before checkpointing", p)
		}
		staged, err := historyGit(l, "ls-files", "--stage", "-z", "--", p)
		if err != nil {
			return err
		}
		if expected == "" && len(staged) == 0 {
			continue
		}
		meta, _, ok := strings.Cut(string(staged), "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 || fields[2] != "0" {
			return fmt.Errorf("workspace history: pending index differs at %q", p)
		}
		if fields[0]+":"+fields[1] != expected {
			return fmt.Errorf("workspace history: pending index differs at %q", p)
		}
	}
	return nil
}

func verifyHistoryFiles(l Layout, paths map[string]string) error {
	for p, expected := range paths {
		actual, err := historyFileHash(l, p)
		if err != nil {
			return err
		}
		if actual != expected {
			return fmt.Errorf("workspace history: pending record %q changed since checkpoint; restore its saved content before homonto workspace recover", p)
		}
	}
	return nil
}

func recordHistory(l Layout, paths map[string]string, message string, intents ...*historyJournal) error {
	var intent *historyJournal
	if len(intents) != 0 {
		intent = intents[0]
	}
	if len(paths) == 0 {
		if intent != nil {
			return writepoint.Remove(journalPath(l))
		}
		return nil
	}
	if strings.TrimSpace(message) == "" {
		return fmt.Errorf("workspace history: checkpoint message must not be empty")
	}
	if err := historyIndex(l, nil); err != nil {
		return err
	}
	base, err := historyHead(l)
	if err != nil {
		return err
	}
	if intent != nil && base != intent.Base {
		return fmt.Errorf("workspace history: HEAD moved from mutation intent base")
	}
	gitPaths, err := normalizedHistoryPaths(l, paths)
	if err != nil {
		return err
	}
	if err := historyIndex(l, nil); err != nil {
		return err
	}
	// A filesystem change can normalize back to HEAD. That is not a new
	// history event and must not create an empty commit.
	if base != "" {
		tree, err := historyTree(l, "HEAD")
		if err != nil {
			return err
		}
		for p, hash := range gitPaths {
			if tree[p] == hash {
				delete(paths, p)
				delete(gitPaths, p)
			}
		}
	}
	if len(paths) == 0 {
		if intent != nil {
			return writepoint.Remove(journalPath(l))
		}
		return nil
	}
	j := historyJournal{Version: 2, Base: base, Message: message, Paths: paths, GitPaths: gitPaths}
	if intent == nil {
		if err := noPendingHistory(l); err != nil {
			return err
		}
	}
	if err := writeHistoryJournal(l, j); err != nil {
		return err
	}
	return finishHistory(l, j)
}

func writeHistoryJournal(l Layout, j historyJournal) error {
	data, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteControlPlaneWithin(filepath.Join(l.WorkflowRoot, ".git"), journalPath(l), append(data, '\n'), 0o600)
}

func finishHistory(l Layout, j historyJournal) (err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("workspace history checkpoint pending; run homonto workspace recover: %w", err)
		}
	}()
	gitPaths, err := normalizedHistoryPaths(l, j.Paths)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(gitPaths, j.GitPaths) {
		return fmt.Errorf("workspace history: pending Git normalization changed; restore Git attributes/clean filter configuration before recovery")
	}
	if err := historyIndex(l, j.GitPaths); err != nil {
		return err
	}
	head, err := historyHead(l)
	if err != nil {
		return err
	}
	if head != j.Base {
		return fmt.Errorf("workspace history: HEAD moved from pending checkpoint base")
	}
	paths := make([]string, 0, len(j.Paths))
	for p, hash := range j.Paths {
		if hash == "" {
			staged, err := historyGit(l, "ls-files", "-z", "--", p)
			if err != nil {
				return err
			}
			if len(staged) == 0 {
				continue // Recovery of a deletion already removed from the index.
			}
		}
		paths = append(paths, p)
	}
	sort.Strings(paths)
	// NUL-separated literal pathspecs handle leading dashes, glob characters,
	// newlines and deletions without expanding a directory or shell expression.
	if len(paths) != 0 {
		writepoint.Before("git add", l.WorkflowRoot)
		cmd := historyGitCommand(l, "add", "--all", "--pathspec-from-file=-", "--pathspec-file-nul")
		cmd.Stdin = strings.NewReader(strings.Join(paths, "\x00") + "\x00")
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("git add: %s: %w", strings.TrimSpace(string(out)), err)
		}
	}
	if err := historyIndex(l, j.GitPaths); err != nil {
		return err
	}
	if err := verifyHistoryFiles(l, j.Paths); err != nil {
		return err
	}
	writepoint.Before("git commit", l.WorkflowRoot)
	if _, err := historyGit(l, "commit", "-m", j.Message); err != nil {
		return err
	}
	if err := verifyHistoryCommit(l, j); err != nil {
		return err
	}
	return writepoint.Remove(journalPath(l))
}

func verifyHistoryCommit(l Layout, j historyJournal) error {
	out, err := historyGit(l, "rev-list", "--parents", "-n", "1", "HEAD")
	if err != nil {
		return err
	}
	parents := strings.Fields(string(out))
	if (j.Base == "" && len(parents) != 1) || (j.Base != "" && (len(parents) != 2 || parents[1] != j.Base)) {
		return fmt.Errorf("workspace history: HEAD moved from pending checkpoint base")
	}
	out, err = historyGit(l, "diff-tree", "--root", "--no-commit-id", "--name-only", "--no-renames", "-r", "-z", "HEAD")
	if err != nil {
		return err
	}
	actual := make(map[string]string)
	tree, err := historyTree(l, "HEAD")
	if err != nil {
		return err
	}
	for _, p := range strings.Split(string(out), "\x00") {
		if p != "" {
			actual[p] = tree[p]
		}
	}
	if !reflect.DeepEqual(actual, j.GitPaths) {
		return fmt.Errorf("workspace history: committed paths or content differ from pending checkpoint")
	}
	return verifyHistoryFiles(l, j.Paths)
}

func historyIdentity(l Layout) error {
	for _, who := range []string{"GIT_AUTHOR_IDENT", "GIT_COMMITTER_IDENT"} {
		if _, err := historyGit(l, "var", who); err != nil {
			return fmt.Errorf("workspace history: configured Git author and committer identity required; configure your Git identity before initializing or mutating records: %w", err)
		}
	}
	return nil
}

func historyGitCommand(l Layout, args ...string) *exec.Cmd {
	args = append([]string{"--git-dir=" + filepath.Join(l.WorkflowRoot, ".git"), "--work-tree=" + l.WorkflowRoot, "-c", "user.useConfigOnly=true"}, args...)
	return historyCommand(l.ConfigRoot, args...)
}

func historyCommand(dir string, args ...string) *exec.Cmd {
	// Keep automatic maintenance inside the history operation's lifetime and
	// lock, without disabling maintenance or changing the user's Git config.
	args = append([]string{"-c", "maintenance.autoDetach=false", "-c", "gc.autoDetach=false"}, args...)
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	// Never let a caller's Git plumbing environment redirect writes to source
	// repositories or an alternate index. Identity/configuration remains intact.
	blocked := map[string]bool{"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_COMMON_DIR": true, "GIT_INDEX_FILE": true, "GIT_OBJECT_DIRECTORY": true, "GIT_ALTERNATE_OBJECT_DIRECTORIES": true, "GIT_PREFIX": true, "GIT_NAMESPACE": true, "GIT_LITERAL_PATHSPECS": true, "GIT_GLOB_PATHSPECS": true, "GIT_NOGLOB_PATHSPECS": true, "GIT_ICASE_PATHSPECS": true, "GIT_OPTIONAL_LOCKS": true}
	for _, v := range os.Environ() {
		key, _, _ := strings.Cut(v, "=")
		if !blocked[key] {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_LITERAL_PATHSPECS=1", "GIT_OPTIONAL_LOCKS=0")
	return cmd
}

func historyGit(l Layout, args ...string) ([]byte, error) {
	out, err := historyGitCommand(l, args...).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("git %s: %s: %w", args[0], strings.TrimSpace(string(out)), err)
	}
	return out, nil
}

func runHistoryGit(dir string, args ...string) ([]byte, error) {
	out, err := historyCommand(dir, args...).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("git %s: %s: %w", args[0], strings.TrimSpace(string(out)), err)
	}
	return out, nil
}
