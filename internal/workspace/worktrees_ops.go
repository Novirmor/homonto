package workspace

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/Novirmor/homonto/internal/writepoint"
)

func CreateWorktree(l Layout, workflow, change, repo, base, branch string) (Worktree, error) {
	return createWorktree(context.Background(), l, workflow, change, repo, base, branch, "execution", "", false)
}

// AnchoredWorktree allocates an execution checkout at the state's recorded
// base commit, integrating into its recorded local branch. Unlike an explicit
// base, the branch may have moved on since the change began; it must still
// contain the recorded commit.
func AnchoredWorktree(ctx context.Context, l Layout, workflow, change, repo, branch string) (Worktree, error) {
	return createWorktree(ctx, l, workflow, change, repo, "", branch, "execution", "", true)
}

// ReceiverWorktree allocates a clean checkout attached to the recorded local
// integration target. It never switches, cleans, or adopts another checkout.
// A target checked out elsewhere is a blocker, not permission to force it free.
// Terminal/archived recovery uses the registered generation, or one unambiguous
// archived state when no binding remains. Execution creation stays active-only.
// An optional state ID selects an ambiguous archive but cannot override bindings.
func ReceiverWorktree(l Layout, workflow, change, repo string, stateID ...string) (Worktree, error) {
	if len(stateID) > 1 {
		return Worktree{}, fmt.Errorf("worktree: receiver accepts at most one state ID")
	}
	identity := ""
	if len(stateID) == 1 {
		identity = stateID[0]
	}
	if identity != "" && !strings.HasPrefix(identity, "id:") && !strings.HasPrefix(identity, "legacy:") {
		identity = "id:" + identity
	}
	return createWorktree(context.Background(), l, workflow, change, repo, "", "", "receiver", identity, false)
}

func createWorktree(ctx context.Context, l Layout, workflow, change, repo, base, branch, role, identity string, anchored bool) (Worktree, error) {
	var w Worktree
	if err := checkWorktreeNames(workflow, change); err != nil {
		return w, err
	}
	authority, err := worktreeAuthority(l, repo)
	if err != nil {
		return w, err
	}
	parent, err := worktreeParent(l)
	if err != nil {
		return w, err
	}
	releaseLifecycle, err := lockBindingLifecycle(l, workflow)
	if err != nil {
		return w, err
	}
	defer releaseLifecycle()
	r, err := readWorktreeRegistry(l)
	if err != nil {
		return w, err
	}
	s, err := selectedWorktreeState(l, r, workflow, change, repo, role, identity)
	if err != nil {
		return w, err
	}
	if anchored {
		anchor := s.RepoBases[repo]
		if anchor.BaseRef == "" || anchor.BaseBranch == "" {
			return w, fmt.Errorf("worktree: repository %q has no recorded base commit and branch in state %s/%s", repo, workflow, change)
		}
		base = anchor.BaseRef
	}
	if role != "receiver" && (base == "" || strings.HasPrefix(base, "-") || branch == "" || strings.HasPrefix(branch, "-")) {
		return w, fmt.Errorf("worktree: explicit --base REF and --branch NAME are required")
	}
	if role != "receiver" {
		if _, err := worktreeGit(ctx, authority, "check-ref-format", "refs/heads/"+branch); err != nil {
			return w, err
		}
	}
	common, err := worktreeCommon(ctx, authority)
	if err != nil {
		return w, err
	}
	if err := s.checkAuthority(l, repo, common); err != nil {
		return w, err
	}
	bindings, err := validatedBindings(ctx, l, r, workflow, change, repo)
	if err != nil {
		return w, err
	}
	if existing := bindings.forRole(role); existing != nil {
		return reuseWorktree(ctx, *existing, base, branch)
	}
	if role == "receiver" {
		base, branch, err = receiverBase(s, repo, bindings)
		if err != nil {
			return w, err
		}
		if _, err := worktreeGit(ctx, authority, "check-ref-format", "refs/heads/"+branch); err != nil {
			return w, err
		}
	}
	w = Worktree{
		Role: role, Workflow: workflow, Change: change, Repo: repo, StateID: s.identity,
		WorkflowRoot: filepath.Dir(worktreeStatesDir(l, workflow)), Parent: parent,
		CommonDir: common, Branch: branch, BaseRef: base,
	}
	if err := w.resolveIntegrationBase(ctx, authority, s, anchored, bindings); err != nil {
		return Worktree{}, err
	}
	return allocateWorktree(ctx, l, authority, w)
}

