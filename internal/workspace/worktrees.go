package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/Novirmor/homonto/internal/applylock"
	"github.com/Novirmor/homonto/internal/fsutil"
	"github.com/Novirmor/homonto/internal/schema"
	"github.com/Novirmor/homonto/internal/writepoint"
	"gopkg.in/yaml.v3"
)

// Worktree is a per-change execution binding, not a replacement [repos] entry.
// BaseCommit is immutable; BaseRef is the integration target resolved at removal.
type Worktree struct {
	Role         string `json:"role,omitempty"`
	Workflow     string `json:"workflow"`
	Change       string `json:"change"`
	Repo         string `json:"repo"`
	StateID      string `json:"stateID"`
	WorkflowRoot string `json:"workflowRoot"`
	Parent       string `json:"parent"`
	Path         string `json:"path"`
	CommonDir    string `json:"commonDir"`
	GitDir       string `json:"gitDir,omitempty"`
	Ownership    string `json:"ownership"`
	Branch       string `json:"branch"`
	BaseRef      string `json:"baseRef"`
	BaseTarget   string `json:"baseTarget"`
	BaseCommit   string `json:"baseCommit"`
	Status       string `json:"status"`
	// Origin is empty for native allocated bindings. It is read only to refuse
	// bindings adopted by the removed workspace migration (ADR 0081).
	Origin string `json:"origin,omitempty"`
}

type worktreeRegistry struct {
	Version int        `json:"version"`
	Entries []Worktree `json:"entries"`
}

