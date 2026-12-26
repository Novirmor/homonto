package projection

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Novirmor/homonto/internal/adapter"
	"github.com/Novirmor/homonto/internal/fsutil"
	"github.com/Novirmor/homonto/internal/opid"
	"github.com/Novirmor/homonto/internal/snapshot"
	"github.com/Novirmor/homonto/internal/state"
)

// ApplySnapshot runs Apply under a journaled transaction (ADR 0030): every
// state partition's before/after checkpoints and the managed disk before-
// surface (links, copies, the remote lock) are recorded before the first
// write; an ordinary failure rolls back; success leaves a committed journal
// that `homonto undo` can reverse. The operation ID is returned.
func (e *Projector) ApplySnapshot(ctx context.Context, sets []adapter.ChangeSet) (string, error) {
	ops := opid.New()
	applyID := ops.NewID()
	j := &snapshot.Journal{
		SchemaVersion: snapshot.SchemaVersion,
		ApplyID:       applyID,
		Status:        snapshot.StatusPrepared,
		Started:       snapshot.Now(),
		Tool:          strings.Join(e.adapterTools(), ","),
	}
	blobs := snapshot.NewBlobStore(snapshot.BlobDir(e.StateDir, applyID))

	// Checkpoint every state partition (before).
	parts := append([]*state.State{e.State}, e.repoStates()...)
	names := append([]string{""}, e.repoNames()...)
	for i, st := range parts {
		p := snapshot.Partition{
			Path:   stateFileName(e.StateDir, names[i]),
			Before: snapshot.PartitionState(st),
		}
		j.Partitions = append(j.Partitions, p)
	}
	// Checkpoint the managed disk before-surface from the plan's changes.
	if err := recordDiskBefore(e, sets, blobs, j); err != nil {
		return "", err
	}
	if err := j.Save(e.StateDir); err != nil {
		return "", err
	}

	// Run the ordinary apply, tracking per-changeset progress. On failure,
	// roll back everything reversible and mark the journal.
	applyErr := e.applyTracked(sets, j)
	if applyErr != nil {
		rbErr := e.RollbackSnapshot(applyID)
		if rbErr != nil {
			return applyID, fmt.Errorf("apply failed (%w) and rollback failed (%w); run `homonto recover %s`", applyErr, rbErr, applyID)
		}
		return applyID, applyErr
	}
	// Record after checkpoints and finish committed.
	for i, st := range parts {
		j.Partitions[i].After = snapshot.PartitionState(st)
	}
	j.Status = snapshot.StatusCommitted
	j.Finished = snapshot.Now()
	for i := range j.Changesets {
		j.Changesets[i].State = snapshot.EntryCommitted
	}
	if err := j.Save(e.StateDir); err != nil {
		return applyID, err
	}
	if err := snapshot.Retain(e.StateDir, 10); err != nil {
		return applyID, err
	}
	return applyID, nil
}

// repoStates returns every named partition's state.
func (e *Projector) repoStates() []*state.State {
	var out []*state.State
	for _, t := range e.RepoTargets {
		out = append(out, t.State)
	}
	return out
}

// repoNames returns the declared repo names in adapter-label order.
func (e *Projector) repoNames() []string {
	var out []string
	for _, t := range e.RepoTargets {
		out = append(out, t.Name)
	}
	return out
}

// stateFileName resolves a partition's state file name ("" = main).
func stateFileName(stateDir, repo string) string {
	if repo == "" {
		return filepath.Join(stateDir, "state.json")
	}
	return filepath.Join(stateDir, "state."+repo+".json")
}