func selectedWorktreeState(l Layout, r worktreeRegistry, workflow, change, repo, role, identity string) (worktreeState, error) {
	for _, existing := range r.Entries {
		if existing.Workflow == workflow && existing.Change == change {
			if identity != "" && identity != existing.StateID {
				return worktreeState{}, fmt.Errorf("worktree: ownership: bindings for %s/%s disagree on state identity", workflow, change)
			}
			identity = existing.StateID
		}
	}
	s, err := bindingState(l, workflow, change, identity, role != "receiver")
	if err != nil {
		return worktreeState{}, err
	}
	aliases, err := worktreeAliases(l, s.Repos)
	if err != nil {
		return worktreeState{}, err
	}
	if !slices.Contains(aliases, repo) {
		return worktreeState{}, fmt.Errorf("worktree: repository %q is not selected by state %s/%s", repo, workflow, change)
	}
	return s, nil
}

type repoBindings struct {
	execution, receiver *Worktree
	target, commit      string
}

func (b repoBindings) forRole(role string) *Worktree {
	if role == "receiver" {
		return b.receiver
	}
	return b.execution
}

// Verify both roles before reusing either one.
func validatedBindings(ctx context.Context, l Layout, r worktreeRegistry, workflow, change, repo string) (repoBindings, error) {
	var bindings repoBindings
	for _, existing := range r.Entries {
		if existing.Workflow != workflow || existing.Change != change || existing.Repo != repo {
			continue
		}
		if err := validateWorktree(ctx, l, existing); err != nil {
			return repoBindings{}, err
		}
		if bindings.target != "" && (bindings.target != existing.BaseTarget || bindings.commit != existing.BaseCommit) {
			return repoBindings{}, fmt.Errorf("worktree: ownership: execution and receiver bindings disagree on integration base")
		}
		bindings.target, bindings.commit = existing.BaseTarget, existing.BaseCommit
		if existing.Role == "receiver" {
			bindings.receiver = &existing
		} else {
			bindings.execution = &existing
		}
	}
	return bindings, nil
}

func reuseWorktree(ctx context.Context, existing Worktree, base, branch string) (Worktree, error) {
	if existing.Role == "receiver" {
		if err := cleanWorktree(ctx, existing.Path); err != nil {
			return Worktree{}, err
		}
	} else if existing.BaseRef != base || existing.Branch != branch {
		return Worktree{}, fmt.Errorf("worktree: ownership: binding already exists with a different base or branch")
	}
	return existing, nil
}

func receiverBase(s worktreeState, repo string, bindings repoBindings) (string, string, error) {
	anchor := s.RepoBases[repo]
	if anchor.BaseRef != "" && anchor.BaseBranch != "" {
		return anchor.BaseRef, anchor.BaseBranch, nil
	}
	if existing := bindings.execution; existing != nil {
		if branch, ok := strings.CutPrefix(existing.BaseTarget, "refs/heads/"); ok && branch != "" && existing.BaseCommit != "" {
			return existing.BaseCommit, branch, nil
		}
	}
	return "", "", fmt.Errorf("worktree: receiver requires a recorded local base target and commit; no default branch is guessed")
}

func (w *Worktree) resolveIntegrationBase(ctx context.Context, authority string, s worktreeState, anchored bool, bindings repoBindings) error {
	base, branch, repo := w.BaseRef, w.Branch, w.Repo
	commit, err := worktreeGit(ctx, authority, "rev-parse", "--verify", "--end-of-options", base+"^{commit}")
	if err != nil {
		return err
	}
	// Resolve HEAD in the authority, never later in the execution checkout.
	// Revision expressions/immutable objects integrate only into that commit.
	target, targetErr := worktreeGit(ctx, authority, "rev-parse", "--symbolic-full-name", "--verify", "--end-of-options", base)
	if targetErr != nil || !strings.HasPrefix(target, "refs/") || strings.ContainsAny(target, "\r\n") {
		target = commit
	}
	if anchored {
		target = "refs/heads/" + s.RepoBases[repo].BaseBranch
		if _, err := worktreeGit(ctx, authority, "merge-base", "--is-ancestor", commit, target); err != nil {
			return fmt.Errorf("worktree: integration target %s no longer contains the recorded base %s: %w", target, commit, err)
		}
	}
	if w.Role == "receiver" {
		target = "refs/heads/" + branch
		if _, err := worktreeGit(ctx, authority, "merge-base", "--is-ancestor", commit, target); err != nil {
			return fmt.Errorf("worktree: receiver target no longer contains the recorded base: %w", err)
		}
		if err := requireFreeReceiver(ctx, authority, target); err != nil {
			return err
		}
	}
	if err := s.checkBase(repo, commit, target); err != nil {
		return err
	}
	if bindings.target != "" && (bindings.target != target || bindings.commit != commit) {
		return fmt.Errorf("worktree: ownership: requested integration base disagrees with the existing binding")
	}
	w.BaseTarget, w.BaseCommit = target, commit
	return nil
}