var worktreeName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func validWorktreeAlias(alias string) bool {
	return alias != "" && alias != "." && alias != ".." &&
		!strings.ContainsAny(alias, `/\`) && strings.IndexFunc(alias, unicode.IsControl) < 0
}

func checkWorktreeNames(workflow, change string) error {
	if workflow != "onto" && workflow != "to" {
		return fmt.Errorf("worktree: workflow must be onto or to")
	}
	if !worktreeName.MatchString(change) || change == "archive" {
		return fmt.Errorf("worktree: unsafe path: invalid change name %q", change)
	}
	return nil
}

func worktreeAliases(l Layout, aliases []string) ([]string, error) {
	selected := append([]string(nil), aliases...)
	sort.Strings(selected)
	for i, alias := range selected {
		if !validWorktreeAlias(alias) {
			return nil, fmt.Errorf("worktree: unsafe path: invalid repository alias %q", alias)
		}
		if i > 0 && alias == selected[i-1] {
			return nil, fmt.Errorf("worktree: duplicate repository alias %q", alias)
		}
		if l.Repos[alias] == "" {
			return nil, fmt.Errorf("worktree: missing declaration: repository %q is not in [repos]", alias)
		}
	}
	if !l.ExplicitRepos() {
		selected = append([]string{""}, selected...)
	}
	return selected, nil
}

func worktreeAuthority(l Layout, alias string) (string, error) {
	if alias == "" && !l.ExplicitRepos() {
		return l.ConfigRoot, nil
	}
	if !validWorktreeAlias(alias) {
		return "", fmt.Errorf("worktree: unsafe path: invalid repository alias %q", alias)
	}
	path := l.Repos[alias]
	if path == "" {
		return "", fmt.Errorf("worktree: missing declaration: repository %q is not in [repos]", alias)
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(l.ConfigRoot, path)
	}
	return filepath.Clean(path), nil
}

func worktreeParent(l Layout) (string, error) {
	if l.WorktreesDir == "" {
		return "", fmt.Errorf("worktree: missing declaration: configure worktrees.dir before using registered worktrees")
	}
	path := l.WorktreesDir
	if !filepath.IsAbs(path) {
		path = filepath.Join(l.ConfigRoot, path)
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if err := realWorktreePath(path, true); err != nil {
		return "", err
	}
	return path, nil
}

// Check every existing component, including ancestors of a configured parent.
// Missing trailing directories are allowed, but links (even internal ones) are not.
func realWorktreePath(path string, directory bool) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	parent := abs
	if !directory {
		parent = filepath.Dir(abs)
	}
	root := filepath.VolumeName(abs) + string(os.PathSeparator)
	if err := fsutil.RequireRealParents(root, parent); err != nil {
		return fmt.Errorf("worktree: unsafe path %s: %w", path, err)
	}
	if !directory {
		info, err := os.Lstat(abs)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if err == nil && !info.Mode().IsRegular() {
			return fmt.Errorf("worktree: unsafe path %s: expected a regular file, not a symlink", path)
		}
	}
	return nil
}

func worktreeGit(ctx context.Context, dir string, args ...string) (string, error) {
	out, err := Git(ctx, dir, args...)
	if err != nil {
		return "", fmt.Errorf("worktree: %w", err)
	}
	return out, nil
}

// Git runs one Git probe in dir. It does not inherit a caller's repository or
// index override, refresh the checkout's index, or prompt for credentials.
func Git(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	for _, env := range os.Environ() {
		if !strings.HasPrefix(env, "GIT_") {
			cmd.Env = append(cmd.Env, env)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("git %s in %s: %w: %s", strings.Join(args, " "), dir, err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

func worktreeCommon(ctx context.Context, dir string) (string, error) {
	if err := realWorktreePath(dir, true); err != nil {
		return "", err
	}
	if err := realWorktreePath(filepath.Join(dir, ".git"), true); err != nil {
		// Linked worktrees have a regular .git file, not a directory.
		if err := realWorktreePath(filepath.Join(dir, ".git"), false); err != nil {
			return "", err
		}
	}
	top, err := worktreeGit(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	if filepath.Clean(top) != filepath.Clean(dir) {
		return "", fmt.Errorf("worktree: ownership: %s is not an exact Git worktree root", dir)
	}
	common, err := worktreeGit(ctx, dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", err
	}
	if err := realWorktreePath(common, true); err != nil {
		return "", err
	}
	return filepath.Clean(common), nil
}

func registryPath(l Layout) string {
	return filepath.Join(l.ConfigRoot, ".homonto", "worktrees.json")
}

func readWorktreeRegistry(l Layout) (worktreeRegistry, error) {
	r := worktreeRegistry{Version: 1, Entries: []Worktree{}}
	path := registryPath(l)
	if err := realWorktreePath(path, false); err != nil {
		return r, err
	}
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	defer f.Close()
	r = worktreeRegistry{}
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return r, fmt.Errorf("worktree: invalid registry: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF || r.Version != 1 || r.Entries == nil {
		return r, fmt.Errorf("worktree: invalid registry version, entries, or trailing data")
	}
	seen := map[string]bool{}
	paths := map[string]bool{}
	for _, w := range r.Entries {
		role := w.Role
		if role == "" {
			role = "execution" // Persisted bindings predate receiver roles.
		}
		if role != "execution" && role != "receiver" {
			return r, fmt.Errorf("worktree: ownership: unknown role %q", role)
		}
		key := w.Workflow + "/" + w.Change + "/" + w.Repo + "/" + role
		if err := checkWorktreeNames(w.Workflow, w.Change); err != nil {
			return r, err
		}
		if w.StateID == "" || w.Path == "" || seen[key] || paths[w.Path] {
			return r, fmt.Errorf("worktree: ownership: invalid or duplicate registry binding %s", key)
		}
		switch w.Origin {
		case "":
		case "legacy-migration":
			return r, fmt.Errorf("worktree: ownership: %s was adopted by the removed workspace migration; finish or remove it with the homonto release that migrated it", w.Path)
		default:
			return r, fmt.Errorf("worktree: ownership: unknown binding origin %q", w.Origin)
		}
		seen[key], paths[w.Path] = true, true
	}
	return r, nil
}

// EnsureNameAvailable is a read-only guard for new workflow records. Even stale
// or pending bindings reserve their workflow/name until explicitly cleaned up;
// replacing the active state first would strand the old generation's binding.
// Callers must hold their workflow lifecycle lock across this check and creation.
func EnsureNameAvailable(l Layout, workflow, change string) error {
	if err := checkWorktreeNames(workflow, change); err != nil {
		return err
	}
	r, err := readWorktreeRegistry(l)
	if err != nil {
		return err
	}
	for _, w := range r.Entries {
		if w.Workflow == workflow && w.Change == change {
			return fmt.Errorf("worktree: ownership: %s/%s still has a registered binding for repository %q at %s; remove or recover it before reusing the change name; inspect `%s cleanup preview %s`", workflow, change, w.Repo, w.Path, workflow, change)
		}
	}
	return nil
}

func saveWorktreeRegistry(l Layout, r worktreeRegistry) error {
	b, err := marshalWorktreeRegistry(r)
	if err != nil {
		return err
	}
	if err := realWorktreePath(registryPath(l), false); err != nil {
		return err
	}
	return fsutil.WriteControlPlaneWithin(l.ConfigRoot, registryPath(l), append(b, '\n'), 0o600)
}

func marshalWorktreeRegistry(r worktreeRegistry) ([]byte, error) {
	r.Entries = append([]Worktree{}, r.Entries...)
	sort.Slice(r.Entries, func(i, j int) bool {
		a, b := r.Entries[i], r.Entries[j]
		return a.Workflow+"/"+a.Change+"/"+a.Repo+"/"+a.Role < b.Workflow+"/"+b.Change+"/"+b.Repo+"/"+b.Role
	})
	return json.MarshalIndent(r, "", "  ")
}

func lockWorktreeRegistry(l Layout) (func(), error) {
	path := filepath.Join(l.ConfigRoot, ".homonto", "worktrees.lock")
	if err := realWorktreePath(path, false); err != nil {
		return nil, err
	}
	guardianRoot := filepath.Join(l.ConfigRoot, ".homonto")
	if err := realWorktreePath(guardianRoot, true); err != nil {
		return nil, err
	}
	lock, err := applylock.AcquirePath(path, guardianRoot)
	if err != nil {
		return nil, fmt.Errorf("worktree: registry lock %s: %w", path, err)
	}
	return func() { _ = lock.Release() }, nil
}

func worktreeLifecycleGuardianRoot(l Layout) string {
	_, common, err := GitIdentity(l.WorkflowRoot)
	if err == nil {
		return common
	}
	return filepath.Join(l.ConfigRoot, ".homonto")
}

// LockLifecycle shares the active-name reservation used by both workflow CLIs.
// Hold it from the first state read through registry/install writes. The managed
// history wrapper, when present, is outermost; then workflow locks, this name
// lock, and the registry lock. Never acquire history from inside these locks.
// Callers already holding the name lock must not acquire it again.
func LockLifecycle(l Layout) (func(), error) {
	path := filepath.Join(filepath.Dir(worktreeStatesDir(l, "onto")), ".change-names.lock")
	return lockWorktreeLifecyclePath(l, path)
}

func lockWorktreeLifecyclePath(l Layout, path string) (func(), error) {
	if err := realWorktreePath(path, false); err != nil {
		return nil, err
	}
	guardianRoot := worktreeLifecycleGuardianRoot(l)
	if err := realWorktreePath(guardianRoot, true); err != nil {
		return nil, err
	}
	if err := writepoint.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("worktree: creating lock directory %s: %w", filepath.Dir(path), err)
	}
	lock, err := applylock.AcquirePath(path, guardianRoot)
	if err != nil {
		return nil, fmt.Errorf("worktree: lifecycle/name lock %s: %w", path, err)
	}
	return func() { _ = lock.Release() }, nil
}

func lockBindingLifecycle(l Layout, workflow string) (func(), error) {
	// Share the framework's mutation lock so archive/terminal writes cannot
	// interleave with the active-state read, even in existing-history mode.
	unlockState, err := lockWorktreeLifecyclePath(l, filepath.Join(worktreeStatesDir(l, workflow), "."+workflow+".lock"))
	if err != nil {
		return nil, err
	}
	unlockNames, err := LockLifecycle(l)
	if err != nil {
		unlockState()
		return nil, err
	}
	return func() { unlockNames(); unlockState() }, nil
}

// Decode only identity/scope/terminal fields here to avoid a cycle through
// ontostate -> workcli -> workspace. This reader never writes workflow state.
type worktreeState struct {
	SchemaVersion *int     `yaml:"schema_version"`
	Workflow      string   `yaml:"workflow"`
	Change        string   `yaml:"change"`
	ID            string   `yaml:"id"`
	Created       string   `yaml:"created"`
	Repos         []string `yaml:"repos"`
	RepoMode      string   `yaml:"repo_mode"`
	Phase         string   `yaml:"phase"`
	Archived      bool     `yaml:"archived"`
	Abandoned     bool     `yaml:"abandoned"`
	RepoBases     map[string]struct {
		BaseRef      string `yaml:"base_ref"`
		BaseBranch   string `yaml:"base_branch"`
		GitCommonDir string `yaml:"git_common_dir"`
	} `yaml:"repo_bases"`
	identity string
	dir      string
}

func (s worktreeState) checkBase(repo, commit, target string) error {
	base, ok := s.RepoBases[repo]
	// Older provenance-only records did not capture integration anchors.
	if !ok || (base.BaseRef == "" && base.BaseBranch == "") {
		return nil
	}
	if base.BaseRef != commit || target != "refs/heads/"+base.BaseBranch {
		return fmt.Errorf("worktree: base mismatch for repository %q: requested commit %s and target %q disagree with state repo_bases (base_ref %q, base_branch %q); select the intended base when creating the change", repo, commit, target, base.BaseRef, base.BaseBranch)
	}
	return nil
}

func (s worktreeState) terminal(workflow string) bool {
	if workflow == "to" {
		return s.Phase == "done" || s.Phase == "abandoned"
	}
	return s.Archived || s.Abandoned
}

func readWorktreeState(dir, workflow string) (worktreeState, error) {
	var s worktreeState
	path := filepath.Join(dir, workflow+"-state.yaml")
	if err := realWorktreePath(path, false); err != nil {
		return s, err
	}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) && workflow == "onto" {
		if _, legacyErr := os.Lstat(filepath.Join(dir, "state.yaml")); !os.IsNotExist(legacyErr) {
			return s, fmt.Errorf("worktree: %s holds only a pre-binary state.yaml, which is no longer supported; finish or abandon the change with the onto release that created it", dir)
		}
	}
	if err != nil {
		return s, err
	}
	if err := yaml.Unmarshal(b, &s); err != nil {
		return s, fmt.Errorf("worktree: invalid state %s: %w", path, err)
	}
	if workflow == "onto" {
		if err := schema.ValidateOntoState(s.SchemaVersion, s.Workflow, path); err != nil {
			return s, err
		}
	}
	switch workflow + "/" + s.Phase {
	case "onto/open", "onto/design", "onto/build", "onto/verify", "onto/close", "to/plan", "to/do", "to/done", "to/abandoned":
	default:
		return s, fmt.Errorf("worktree: invalid state phase %q in %s", s.Phase, path)
	}
	s.dir = dir
	if s.ID != "" {
		s.identity = "id:" + s.ID
	} else {
		// Legacy records have date-only Created values. The directory inode
		// survives state-file atomic writes and archive renames, unlike a hash
		// of mutable state or its pathname. Refuse unsupported filesystems.
		info, err := os.Stat(dir)
		if err != nil {
			return s, err
		}
		v := reflect.Indirect(reflect.ValueOf(info.Sys()))
		if !v.IsValid() || v.Kind() != reflect.Struct {
			return s, fmt.Errorf("worktree: ownership: state needs a stable id on this filesystem")
		}
		dev, ino := v.FieldByName("Dev"), v.FieldByName("Ino")
		if !dev.IsValid() || !ino.IsValid() {
			return s, fmt.Errorf("worktree: ownership: state needs a stable id on this filesystem")
		}
		s.identity = fmt.Sprintf("legacy:%v:%v:%s", dev.Interface(), ino.Interface(), s.Created)
	}
	return s, nil
}

func worktreeStatesDir(l Layout, workflow string) string {
	root := l.WorkflowRoot
	if !filepath.IsAbs(root) {
		root = filepath.Join(l.ConfigRoot, root)
	}
	if workflow == "to" {
		return filepath.Join(root, "tasks")
	}
	return filepath.Join(root, "changes")
}

func bindingState(l Layout, workflow, change, identity string, activeOnly bool) (worktreeState, error) {
	root := worktreeStatesDir(l, workflow)
	s, err := readWorktreeState(filepath.Join(root, change), workflow)
	if err == nil {
		if s.Change != change || (identity != "" && s.identity != identity) {
			return s, fmt.Errorf("worktree: ownership: state identity mismatch for %s/%s (change name was reused)", workflow, change)
		}
		if activeOnly && s.terminal(workflow) {
			return s, fmt.Errorf("worktree: matching active state required for %s/%s", workflow, change)
		}
		return s, nil
	}
	if !os.IsNotExist(err) || activeOnly {
		return s, fmt.Errorf("worktree: matching active state required for %s/%s: %w", workflow, change, err)
	}
	archive := filepath.Join(root, "archive")
	if err := realWorktreePath(archive, true); err != nil {
		return s, err
	}
	entries, err := os.ReadDir(archive)
	if err != nil {
		return s, fmt.Errorf("worktree: ownership: state for %s/%s is missing: %w", workflow, change, err)
	}
	var matches []worktreeState
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		candidate, err := readWorktreeState(filepath.Join(archive, entry.Name()), workflow)
		if err != nil {
			return s, fmt.Errorf("worktree: cannot verify archive identity: %w", err)
		}
		if candidate.Change == change && (identity == "" || candidate.identity == identity) {
			if !candidate.terminal(workflow) {
				return s, fmt.Errorf("worktree: ownership: archived state for %s/%s is not terminal", workflow, change)
			}
			matches = append(matches, candidate)
		}
	}
	if len(matches) != 1 {
		if identity == "" && len(matches) > 1 {
			return s, fmt.Errorf("worktree: ownership: found %d archived states for %s/%s; receiver requires --state-id to disambiguate", len(matches), workflow, change)
		}
		return s, fmt.Errorf("worktree: ownership: expected one state with identity %q for %s/%s, found %d", identity, workflow, change, len(matches))
	}
	return matches[0], nil
}

func validateWorktree(ctx context.Context, l Layout, w Worktree) error {
	parent, err := worktreeParent(l)
	if err != nil {
		return err
	}
	authority, err := worktreeAuthority(l, w.Repo)
	if err != nil {
		return err
	}
	if w.Origin != "" {
		return fmt.Errorf("worktree: ownership: unknown binding origin %q", w.Origin)
	}
	repoDir := w.Repo
	if repoDir == "" {
		repoDir = "_config"
	}
	expected := filepath.Join(parent, repoDir, w.Workflow+"-"+w.Change)
	if w.Role == "receiver" {
		expected = filepath.Join(parent, repoDir, ".receivers", w.Workflow+"-"+w.Change)
		if w.BaseTarget != "refs/heads/"+w.Branch {
			return fmt.Errorf("worktree: receiver branch does not match its recorded target")
		}
	}
	if w.Parent != parent || w.Path != expected {
		return fmt.Errorf("worktree: unsafe path: registered %s is not owned under configured parent %s (parent changes do not retarget bindings)", w.Path, parent)
	}
	if w.WorkflowRoot != filepath.Dir(worktreeStatesDir(l, w.Workflow)) {
		return fmt.Errorf("worktree: ownership: workflow root changed for %s/%s", w.Workflow, w.Change)
	}
	if w.Status != "ready" {
		return fmt.Errorf("worktree: incomplete registry operation %q at %s; inspect and recover manually, no automatic adoption or deletion", w.Status, w.Path)
	}
	if w.BaseCommit == "" || w.BaseTarget == "" || w.BaseRef == "" {
		return fmt.Errorf("worktree: ownership: registry is missing its integration base")
	}
	common, err := worktreeCommon(ctx, authority)
	if err != nil {
		return err
	}
	actual, err := worktreeCommon(ctx, w.Path)
	if err != nil {
		return fmt.Errorf("worktree: ownership: registered path unavailable: %w", err)
	}
	if common != w.CommonDir || actual != common {
		return fmt.Errorf("worktree: ownership: Git common-dir mismatch for repository %q", w.Repo)
	}
	gitDir, err := worktreeGit(ctx, w.Path, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return err
	}
	if gitDir != w.GitDir || filepath.Dir(gitDir) != filepath.Join(common, "worktrees") {
		return fmt.Errorf("worktree: ownership: registered Git worktree identity changed at %s", w.Path)
	}
	ownerPath := filepath.Join(gitDir, "homonto-owner")
	if err := realWorktreePath(ownerPath, false); err != nil {
		return err
	}
	owner, err := os.ReadFile(ownerPath)
	if err != nil || w.Ownership == "" || string(owner) != w.Ownership {
		return fmt.Errorf("worktree: ownership: creation token mismatch at %s; refusing to adopt a replacement worktree", w.Path)
	}
	// Verify the administrative backlink as well as the worktree's .git file.
	backlink := filepath.Join(gitDir, "gitdir")
	if err := realWorktreePath(backlink, false); err != nil {
		return err
	}
	b, err := os.ReadFile(backlink)
	if err != nil || strings.TrimSpace(string(b)) != filepath.Join(w.Path, ".git") {
		return fmt.Errorf("worktree: ownership: Git administrative backlink mismatch at %s", w.Path)
	}
	branch, err := worktreeGit(ctx, w.Path, "symbolic-ref", "--quiet", "HEAD")
	if err != nil || branch != "refs/heads/"+w.Branch {
		return fmt.Errorf("worktree: ownership: expected attached branch %q at %s", w.Branch, w.Path)
	}
	s, err := bindingState(l, w.Workflow, w.Change, w.StateID, false)
	if err != nil {
		return err
	}
	if err := s.checkAuthority(l, w.Repo, common); err != nil {
		return err
	}
	return s.checkBase(w.Repo, w.BaseCommit, w.BaseTarget)
}

func (s worktreeState) checkAuthority(l Layout, repo, common string) error {
	if s.RepoMode != "" && (s.RepoMode == "explicit") != l.ExplicitRepos() {
		return fmt.Errorf("worktree: source scope mode changed; restore the recorded configuration")
	}
	aliases, err := worktreeAliases(l, s.Repos)
	if err != nil {
		return err
	}
	selected := false
	for _, alias := range aliases {
		selected = selected || alias == repo
	}
	if !selected {
		return fmt.Errorf("worktree: repository %q is no longer selected by the bound state", repo)
	}
	if recorded := s.RepoBases[repo].GitCommonDir; recorded != "" && filepath.Clean(recorded) != common {
		return fmt.Errorf("worktree: ownership: recorded source common-dir mismatch for repository %q", repo)
	}
	return nil
}

// LoadScopeRoot loads homonto.toml without resolving unused declarations for a
// legacy empty scope. Other scopes use LoadRoot's full validation. A genuinely
// absent config retains the legacy default; malformed/future configs never do.
// This reads layout only: callers resolving execution paths must use SourceDirs
// so that registered bindings are still checked.
