package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Novirmor/homonto/internal/writepoint"
)

const (
	ownershipFile = ".homonto-workflow.json"
	historyIgnore = "# Transient workflow locks and staging, not durable records.\n*.lock\n*.tmp\n.onto-*\n.to-*\n.homonto-*\n!/.homonto-workflow.json\n.staging/\n.staging-*/\n.stage-*/\n"
)

var ownedTrees = []string{"changes", "tasks", "specs", "adr", "guides", ".workflow"}

type historyOwner struct {
	Version      int    `json:"version"`
	ConfigPath   string `json:"config_path"`
	ConfigRoot   string `json:"config_root"`
	WorkflowRoot string `json:"workflow_root"`
}

// Version 2 separates raw working fingerprints (mode:SHA-256) from normalized
// Git entries (mode:object ID). Empty values represent deletions in both maps.
// Raw fingerprints detect even edits that a clean filter would erase.
type historyJournal struct {
	Version  int               `json:"version"`
	Base     string            `json:"base_head"`
	Message  string            `json:"message"`
	Paths    map[string]string `json:"paths"`
	GitPaths map[string]string `json:"git_paths"`
	Scope    *MutationScope    `json:"scope,omitempty"`
	Before   map[string]string `json:"before,omitempty"`
}

// MutationScope is the operation's write set, relative to WorkflowRoot. Paths
// are exact files; Trees are reserved for creation, moves, and generated packs.
// It is not a sandbox: cooperating writers must take the history lock BEFORE
// lifecycle/registry/state locks. Fingerprints cannot attribute arbitrary editor
// writes to the same file while the callback runs.
type MutationScope struct {
	Paths   []string     `json:"paths,omitempty"`
	Trees   []string     `json:"trees,omitempty"`
	Archive *ArchivePlan `json:"archive,omitempty"`
}

func (s MutationScope) validate() error {
	for _, p := range append(append([]string{}, s.Paths...), s.Trees...) {
		if !ownedHistoryPath(p) || !strings.Contains(p, "/") || p == "changes/archive" || p == "tasks/archive" {
			return fmt.Errorf("workspace history: mutation scope %q must select specific workflow records, not a whole owned root", p)
		}
	}
	if p := s.Archive; p != nil {
		parts := strings.Split(p.Source, "/")
		if len(parts) != 2 || (parts[0] != "changes" && parts[0] != "tasks") || !safeHistoryPath(p.Source) || !safeHistoryPath(p.Destination) || !strings.HasPrefix(p.Destination, parts[0]+"/archive/"+p.Date+"-"+parts[1]) {
			return fmt.Errorf("workspace history: invalid prepared archive intent")
		}
		if _, err := time.Parse("2006-01-02", p.Date); err != nil {
			return fmt.Errorf("workspace history: invalid prepared archive date: %w", err)
		}
		base := parts[0] + "/archive/" + p.Date + "-" + parts[1]
		if p.Destination != base {
			suffix := strings.TrimPrefix(p.Destination, base+"-")
			n, err := strconv.Atoi(suffix)
			if err != nil || n < 2 || strconv.Itoa(n) != suffix {
				return fmt.Errorf("workspace history: invalid prepared archive generation")
			}
		}
		source, destination := false, false
		for _, tree := range s.Trees {
			source = source || tree == p.Source
			destination = destination || tree == p.Destination
		}
		if !source || !destination {
			return fmt.Errorf("workspace history: archive endpoints absent from write scope")
		}
	}
	return nil
}

func (s MutationScope) contains(p string) bool {
	for _, path := range s.Paths {
		if p == path {
			return true
		}
	}
	for _, tree := range s.Trees {
		if p == tree || strings.HasPrefix(p, tree+"/") {
			return true
		}
	}
	return false
}

func (s MutationScope) snapshot(l Layout) (map[string]string, error) {
	if err := s.validate(); err != nil {
		return nil, err
	}
	files, err := historySnapshotTrees(l, s.Trees)
	if err != nil {
		return nil, err
	}
	for _, p := range s.Paths {
		hash, err := historyFileHash(l, p)
		if err != nil {
			return nil, err
		}
		if hash != "" {
			files[p] = hash
		}
	}
	return files, nil
}

// HistoryInspection is a read-only view; inspecting never acquires a lock or
// initializes a repository, even when the records directory does not exist.
type HistoryInspection struct {
	GitMode     string   `json:"git_mode"`
	GitRoot     string   `json:"git_root,omitempty"`
	Initialized bool     `json:"initialized"`
	Pending     bool     `json:"pending"`
	Head        string   `json:"head,omitempty"`
	OwnedPaths  []string `json:"owned_paths"`
}