func requireFreeReceiver(ctx context.Context, authority, target string) error {
	listed, err := worktreeGit(ctx, authority, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return err
	}
	path := ""
	for _, field := range strings.Split(listed, "\x00") {
		if p, ok := strings.CutPrefix(field, "worktree "); ok {
			path = p
		}
		if field == "branch "+target {
			return fmt.Errorf("worktree: receiver target %q is already checked out at %s; refusing to adopt or modify that checkout, release it explicitly before allocation", target, path)
		}
	}
	return nil
}

// The lifecycle lock is still held. Re-read the registry under its own
// lock and keep it through intent, Git allocation and the ready transition.
func allocateWorktree(ctx context.Context, l Layout, authority string, w Worktree) (Worktree, error) {
	unlock, err := lockWorktreeRegistry(l)
	if err != nil {
		return Worktree{}, err
	}
	defer unlock()
	r, err := readWorktreeRegistry(l)
	if err != nil {
		return Worktree{}, err
	}
	for _, existing := range r.Entries {
		if existing.Workflow == w.Workflow && existing.Change == w.Change && existing.Repo == w.Repo && (existing.Role == "receiver") == (w.Role == "receiver") {
			return Worktree{}, fmt.Errorf("worktree: registry changed during creation preflight; retry to validate the existing binding")
		}
	}
	if w.Role != "receiver" {
		if err := requireNewBranch(ctx, authority, w.Branch); err != nil {
			return Worktree{}, err
		}
	}
	dest, err := w.unclaimedPath()
	if err != nil {
		return Worktree{}, err
	}
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return Worktree{}, err
	}
	w.Path, w.Ownership, w.Status = dest, hex.EncodeToString(token[:]), "creating"
	r.Entries = append(r.Entries, w)
	// Journal intent before Git changes anything. Failures retain this record and
	// never force-remove a directory/branch whose contents might now be user work.
	if err := ctx.Err(); err != nil {
		return Worktree{}, err
	}
	if err := saveWorktreeRegistry(l, r); err != nil {
		return w, err
	}
	// Finish the journaled transition even if the caller stops waiting.
	ctx = context.WithoutCancel(ctx)
	if err := w.addCheckout(ctx, l, authority); err != nil {
		return w, err
	}
	w.Status = "ready"
	if err := validateWorktree(ctx, l, w); err != nil {
		return w, err
	}
	if w.Role == "receiver" {
		if err := cleanWorktree(ctx, w.Path); err != nil {
			return w, err
		}
	}
	for i := range r.Entries {
		if r.Entries[i].Path == dest {
			r.Entries[i] = w
		}
	}
	if err := saveWorktreeRegistry(l, r); err != nil {
		return w, fmt.Errorf("worktree created at %s but registry completion failed: %w; pending record retained, do not delete unknown work", dest, err)
	}
	return w, nil
}

func requireNewBranch(ctx context.Context, authority, branch string) error {
	_, err := worktreeGit(ctx, authority, "show-ref", "--verify", "--quiet", "refs/heads/"+branch)
	if err == nil {
		return fmt.Errorf("worktree: ownership: branch %q already exists; refusing overwrite", branch)
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 {
		return err
	}
	return nil
}

func (w Worktree) unclaimedPath() (string, error) {
	repoDir := w.Repo
	if repoDir == "" {
		repoDir = "_config"
	}
	dest := filepath.Join(w.Parent, repoDir, w.Workflow+"-"+w.Change)
	if w.Role == "receiver" {
		dest = filepath.Join(w.Parent, repoDir, ".receivers", w.Workflow+"-"+w.Change)
	}
	if err := realWorktreePath(dest, true); err != nil {
		return "", err
	}
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		return "", fmt.Errorf("worktree: ownership: destination %s already exists or cannot be inspected; refusing overwrite", dest)
	}
	return dest, nil
}

