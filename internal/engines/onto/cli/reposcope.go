package ontocli

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Novirmor/homonto/internal/engines/onto/state"
	"github.com/Novirmor/homonto/internal/gitenv"
	"github.com/Novirmor/homonto/internal/workspace"
)

// scopedDirt is the live git audit for one repository participating in an
// onto change. Only legacy states include the implicit config repository.
type scopedDirt struct {
	Name    string      `json:"name"`
	Dir     string      `json:"dir"`
	Entries []dirtEntry `json:"entries"`
}

// scopeNames sorts the stored [repos] aliases and checks that each is still
// declared at the moment it is used.
// A missing or renamed alias is a close-gate failure, never silently omitted.
func scopeNames(root string, repos []string) ([]string, error) {
	names := append([]string(nil), repos...)
	sort.Strings(names)
	seen := map[string]bool{}
	for _, name := range names {
		if name == "" || seen[name] {
			return nil, fmt.Errorf("invalid cross-repo scope")
		}
		seen[name] = true
	}
	if len(names) == 0 {
		return names, nil
	}
	cfg, err := workspace.LoadRoot(root)
	if err != nil {
		return nil, fmt.Errorf("load declared repos: %w", err)
	}
	for _, name := range names {
		if _, ok := cfg.Repos[name]; !ok {
			return nil, fmt.Errorf("repo %q is no longer declared under [repos]", name)
		}
	}
	return names, nil
}

// State, not today's config schema, determines whether config Git is a source.
func stateSourceDirs(root string, st ontostate.State) (map[string]string, error) {
	if err := st.Validate(); err != nil {
		return nil, err
	}
	var authorities map[string]string
	if st.RepoMode == "legacy" && len(st.RepoBases) != 0 {
		l, err := workspace.LoadScopeRoot(root, st.Repos)
		if err != nil {
			return nil, err
		}
		if l.ExplicitRepos() {
			return nil, fmt.Errorf("source scope changed between legacy and explicit configuration; restore the recorded configuration before continuing")
		}
		authorities = l.Repos
		authorities[""] = l.ConfigRoot
	}
	dirs, err := workspace.SourceDirs(root, "onto", st.Change, st.Repos)
	if err != nil {
		return nil, err
	}
	if st.RepoMode != "explicit" {
		if _, ok := dirs[""]; !ok {
			dirs[""] = root
		}
	} else {
		delete(dirs, "")
	}
	if st.RepoMode == "" || (st.RepoMode == "legacy" && len(st.RepoBases) == 0) {
		return dirs, nil
	}
	for alias, dir := range dirs {
		base := st.RepoBases[alias]
		paths := []string{dir}
		if authorities != nil && authorities[alias] != dir {
			paths = append(paths, authorities[alias])
		}
		for _, path := range paths {
			identity, err := sourceIdentity(path)
			if err != nil || identity != base.GitCommonDir {
				return nil, fmt.Errorf("repository %s: Git identity does not match recorded base", entryDisplayName(alias))
			}
		}
		if base.BaseRef != "" {
			if _, err := resolveCommit(dir, base.BaseRef); err != nil {
				return nil, err
			}
			if err := isAncestor(dir, base.BaseRef, "HEAD"); err != nil {
				return nil, fmt.Errorf("repository %s: base_ref is not an ancestor of source HEAD: %w", alias, err)
			}
		}
		if base.BaseBranch != "" {
			if err := validateBranchName(dir, base.BaseBranch); err != nil {
				return nil, err
			}
			if _, err := resolveCommit(dir, "refs/heads/"+base.BaseBranch); err != nil {
				return nil, err
			}
		}
	}
	return dirs, nil
}

func sourceIdentity(dir string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitCmdTimeout)
	defer cancel()
	out, err := gitAt(ctx, dir, "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
	if err != nil {
		return "", fmt.Errorf("cannot identify source Git repository %s: %w", dir, err)
	}
	return filepath.EvalSymlinks(strings.TrimSpace(string(out)))
}

// A caller's Git environment must not redirect source or records authority.
func gitAt(ctx context.Context, dir string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = gitenv.Isolated()
	return cmd
}

func selectedSource(root string, st ontostate.State, alias string) (string, string, error) {
	dirs, err := stateSourceDirs(root, st)
	if err != nil {
		return "", "", err
	}
	if alias == "" && st.RepoMode == "explicit" {
		if len(st.Repos) != 1 {
			return "", "", fmt.Errorf("--repo is required for a multi-repository change")
		}
		alias = st.Repos[0]
	}
	dir, ok := dirs[alias]
	if !ok {
		return "", "", fmt.Errorf("repository %q is not in the change's scope", alias)
	}
	return alias, dir, nil
}

// stateWorktreeDirt audits every repository in the change's scope. Only the
// config repository keeps the change-artifact carve-out: another repository has
// no workflow tree, so every uncommitted path there blocks, including paths
// under a docs/changes/ of its own.
func stateWorktreeDirt(root string, st ontostate.State) ([]scopedDirt, error) {
	dirs, err := stateSourceDirs(root, st)
	if err != nil {
		return nil, err
	}
	return sourceDirt(root, st, dirs)
}

func sourceDirt(root string, st ontostate.State, dirs map[string]string) ([]scopedDirt, error) {
	names := make([]string, 0, len(dirs))
	for alias := range dirs {
		names = append(names, alias)
	}
	sort.Strings(names)
	out := make([]scopedDirt, 0, len(names))
	for _, alias := range names {
		dir := dirs[alias]
		entries, ok := worktreeDirt(dir, st.Change)
		if !ok {
			return nil, fmt.Errorf("cannot determine repository %q worktree state", entryDisplayName(alias))
		}
		// Only a real combined source/records tree has workflow exceptions.
		rel, combined := recordsGitPrefix(root, dir)
		for i := range entries {
			if alias == "" && st.RepoMode != "explicit" {
				continue
			}
			entries[i].Class = "source"
			if combined {
				prefix := filepath.ToSlash(filepath.Join(rel, "changes")) + "/"
				entries[i].Class = classifyDirt(entries[i].Path, prefix, prefix+st.Change+"/")
			}
			entries[i].BlocksClose = entries[i].Class != "change"
		}
		out = append(out, scopedDirt{Name: entryDisplayName(alias), Dir: dir, Entries: entries})
	}
	return out, nil
}

// scopedDirtGateError renders all close-blocking dirt with repository labels.
func scopedDirtGateError(repos []scopedDirt, change string) string {
	var lines []string
	for _, repo := range repos {
		for _, entry := range blockingDirt(repo.Entries) {
			lines = append(lines, fmt.Sprintf("  %s: %s %s", repo.Name, entry.Status, entry.Path))
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return fmt.Sprintf("%d uncommitted path(s) must be committed or stashed first:\n%s\nrun `onto dirt %s` for the full classified list", len(lines), strings.Join(lines, "\n"), change)
}