func InspectHistory(l Layout) (HistoryInspection, error) {
	s := HistoryInspection{GitMode: l.GitMode, OwnedPaths: append([]string(nil), ownedTrees...)}
	if l.GitMode != "managed" {
		if l.GitMode == "existing" {
			root, err := existingGitOwner(l)
			s.GitRoot, s.Initialized = root, err == nil
			return s, err
		}
		return s, nil
	}
	if err := historyTopology(l); err != nil {
		return s, err
	}
	if _, err := os.Lstat(filepath.Join(l.WorkflowRoot, ".git")); errors.Is(err, fs.ErrNotExist) {
		return s, nil
	} else if err != nil {
		return s, err
	}
	if err := validateHistoryOwner(l); err != nil {
		return s, err
	}
	s.Initialized, s.GitRoot = true, l.WorkflowRoot
	head, err := historyHead(l)
	if err != nil {
		return s, err
	}
	s.Head = head
	_, err = os.Lstat(journalPath(l))
	s.Pending = err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return s, err
	}
	return s, nil
}

// InitManaged initializes only a new, empty, explicitly managed records root.
// Existing-Git mode validates its owner without setting up or committing files.
func InitManaged(l Layout) error {
	if l.GitMode == "existing" {
		_, err := existingGitOwner(l)
		return err
	}
	if l.GitMode != "managed" {
		return fmt.Errorf("workspace init requires workflow Git mode managed or existing")
	}
	if err := historyTopology(l); err != nil {
		return err
	}
	if err := historyLayoutMarker(l, false); err != nil {
		return err
	}
	if _, err := os.Lstat(filepath.Join(l.WorkflowRoot, ".git")); err == nil {
		if err := validateHistoryOwner(l); err != nil {
			return err
		}
		return noPendingHistory(l)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	entries, err := os.ReadDir(l.WorkflowRoot)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if len(entries) != 0 {
		return fmt.Errorf("workspace init: managed records root must be empty; refusing adoption of %s", l.WorkflowRoot)
	}
	// Explicit --git-dir prevents accidentally borrowing identity from the
	// enclosing configuration/source repository before this repository exists.
	if err := historyIdentity(l); err != nil {
		return err
	}
	if err := historyLayoutMarker(l, true); err != nil {
		return err
	}
	if err := writepoint.MkdirAll(l.WorkflowRoot, 0o755); err != nil {
		return err
	}
	// Claim the Git directory exclusively, rather than racing a second init
	// into reinitializing and rebinding its newly created repository.
	if err := writepoint.Mkdir(filepath.Join(l.WorkflowRoot, ".git"), 0o755); err != nil {
		return fmt.Errorf("workspace init: could not claim empty managed repository: %w", err)
	}
	if _, err := historyGit(l, "init", "--", l.WorkflowRoot); err != nil {
		return err
	}
	lock, err := historyLock(l)
	if err != nil {
		return err
	}
	defer lock.Release()
	entries, err = os.ReadDir(l.WorkflowRoot)
	if err != nil {
		return err
	}
	if len(entries) != 1 || entries[0].Name() != ".git" {
		return fmt.Errorf("workspace init: records root was populated during initialization; refusing adoption")
	}
	owner, err := json.MarshalIndent(expectedHistoryOwner(l), "", "  ")
	if err != nil {
		return err
	}
	if err := writepoint.WriteFile(filepath.Join(l.WorkflowRoot, ownershipFile), append(owner, '\n'), 0o644); err != nil {
		return err
	}
	if err := writepoint.WriteFile(filepath.Join(l.WorkflowRoot, ".gitignore"), []byte(historyIgnore), 0o644); err != nil {
		return err
	}
	paths := make(map[string]string)
	for _, p := range []string{ownershipFile, ".gitignore"} {
		paths[p], err = historyFileHash(l, p)
		if err != nil {
			return err
		}
	}
	return recordHistory(l, paths, "Initialize managed workflow history")
}

// RunMutation is the shared outer boundary for onto and to mutations. A failed
// callback may have completed durable multi-hop progress, which is still saved.
func RunMutation(configRoot, label string, mutate func() error, scopes ...MutationScope) error {
	return runMutation(configRoot, label, func(Layout) (MutationScope, error) {
		if len(scopes) != 1 {
			return MutationScope{}, fmt.Errorf("workspace history: automatic mutation requires one explicit write scope")
		}
		return scopes[0], scopes[0].validate()
	}, mutate)
}

func runMutation(configRoot, label string, resolve func(Layout) (MutationScope, error), mutate func() error) error {
	if _, err := os.Lstat(filepath.Join(configRoot, "homonto.toml")); errors.Is(err, fs.ErrNotExist) {
		return mutate()
	}
	l, err := LoadRoot(configRoot)
	if err != nil {
		return err
	}
	return runLayoutMutation(l, label, resolve, mutate)
}

// RunLayoutMutation preserves an explicitly selected config filename while
// sharing the same scoped managed-history boundary as native workflow commands.
func RunLayoutMutation(l Layout, label string, mutate func() error, scope MutationScope) error {
	return runLayoutMutation(l, label, func(Layout) (MutationScope, error) {
		return scope, scope.validate()
	}, mutate)
}

func runLayoutMutation(l Layout, label string, resolve func(Layout) (MutationScope, error), mutate func() error) error {
	if l.GitMode != "managed" {
		return mutate()
	}
	if strings.TrimSpace(label) == "" {
		return fmt.Errorf("workspace history: mutation label must not be empty")
	}
	return withHistory(l, func() error {
		scope, err := resolve(l)
		if err != nil {
			return err
		}
		before, err := scope.snapshot(l)
		if err != nil {
			return err
		}
		base, err := historyHead(l)
		if err != nil {
			return err
		}
		// Persist intent before entering any handler. A killed process leaves an
		// explicitly interrupted operation, even if it never reached Git staging.
		intent := historyJournal{Version: 3, Base: base, Message: label, Scope: &scope, Before: before}
		if err := writeHistoryJournal(l, intent); err != nil {
			return err
		}
		opErr := mutate()
		if errors.Is(opErr, errArchiveChanged) {
			return fmt.Errorf("workspace history intent pending; run homonto workspace recover after inspecting the archive conflict: %w", opErr)
		}
		after, err := scope.snapshot(l)
		if err != nil {
			return errors.Join(opErr, fmt.Errorf("workspace history intent pending; run homonto workspace recover: %w", err))
		}
		historyErr := recordHistory(l, changedHistoryPaths(before, after), label, &intent)
		if historyErr != nil {
			historyErr = fmt.Errorf("workspace history pending; run homonto workspace recover: %w", historyErr)
		}
		return errors.Join(opErr, historyErr)
	})
}

// Checkpoint records manual edits in selected workflow-relative paths. No
// selection means the explicit owned set, never the entire Git working tree.
func Checkpoint(l Layout, paths []string, message string) error {
	if strings.TrimSpace(message) == "" {
		return fmt.Errorf("workspace checkpoint: --message must not be empty")
	}
	selected := make([]string, 0, len(paths))
	for _, p := range paths {
		p = filepath.ToSlash(p)
		if !safeHistoryPath(p) || !ownedHistoryPath(p) {
			return fmt.Errorf("workspace checkpoint: path %q is not an owned workflow record", p)
		}
		selected = append(selected, p)
	}
	return withHistory(l, func() error {
		before, err := historyTree(l, "HEAD")
		if err != nil {
			return err
		}
		after, err := historySnapshot(l)
		if err != nil {
			return err
		}
		// Working fingerprints and Git object IDs are different representations.
		// Select candidates here; recordHistory compares normalized entries to HEAD.
		changed := after
		for p := range before {
			if _, ok := changed[p]; !ok {
				changed[p] = ""
			}
		}
		for p := range changed {
			keep := ownedHistoryPath(p) && len(selected) == 0
			for _, s := range selected {
				keep = keep || p == s || strings.HasPrefix(p, s+"/")
			}
			if !keep || !ownedHistoryPath(p) {
				delete(changed, p)
			}
		}
		return recordHistory(l, changed, message)
	})
}

// RecoverHistory retries an exact prepared checkpoint, refusing subsequent edits.
// An interrupted pre-write intent instead records the current scoped delta with
// an explicit recovery label; it never asserts successful operation completion.
func RecoverHistory(l Layout) error {
	if err := validateHistoryOwner(l); err != nil {
		return err
	}
	lock, err := historyLock(l)
	if err != nil {
		return err
	}
	defer lock.Release()
	j, err := readHistoryJournal(l)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("workspace recover: no pending history checkpoint")
	}
	if err != nil {
		return err
	}
	if j.Version == 3 {
		head, err := historyHead(l)
		if err != nil {
			return err
		}
		if head != j.Base {
			return fmt.Errorf("workspace history: HEAD moved from interrupted mutation base")
		}
		if err := historyIndex(l, nil); err != nil {
			return err
		}
		if err := historyIdentity(l); err != nil {
			return err
		}
		after, err := j.Scope.snapshot(l)
		if err != nil {
			return err
		}
		// Recovery accepts only the explicit scope. It cannot prove whether an
		// editor touched that scope after the crash, nor that the operation finished.
		return recordHistory(l, changedHistoryPaths(j.Before, after), "Recover interrupted operation: "+j.Message, &j)
	}
	if err := verifyHistoryFiles(l, j.Paths); err != nil {
		return err
	}
	head, err := historyHead(l)
	if err != nil {
		return err
	}
	if head != j.Base {
		// A crash after a successful commit but before journal removal is safe
		// to acknowledge only when that exact single commit can be proved.
		if err := verifyHistoryCommit(l, j); err != nil {
			return err
		}
		if err := historyIndex(l, nil); err != nil {
			return err
		}
		return writepoint.Remove(journalPath(l))
	}
	if err := historyIndex(l, j.GitPaths); err != nil {
		return err
	}
	if err := historyIdentity(l); err != nil {
		return err
	}
	return finishHistory(l, j)
}

func withHistory(l Layout, fn func() error) error {
	if err := validateHistoryOwner(l); err != nil {
		return err
	}
	lock, err := historyLock(l)
	if err != nil {
		return err
	}
	defer lock.Release()
	if err := noPendingHistory(l); err != nil {
		return err
	}
	if err := historyIndex(l, nil); err != nil {
		return err
	}
	if err := historyIdentity(l); err != nil {
		return err
	}
	return fn()
}