func (w *Worktree) addCheckout(ctx context.Context, l Layout, authority string) error {
	dest := w.Path
	if err := writepoint.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	if err := realWorktreePath(dest, true); err != nil {
		return err
	}
	if err := writepoint.Mkdir(dest, 0o755); err != nil {
		return fmt.Errorf("worktree: ownership: reserving destination: %w", err)
	}
	writepoint.Before("git worktree add", dest)
	args := []string{"-c", "core.hooksPath=" + os.DevNull, "worktree", "add"}
	if w.Role == "receiver" {
		args = append(args, "--", dest, w.Branch)
	} else {
		args = append(args, "-b", w.Branch, "--", dest, w.BaseCommit)
	}
	if _, err := worktreeGit(ctx, authority, args...); err != nil {
		return fmt.Errorf("%w; pending registry retained at %s, inspect before recovery", err, registryPath(l))
	}
	var err error
	w.GitDir, err = worktreeGit(ctx, dest, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return err
	}
	ownerPath := filepath.Join(w.GitDir, "homonto-owner")
	if filepath.Dir(w.GitDir) != filepath.Join(w.CommonDir, "worktrees") {
		return fmt.Errorf("worktree: ownership: unexpected Git administrative directory %s", w.GitDir)
	}
	if err := realWorktreePath(ownerPath, false); err != nil {
		return err
	}
	f, err := writepoint.OpenFile(ownerPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("worktree: ownership: creating token: %w", err)
	}
	_, writeErr := f.WriteString(w.Ownership)
	syncErr := f.Sync()
	closeErr := f.Close()
	if err := errors.Join(writeErr, syncErr, closeErr); err != nil {
		return err
	}
	return nil
}

// ListWorktrees validates every binding, rather than presenting stale paths as
// usable execution directories. Entries are ordered by workflow/change/repo.
func ListWorktrees(l Layout) ([]Worktree, error) {
	r, err := readWorktreeRegistry(l)
	if err != nil {
		return nil, err
	}
	for _, w := range r.Entries {
		if err := validateWorktree(context.Background(), l, w); err != nil {
			return nil, err
		}
	}
	sort.Slice(r.Entries, func(i, j int) bool {
		a, b := r.Entries[i], r.Entries[j]
		return a.Workflow+"/"+a.Change+"/"+a.Repo+"/"+a.Role < b.Workflow+"/"+b.Change+"/"+b.Repo+"/"+b.Role
	})
	return r.Entries, nil
}

// RemoveWorktree removes only a clean, owned, terminal binding whose current
// source HEAD is integrated into its recorded target or kept by its retained
// branch (a PR delivery not yet merged, ADR 0086). Branches are deliberately
// retained. --yes acknowledges deletion, not a force override.
func RemoveWorktree(l Layout, workflow, change, repo string, yes bool) (Worktree, error) {
	return RemoveWorktreeRole(context.Background(), l, workflow, change, repo, "execution", yes)
}