// recordDiskBefore snapshots the disk facts the plan's changes will touch:
// link targets, copy content blobs, and the remote lock. Structured keys
// restore through a synthetic reverse apply, so no doc snapshot is needed.
func recordDiskBefore(e *Projector, sets []adapter.ChangeSet, blobs *snapshot.BlobStore, j *snapshot.Journal) error {
	for _, cs := range sets {
		for _, c := range cs.Changes {
			switch {
			case strings.HasPrefix(c.Key, "skill."), strings.HasPrefix(c.Key, "command."), strings.HasPrefix(c.Key, "subagent."):
				for _, dst := range linkDsts(e, cs.Tool, c) {
					tgt, err := os.Readlink(dst)
					if err != nil && !errors.Is(err, os.ErrNotExist) {
						return fmt.Errorf("snapshot: checkpoint link: %w", err)
					}
					j.Disk = append(j.Disk, snapshot.DiskOp{Kind: snapshot.MutLink, Path: dst, Fact: tgt})
				}
			case strings.HasPrefix(c.Key, "subagentcopy."):
				dst := c.Old
				if dst == "" {
					dst = c.New
				}
				if err := recordFileBefore(j, blobs, snapshot.MutCopy, dst); err != nil {
					return err
				}
			case c.Key == "remote.lock" || strings.HasPrefix(c.Key, "remote."):
				// The remote lock file is the revocation/activation record.
				lockPath := filepath.Join(e.RemoteRoot, "lock.json")
				if err := recordFileBefore(j, blobs, snapshot.MutRemoteLock, lockPath); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// Only absence authorizes deletion on rollback. A failed read does not.
func recordFileBefore(j *snapshot.Journal, blobs *snapshot.BlobStore, kind snapshot.MutationKind, path string) error {
	op := snapshot.DiskOp{Kind: kind, Path: path}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		j.Disk = append(j.Disk, op)
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("snapshot: expected regular file at %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	op.Blob, err = blobs.Put(data)
	if err != nil {
		return err
	}
	j.Disk = append(j.Disk, op)
	return nil
}

// stateFor resolves an adapter label to its state partition and the state key
// recorded inside that partition. Repo adapters add @<repo> to their adapter
// label, while their partition keeps the base adapter key.
func stateFor(e *Projector, tool string) (*state.State, string) {
	for _, t := range e.RepoTargets {
		if t.Adapter.Name() == tool {
			key, _ := strings.CutSuffix(tool, "@"+t.Name)
			return t.State, key
		}
	}
	return e.State, tool
}

// linkDsts names every place a link change writes: where the link is recorded
// now, and where a create or a scope switch puts it.
func linkDsts(e *Projector, tool string, c adapter.Change) []string {
	var out []string
	if dst, ok := recordedLinkDst(e, tool, c.Key); ok {
		out = append(out, dst)
	}
	if dst, _, ok := strings.Cut(c.New, " -> "); ok && !slices.Contains(out, dst) {
		out = append(out, dst)
	}
	return out
}

// recordedLinkDst recovers a link key's recorded destination from state.
func recordedLinkDst(e *Projector, tool, key string) (string, bool) {
	st, stateTool := stateFor(e, tool)
	if st == nil {
		return "", false
	}
	entry, ok := st.Get(stateTool, key)
	if !ok {
		return "", false
	}
	dst, _, found := strings.Cut(entry.Desired, " -> ")
	if !found {
		return "", false
	}
	return dst, true
}

// applyTracked runs the per-adapter apply loop, marking each changeset
// prepared before and committed after its adapter writes.
func (e *Projector) applyTracked(sets []adapter.ChangeSet, j *snapshot.Journal) error {
	byName := map[string]adapter.Adapter{}
	for _, a := range e.Adapters {
		byName[a.Name()] = a
	}
	pair := map[string]RepoTarget{}
	for _, t := range e.RepoTargets {
		byName[t.Adapter.Name()] = t.Adapter
		pair[t.Adapter.Name()] = t
	}
	enrich := e.enrichApply()
	for _, cs := range sets {
		a, ok := byName[cs.Tool]
		if !ok {
			continue
		}
		// Resolve secrets up front, exactly like the plain path.
		for _, c := range cs.Changes {
			if c.Action == "noop" || c.Action == "delete" || c.Action == "adopt" {
				continue
			}
			if _, err := e.Resolver.Resolve(c.New); err != nil {
				return err
			}
		}
		j.Changesets = append(j.Changesets, snapshot.ChangesetState{Tool: cs.Tool, State: snapshot.EntryPrepared})
		if err := j.Save(e.StateDir); err != nil {
			return err
		}
		st, repo := e.State, ""
		if t, isRepo := pair[cs.Tool]; isRepo {
			st, repo = t.State, t.Name
		}
		post := enrich(cs, st)
		if err := a.Apply(e.Cfg, cs, e.Resolver, st); err != nil {
			return fmt.Errorf("%s: %w", cs.Tool, err)
		}
		post()
		if err := saveTrackedPartition(e.StateDir, repo, st, j); err != nil {
			return fmt.Errorf("%s: save state: %w", cs.Tool, err)
		}
		for i := range j.Changesets {
			if j.Changesets[i].Tool == cs.Tool {
				j.Changesets[i].State = snapshot.EntryCommitted
			}
		}
		if err := j.Save(e.StateDir); err != nil {
			return err
		}
	}
	e.recordVersions()
	if err := e.State.Save(e.StateDir); err != nil {
		return err
	}
	return nil
}

// Persist the intended image before replacing state. The caller saves the
// committed image together with the changeset marker.
func saveTrackedPartition(dir, repo string, st *state.State, j *snapshot.Journal) error {
	path := stateFileName(dir, repo)
	for i := range j.Partitions {
		p := &j.Partitions[i]
		if p.Path != path {
			continue
		}
		next := snapshot.PartitionState(st)
		p.Pending = &next
		if err := j.Save(dir); err != nil {
			return err
		}
		var err error
		if repo == "" {
			err = st.Save(dir)
		} else {
			err = st.SaveNamed(dir, repo)
		}
		if err != nil {
			return err
		}
		p.After, p.Pending = next, nil
		return nil
	}
	return fmt.Errorf("snapshot: missing checkpoint for %s", path)
}

// RollbackSnapshot restores the before-state of an incomplete journal: state
// partitions, links, copies, and the remote lock. It never touches revoked
// remote content beyond restoring the lock record itself (activation is
// re-validated on the next apply).
func (e *Projector) RollbackSnapshot(applyID string) error {
	j, ok, err := snapshot.Load(e.StateDir, applyID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("snapshot: no journal %s", applyID)
	}
	if j.Status != snapshot.StatusPrepared {
		return fmt.Errorf("snapshot: journal %s is %s, not rollback-able", applyID, j.Status)
	}
	if err := restoreAll(e, j, false); err != nil {
		return err
	}
	return finishRollback(e.StateDir, j)
}

func finishRollback(stateDir string, j *snapshot.Journal) error {
	j.Status = snapshot.StatusRolledBack
	j.Finished = snapshot.Now()
	for i := range j.Changesets {
		j.Changesets[i].State = snapshot.EntryRolledBack
	}
	return j.Save(stateDir)
}

// RecoverSnapshot verifies every on-disk partition against its checkpoints
// before restoring anything. Called under the process lock.
func (e *Projector) RecoverSnapshot(applyID string) error {
	j, ok, err := snapshot.Load(e.StateDir, applyID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("snapshot: no journal %s", applyID)
	}
	if j.Status != snapshot.StatusPrepared {
		return fmt.Errorf("snapshot: journal %s is %s; nothing to recover", applyID, j.Status)
	}
	// Verify the partition images match their journal states.
	for _, p := range j.Partitions {
		st, err := loadSnapshotPartition(e, p.Path)
		if err != nil {
			return err
		}
		cur := snapshot.PartitionState(st)
		if snapshot.EqualEntries(cur, p.Before) || (p.After != nil && snapshot.EqualEntries(cur, p.After)) ||
			(p.Pending != nil && snapshot.EqualEntries(cur, *p.Pending)) {
			continue
		}
		return fmt.Errorf("snapshot: %s matches no recorded checkpoint; manual inspection required", p.Path)
	}
	if err := restoreAll(e, j, false); err != nil {
		return err
	}
	return finishRollback(e.StateDir, j)
}

// UndoSnapshot reverses a committed journal. Every managed after-image must
// still match the journal's record — a user edit in between makes the undo
// refuse with zero mutation.
func (e *Projector) UndoSnapshot(applyID string) error {
	j, ok, err := snapshot.Load(e.StateDir, applyID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("snapshot: no journal %s", applyID)
	}
	if j.Status != snapshot.StatusCommitted {
		return fmt.Errorf("snapshot: journal %s is %s; only committed journals undo", applyID, j.Status)
	}
	// Verify the AFTER-images against DISK, freshly loaded — the in-memory
	// states reflect the apply, not a subsequent user edit.
	for _, p := range j.Partitions {
		st, err := loadSnapshotPartition(e, p.Path)
		if err != nil {
			return err
		}
		cur := snapshot.PartitionState(st)
		if !snapshot.EqualEntries(cur, p.After) {
			return fmt.Errorf("snapshot: %s changed since the apply; refusing to undo over a user edit", p.Path)
		}
	}
	// The state still names this apply's values; the files must hold them too.
	findings, failed := e.observeDrift()
	if err := errors.Join(failed...); err != nil {
		return fmt.Errorf("snapshot: cannot check for user edits: %w", err)
	}
	if len(findings) > 0 {
		f := findings[0]
		return fmt.Errorf("snapshot: %s %s was edited or removed since the apply; refusing to undo over a user edit (`homonto status` lists every change)", f.adapter, f.key)
	}
	if err := restoreAll(e, j, true); err != nil {
		return err
	}
	j.Status = snapshot.StatusRolledBack
	j.Finished = snapshot.Now()
	return j.Save(e.StateDir)
}

// loadSnapshotPartition reads the exact partition recorded by a journal. A
// named repository partition is not state.json; loading it as the main state
// would make undo compare the wrong repository's after-image.
func loadSnapshotPartition(e *Projector, path string) (*state.State, error) {
	if path == stateFileName(e.StateDir, "") {
		return state.Load(e.StateDir)
	}
	for _, t := range e.RepoTargets {
		if path == stateFileName(e.StateDir, t.Name) {
			return state.LoadNamed(e.StateDir, t.Name)
		}
	}
	return nil, fmt.Errorf("snapshot: journal references unknown state partition %s", path)
}

// stateAt loads the partition at a state file path (main or named).
func stateAt(e *Projector, path string) *state.State {
	if path == stateFileName(e.StateDir, "") {
		return e.State
	}
	for _, t := range e.RepoTargets {
		if path == stateFileName(e.StateDir, t.Name) {
			return t.State
		}
	}
	return nil
}

// restoreAll restores the before-state: disk facts, a synthetic reverse
// apply for structured keys (disk only — it re-records state to the config's
// values, which is why partitions are restored LAST), then partitions.
func restoreAll(e *Projector, j *snapshot.Journal, structured bool) error {
	blobs := snapshot.NewBlobStore(snapshot.BlobDir(e.StateDir, j.ApplyID))
	// A real file where a link is restored is the user's. Check every link
	// before the first write, so a refusal changes nothing.
	for _, op := range j.Disk {
		if op.Kind != snapshot.MutLink || op.Path == "" {
			continue
		}
		info, err := os.Lstat(op.Path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err == nil && info.Mode()&os.ModeSymlink == 0 {
			return fmt.Errorf("snapshot: %s is no longer a symlink; move it away and retry", op.Path)
		}
	}
	// Disk facts first.
	for _, op := range j.Disk {
		switch op.Kind {
		case snapshot.MutLink:
			if err := restoreLink(op); err != nil {
				return err
			}
		case snapshot.MutCopy:
			if err := restoreFile(blobs, op, 0o644); err != nil {
				return err
			}
		case snapshot.MutRemoteLock:
			if err := restoreFile(blobs, op, 0o600); err != nil {
				return err
			}
		}
	}
	if structured {
		if err := e.reverseApplyStructured(); err != nil {
			return err
		}
	}
	// State partitions last: the reverse apply re-records state to the
	// config's current values; the before checkpoints must win.
	for _, p := range j.Partitions {
		st := stateAt(e, p.Path)
		if st == nil {
			continue
		}
		snapshot.ApplyPartition(st, p.Before)
	}
	// Persist restored partitions.
	if err := e.State.Save(e.StateDir); err != nil {
		return err
	}
	for _, t := range e.RepoTargets {
		if err := t.State.SaveNamed(e.StateDir, t.Name); err != nil {
			return err
		}
	}
	return nil
}

// restoreLink returns a link to its before target (or removes it when it did
// not exist). Only managed links are touched.
func restoreLink(op snapshot.DiskOp) error {
	if op.Path == "" {
		return nil
	}
	if op.Fact == "" {
		return removeIfPresent(op.Path)
	}
	// Re-link to the recorded before target, which may be a relative or
	// absolute spelling; os.Symlink writes it as-is (relative to the link's
	// own dir, exactly as the original apply did).
	if err := removeIfPresent(op.Path); err != nil {
		return err
	}
	return os.Symlink(op.Fact, op.Path)
}

// A previous recovery attempt may have already removed this entry.
func removeIfPresent(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func restoreFile(blobs *snapshot.BlobStore, op snapshot.DiskOp, mode os.FileMode) error {
	if op.Blob == "" {
		return removeIfPresent(op.Path)
	}
	data, err := blobs.Get(op.Blob)
	if err != nil {
		return err
	}
	return fsutil.WriteControlPlane(op.Path, data, mode)
}

// reverseApplyStructured re-projects the before desired values for the
// structured keys (mcp./setting./tui./plugin.) through the adapter's own
// Apply — the same deterministic writer that made the change, now with the
// before-state restored.
func (e *Projector) reverseApplyStructured() error {
	// Journal changesets do not carry keys, so reconstruct the reverse from the
	// restored state: its drift from the current disk is the reverse plan.
	// The reverse surface is the restored state vs the current disk: plan and
	// apply. Secrets re-resolve from the unresolved before values.
	sets, err := e.Plan()
	if err != nil {
		return fmt.Errorf("snapshot: re-plan for reverse apply: %w", err)
	}
	var structured []adapter.ChangeSet
	for _, s := range sets {
		var kept []adapter.Change
		for _, c := range s.Changes {
			if !isStructuredKey(c.Key) {
				continue
			}
			kept = append(kept, c)
		}
		if len(kept) > 0 {
			structured = append(structured, adapter.ChangeSet{Tool: s.Tool, Changes: kept})
		}
	}
	for _, cs := range structured {
		a := e.adapterFor(cs.Tool)
		if a == nil {
			continue
		}
		if t, isRepo := e.repoPairFor(cs.Tool); isRepo {
			if err := a.Apply(e.Cfg, cs, e.Resolver, t.State); err != nil {
				return fmt.Errorf("%s: reverse apply: %w", cs.Tool, err)
			}
			if err := t.State.SaveNamed(e.StateDir, t.Name); err != nil {
				return err
			}
			continue
		}
		if err := a.Apply(e.Cfg, cs, e.Resolver, e.State); err != nil {
			return fmt.Errorf("%s: reverse apply: %w", cs.Tool, err)
		}
		if err := e.State.Save(e.StateDir); err != nil {
			return err
		}
	}
	return nil
}

func isStructuredKey(key string) bool {
	for _, p := range []string{"mcp.", "projmcp.", "setting.", "projsetting.", "tui.", "plugin."} {
		if strings.HasPrefix(key, p) {
			return true
		}
	}
	return false
}

func (e *Projector) adapterFor(tool string) adapter.Adapter {
	for _, a := range e.Adapters {
		if a.Name() == tool {
			return a
		}
	}
	for _, t := range e.RepoTargets {
		if t.Adapter.Name() == tool {
			return t.Adapter
		}
	}
	return nil
}

func (e *Projector) repoPairFor(tool string) (RepoTarget, bool) {
	for _, t := range e.RepoTargets {
		if t.Adapter.Name() == tool {
			return t, true
		}
	}
	return RepoTarget{}, false
}

// IncompleteSnapshots lists prepared journals (interrupted or failed before
// rollback completed) — doctor reports these with the recover command.
func (e *Projector) IncompleteSnapshots() ([]string, error) {
	ids, err := snapshot.List(e.StateDir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, id := range ids {
		j, ok, err := snapshot.Load(e.StateDir, id)
		if err != nil {
			return nil, err
		}
		if ok && j.Status == snapshot.StatusPrepared {
			out = append(out, id)
		}
	}
	return out, nil
}
