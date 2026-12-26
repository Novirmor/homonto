package workspace

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Novirmor/homonto/internal/applylock"
	"github.com/Novirmor/homonto/internal/fsutil"
	"github.com/Novirmor/homonto/internal/workflowroot"
)

func expectedHistoryOwner(l Layout) historyOwner {
	return historyOwner{1, filepath.Clean(l.ConfigPath), filepath.Clean(l.ConfigRoot), filepath.Clean(l.WorkflowRoot)}
}

func historyLayoutMarker(l Layout, write bool) error {
	marker := workflowroot.LayoutMarker{SchemaVersion: l.SchemaVersion, ConfigPath: l.ConfigPath, WorkflowRoot: l.WorkflowRoot, GitMode: l.GitMode}
	path := filepath.Join(l.ConfigRoot, ".homonto", workflowroot.LayoutMarkerFile)
	if err := fsutil.RequireRealParents(l.ConfigRoot, filepath.Dir(path)); err != nil {
		return err
	}
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("workspace history: unsafe layout marker %s", path)
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	data, err := os.ReadFile(path)
	if err == nil {
		var old workflowroot.LayoutMarker
		if json.Unmarshal(data, &old) != nil || old != marker {
			return fmt.Errorf("workspace history: layout ownership mismatch; refusing configuration rebind")
		}
		return nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if !write {
		return workflowroot.ValidateLayout(l.ConfigPath, l.WorkflowRoot, l.GitMode, l.SchemaVersion)
	}
	data, err = json.MarshalIndent(marker, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteControlPlaneWithin(l.ConfigRoot, path, append(data, '\n'), 0o600)
}

func historyTopology(l Layout) error {
	if l.GitMode != "managed" || !l.ExplicitRepos() {
		return fmt.Errorf("workflow history requires managed Git mode")
	}
	if !filepath.IsAbs(l.ConfigPath) || !filepath.IsAbs(l.ConfigRoot) || !filepath.IsAbs(l.WorkflowRoot) || filepath.Dir(l.ConfigPath) != filepath.Clean(l.ConfigRoot) {
		return fmt.Errorf("workspace history: invalid configuration identity")
	}
	if within(l.WorkflowRoot, l.ConfigRoot) {
		return fmt.Errorf("workspace history: managed workflow root overlaps configuration root")
	}
	for _, reserved := range []string{".git", ".homonto", ".opencode", ".claude", "homonto.toml", "opencode.json", "opencode.jsonc"} {
		if overlaps(l.WorkflowRoot, filepath.Join(l.ConfigRoot, reserved)) {
			return fmt.Errorf("workspace history: managed workflow root overlaps configuration control plane")
		}
	}
	for name, repo := range l.Repos {
		if overlaps(l.WorkflowRoot, repo) {
			return fmt.Errorf("workspace history: managed workflow root overlaps source repos.%s", name)
		}
	}
	if l.WorktreesDir != "" && overlaps(l.WorkflowRoot, l.WorktreesDir) {
		return fmt.Errorf("workspace history: managed workflow root overlaps worktrees directory")
	}
	// Reject symlinked ancestors as well as the root itself: ownership must
	// never silently follow a replacement directory to a different repository.
	for p := filepath.Clean(l.WorkflowRoot); ; p = filepath.Dir(p) {
		info, err := os.Lstat(p)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err == nil && (!info.IsDir() || info.Mode()&os.ModeSymlink != 0) {
			return fmt.Errorf("workspace history: unsafe directory %s", p)
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	parent := filepath.Dir(l.WorkflowRoot)
	for {
		if _, err := os.Stat(parent); err == nil {
			break
		} else if !errors.Is(err, fs.ErrNotExist) || filepath.Dir(parent) == parent {
			return err
		}
		parent = filepath.Dir(parent)
	}
	if top, _, err := gitRoots(parent); err == nil {
		return fmt.Errorf("workspace history: managed workflow root is nested in Git repository %s", top)
	}
	return nil
}

func existingGitOwner(l Layout) (string, error) {
	// Git may own an as-yet nonexistent records directory through an ancestor.
	p := l.WorkflowRoot
	for {
		if _, err := os.Stat(p); err == nil {
			break
		} else if !errors.Is(err, fs.ErrNotExist) || filepath.Dir(p) == p {
			return "", err
		}
		p = filepath.Dir(p)
	}
	out, err := runHistoryGit(p, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", fmt.Errorf("workspace existing Git owner: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func validateHistoryOwner(l Layout) error {
	if err := historyTopology(l); err != nil {
		return err
	}
	gitDir := filepath.Join(l.WorkflowRoot, ".git")
	info, err := os.Lstat(gitDir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("workspace history: managed repository is not initialized at %s; run homonto workspace init --yes", l.WorkflowRoot)
	}
	top, common, err := gitRoots(l.WorkflowRoot)
	if err != nil || top != l.WorkflowRoot || common != gitDir {
		return fmt.Errorf("workspace history: managed repository must be an exact standalone Git root")
	}
	for _, p := range []string{"homonto-history", "homonto-history/pending.json"} {
		if info, err := os.Lstat(filepath.Join(gitDir, p)); err == nil && info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("workspace history: refusing symlink %s", p)
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if _, err := historyFileHash(l, ownershipFile); err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(l.WorkflowRoot, ownershipFile))
	var owner historyOwner
	if err != nil || json.Unmarshal(data, &owner) != nil || owner != expectedHistoryOwner(l) {
		return fmt.Errorf("workspace history: ownership mismatch at %s; refusing adoption or configuration rebind", l.WorkflowRoot)
	}
	head, err := historyHead(l)
	if err != nil {
		return err
	}
	if head == "" {
		j, err := readHistoryJournal(l)
		if err != nil || j.Base != "" || j.Paths[ownershipFile] == "" {
			return fmt.Errorf("workspace history: uncommitted ownership without an initialization journal; refusing adoption")
		}
		return verifyHistoryFiles(l, map[string]string{ownershipFile: j.Paths[ownershipFile]})
	}
	tracked, err := historyGit(l, "show", "HEAD:"+ownershipFile)
	if err != nil || string(tracked) != string(data) {
		return fmt.Errorf("workspace history: ownership metadata differs from committed identity")
	}
	return nil
}

func historyLock(l Layout) (*applylock.Lock, error) {
	return applylock.AcquireProcess(filepath.Join(l.WorkflowRoot, ".git", "homonto-history"))
}

func journalPath(l Layout) string {
	return filepath.Join(l.WorkflowRoot, ".git", "homonto-history", "pending.json")
}

func noPendingHistory(l Layout) error {
	if _, err := os.Lstat(journalPath(l)); err == nil {
		return fmt.Errorf("workspace history checkpoint pending; run homonto workspace recover before another mutation")
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func readHistoryJournal(l Layout) (historyJournal, error) {
	var j historyJournal
	data, err := os.ReadFile(journalPath(l))
	if err != nil {
		return j, err
	}
	if err := json.Unmarshal(data, &j); err != nil {
		return j, fmt.Errorf("workspace history: invalid pending journal: %w", err)
	}
	switch j.Version {
	case 3:
		return j, j.validateIntent()
	case 2:
		return j, j.validatePending()
	default:
		return j, fmt.Errorf("workspace history: unsupported pending journal version %d (expected 2 or 3)", j.Version)
	}
}

func (j historyJournal) validateIntent() error {
	if j.Scope == nil || j.Base == "" || strings.TrimSpace(j.Message) == "" || len(j.Paths) != 0 || len(j.GitPaths) != 0 {
		return fmt.Errorf("workspace history: invalid mutation intent")
	}
	if err := j.Scope.validate(); err != nil {
		return err
	}
	for p, hash := range j.Before {
		parts := strings.Split(hash, ":")
		if !ownedHistoryPath(p) || !j.Scope.contains(p) || len(parts) != 2 || (parts[0] != "100644" && parts[0] != "100755") || len(parts[1]) != 64 {
			return fmt.Errorf("workspace history: invalid mutation intent fingerprint %q", p)
		}
		if _, err := hex.DecodeString(parts[1]); err != nil {
			return err
		}
	}
	return nil
}

func (j historyJournal) validatePending() error {
	if len(j.Paths) == 0 || len(j.Paths) != len(j.GitPaths) || strings.TrimSpace(j.Message) == "" {
		return fmt.Errorf("workspace history: invalid pending journal")
	}
	for p, hash := range j.Paths {
		initial := j.Base == "" && (p == ownershipFile || p == ".gitignore")
		if !safeHistoryPath(p) || (!initial && !ownedHistoryPath(p)) {
			return fmt.Errorf("workspace history: unsafe pending path %q", p)
		}
		gitHash, ok := j.GitPaths[p]
		if !ok || (hash == "") != (gitHash == "") {
			return fmt.Errorf("workspace history: inconsistent pending Git entry for %q", p)
		}
		if hash == "" {
			continue
		}
		if err := validatePendingHash(p, hash, false); err != nil {
			return err
		}
		if err := validatePendingHash(p, gitHash, true); err != nil {
			return err
		}
	}
	return nil
}

func validatePendingHash(path, value string, git bool) error {
	mode, digest, _ := strings.Cut(value, ":")
	if (mode != "100644" && mode != "100755") || (len(digest) != 64 && !(git && len(digest) == 40)) {
		return fmt.Errorf("workspace history: invalid pending hash for %q", path)
	}
	_, err := hex.DecodeString(digest)
	return err
}

func safeHistoryPath(p string) bool {
	return p != "" && p != "." && !strings.ContainsAny(p, "\\\x00") && !strings.HasPrefix(p, "/") && filepath.ToSlash(filepath.Clean(p)) == p && p != ".." && !strings.HasPrefix(p, "../")
}

func transientHistoryPart(p string) bool {
	return strings.HasSuffix(p, ".lock") || strings.HasSuffix(p, ".tmp") || p == ".staging" || strings.HasPrefix(p, ".staging-") || strings.HasPrefix(p, ".stage-") || strings.HasPrefix(p, ".onto-") || strings.HasPrefix(p, ".to-") || strings.HasPrefix(p, ".homonto-")
}

func ownedHistoryPath(p string) bool {
	if !safeHistoryPath(p) {
		return false
	}
	parts := strings.Split(p, "/")
	for _, part := range parts {
		if part == ".git" || transientHistoryPart(part) {
			return false
		}
	}
	for _, tree := range ownedTrees {
		if parts[0] == tree {
			return true
		}
	}
	return false
}

func historyHash(mode string, data []byte) string {
	return fmt.Sprintf("%s:%x", mode, sha256.Sum256(data))
}

func historyFileHash(l Layout, p string) (string, error) {
	if !safeHistoryPath(p) {
		return "", fmt.Errorf("workspace history: unsafe path %q", p)
	}
	parts := strings.Split(p, "/")
	full := l.WorkflowRoot
	for i, part := range parts {
		full = filepath.Join(full, part)
		info, err := os.Lstat(full)
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 || (i < len(parts)-1 && !info.IsDir()) {
			return "", fmt.Errorf("workspace history: refusing symlink or non-directory ancestor %s", full)
		}
		if i == len(parts)-1 {
			if !info.Mode().IsRegular() {
				return "", fmt.Errorf("workspace history: not a regular record: %s", full)
			}
			data, err := os.ReadFile(full)
			if err != nil {
				return "", err
			}
			mode := "100644"
			if info.Mode()&0o111 != 0 {
				mode = "100755"
			}
			return historyHash(mode, data), nil
		}
	}
	return "", nil
}

func normalizedHistoryPaths(l Layout, paths map[string]string) (map[string]string, error) {
	if err := verifyHistoryFiles(l, paths); err != nil {
		return nil, err
	}
	filemode, err := historyGit(l, "config", "--type=bool", "--default=true", "--get", "core.filemode")
	if err != nil {
		return nil, err
	}
	normalized := make(map[string]string, len(paths))
	for p, raw := range paths {
		if raw == "" {
			normalized[p] = ""
			continue
		}
		data, err := os.ReadFile(filepath.Join(l.WorkflowRoot, p))
		if err != nil {
			return nil, err
		}
		mode, _, _ := strings.Cut(raw, ":")
		if historyHash(mode, data) != raw {
			return nil, fmt.Errorf("workspace history: record %q changed during normalization", p)
		}
		// --path applies attributes, EOL conversion and clean filters exactly as
		// Git does for this record. No -w and no index writes during preflight.
		cmd := historyGitCommand(l, "hash-object", "--path="+p, "--stdin")
		cmd.Dir = l.WorkflowRoot
		cmd.Stdin = bytes.NewReader(data)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("workspace history: Git normalization failed for %q; fix Git attributes/clean filters before retrying the checkpoint: %s: %w", p, strings.TrimSpace(stderr.String()), err)
		}
		if strings.TrimSpace(string(filemode)) == "false" {
			// Git ignores working executable bits in this mode, but the raw
			// fingerprint must still detect mode changes during recovery.
			mode = "100644"
			staged, err := historyGit(l, "ls-files", "--stage", "-z", "--", p)
			if err != nil {
				return nil, err
			}
			if len(staged) != 0 {
				meta, _, _ := strings.Cut(string(staged), "\t")
				fields := strings.Fields(meta)
				if len(fields) != 3 || fields[2] != "0" || (fields[0] != "100644" && fields[0] != "100755") {
					return nil, fmt.Errorf("workspace history: unsupported index entry for %q", p)
				}
				mode = fields[0]
			}
		}
		normalized[p] = mode + ":" + strings.TrimSpace(string(out))
	}
	if err := verifyHistoryFiles(l, paths); err != nil {
		return nil, err
	}
	return normalized, nil
}

func historySnapshot(l Layout) (map[string]string, error) {
	return historySnapshotTrees(l, ownedTrees)
}

func historySnapshotTrees(l Layout, trees []string) (map[string]string, error) {
	files := make(map[string]string)
	for _, tree := range trees {
		if err := fsutil.RequireRealParents(l.WorkflowRoot, filepath.Dir(filepath.Join(l.WorkflowRoot, tree))); err != nil {
			return nil, err
		}
		if err := snapshotHistoryTree(l, filepath.Join(l.WorkflowRoot, tree), files); err != nil {
			return nil, err
		}
	}
	return files, nil
}

func snapshotHistoryTree(l Layout, root string, files map[string]string) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && path == root {
			return nil
		}
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(l.WorkflowRoot, path)
		if err != nil {
			return err
		}
		p := filepath.ToSlash(rel)
		if d.Name() == ".git" || d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("workspace history: refusing symlink or nested .git at %s", p)
		}
		if transientHistoryPart(d.Name()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		hash, err := historyFileHash(l, p)
		if err == nil {
			files[p] = hash
		}
		return err
	})
}

func changedHistoryPaths(before, after map[string]string) map[string]string {
	changed := make(map[string]string)
	for p, hash := range after {
		if before[p] != hash {
			changed[p] = hash
		}
	}
	for p := range before {
		if _, ok := after[p]; !ok {
			changed[p] = ""
		}
	}
	return changed
}