// RemoveWorktreeRole removes only the selected owned role. Receiver removal
// obeys the same terminal, clean, and retained-commit checks as execution removal.
func RemoveWorktreeRole(ctx context.Context, l Layout, workflow, change, repo, role string, yes bool, expectedStateID ...string) (Worktree, error) {
	var w Worktree
	if role != "execution" && role != "receiver" {
		return w, fmt.Errorf("worktree: role must be execution or receiver")
	}
	if !yes {
		return w, fmt.Errorf("worktree: removal requires --yes (does not override safety checks)")
	}
	if err := checkWorktreeNames(workflow, change); err != nil {
		return w, err
	}
	if _, err := worktreeAuthority(l, repo); err != nil {
		return w, err
	}
	releaseLifecycle, err := lockBindingLifecycle(l, workflow)
	if err != nil {
		return w, err
	}
	defer releaseLifecycle()
	unlock, err := lockWorktreeRegistry(l)
	if err != nil {
		return w, err
	}
	defer unlock()
	r, err := readWorktreeRegistry(l)
	if err != nil {
		return w, err
	}
	index := -1
	for i, entry := range r.Entries {
		if entry.Workflow == workflow && entry.Change == change && entry.Repo == repo && (entry.Role == "receiver") == (role == "receiver") {
			index, w = i, entry
			break
		}
	}
	if index < 0 {
		return w, fmt.Errorf("worktree: ownership: no registered binding for %s/%s repository %q", workflow, change, repo)
	}
	if len(expectedStateID) > 1 || (len(expectedStateID) == 1 && (expectedStateID[0] == "" || w.StateID != expectedStateID[0])) {
		return w, fmt.Errorf("worktree: cleanup generation changed; preview again")
	}
	_, _, removed, err := checkWorktreeRemoval(ctx, l, w)
	if err != nil {
		return w, err
	}
	if err := ctx.Err(); err != nil {
		return w, err
	}
	if removed {
		r.Entries = append(r.Entries[:index], r.Entries[index+1:]...)
		return w, saveWorktreeRegistry(l, r)
	}
	r.Entries[index].Status = "removing"
	if err := saveWorktreeRegistry(l, r); err != nil {
		return w, err
	}
	authority, err := worktreeAuthority(l, repo)
	if err != nil {
		return w, err
	}
	writepoint.Before("git worktree remove", w.Path)
	// Killing Git mid-removal would make restoring "ready" unsafe.
	if _, err := worktreeGit(context.WithoutCancel(ctx), authority, "worktree", "remove", "--", w.Path); err != nil {
		// Git's non-force removal is the final dirty/locked-worktree guard.
		r.Entries[index].Status = "ready"
		if saveErr := saveWorktreeRegistry(l, r); saveErr != nil {
			return w, fmt.Errorf("%w; restoring registry failed: %v", err, saveErr)
		}
		return w, err
	}
	r.Entries = append(r.Entries[:index], r.Entries[index+1:]...)
	if err := saveWorktreeRegistry(l, r); err != nil {
		return w, fmt.Errorf("worktree removed at %s but registry cleanup failed: %w; inspect pending record before recovery", w.Path, err)
	}
	return w, nil
}

func cleanWorktree(ctx context.Context, path string) error {
	if err := CheckoutClean(ctx, path, true); err != nil {
		return fmt.Errorf("worktree: %w", err)
	}
	return nil
}

// CheckoutClean refuses hidden index flags and uncommitted or untracked files.
// For removal it also refuses ignored files and in-progress Git operations; a
// verification input may keep ignored build output.
func CheckoutClean(ctx context.Context, path string, removal bool) error {
	// Status trusts index flags that hide modified files. Refuse those flags
	// rather than clearing them or materializing sparse files in a user's tree.
	files, err := Git(ctx, path, "ls-files", "-v", "-z")
	if err != nil {
		return err
	}
	for _, entry := range strings.Split(files, "\x00") {
		if entry == "" {
			continue
		}
		if len(entry) < 3 || entry[1] != ' ' {
			return fmt.Errorf("cannot verify index flags at %s", path)
		}
		if entry[0] == 'S' || (entry[0] >= 'a' && entry[0] <= 'z') {
			return fmt.Errorf("nondefault index flags (assume-unchanged or skip-worktree) for %q at %s", entry[2:], path)
		}
	}
	if !removal {
		status, err := Git(ctx, path, "status", "--porcelain=v1", "--untracked-files=all")
		if err != nil {
			return err
		}
		if status != "" {
			return fmt.Errorf("uncommitted input at %s:\n%s", path, status)
		}
		return nil
	}
	dirt, err := Git(ctx, path, "status", "--porcelain=v1", "--untracked-files=all", "--ignored", "--ignore-submodules=none")
	if err != nil {
		return err
	}
	if dirt != "" {
		return fmt.Errorf("dirty registered path %s (including untracked/ignored files)", path)
	}
	gitDir, err := Git(ctx, path, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return err
	}
	for _, state := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge", "rebase-apply", "sequencer", "index.lock", "locked"} {
		if _, err := os.Lstat(filepath.Join(gitDir, state)); err == nil {
			return fmt.Errorf("in-progress Git operation or locked worktree at %s: %s", path, state)
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
