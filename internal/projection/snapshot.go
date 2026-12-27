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
	"github.com/Novirmor/homonto/internal/adapter/mcpdoc"
	"github.com/Novirmor/homonto/internal/adapter/registry"
	"github.com/Novirmor/homonto/internal/config"
	"github.com/Novirmor/homonto/internal/copyfile"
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
	for _, set := range sets {
		for _, change := range set.Changes {
			switch e.effect(set.Tool, change.Key) {
			case adapter.LinkEffect, adapter.AgentLinkEffect, adapter.CopyEffect, adapter.FileEffect, adapter.SharedEntryEffect, adapter.StructuredEffect, adapter.RemoteEffect:
			default:
				return "", fmt.Errorf("snapshot: unknown effect for %s %s", set.Tool, change.Key)
			}
		}
	}
	// On first install the catalog is an empty cache. Populate it before
	// checkpointing: copies need the rendered bytes, and the journal must
	// expect the tool-specific link target rather than the cold-plan fallback.
	// Never replace an existing catalog outside the journal.
	if e.State.CatalogVersionRecorded() == "" && e.CatalogRoot != "" {
		var err error
		sets, err = e.prepareFirstCatalog(sets)
		if err != nil {
			return "", err
		}
	}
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

func (e *Projector) prepareFirstCatalog(sets []adapter.ChangeSet) ([]adapter.ChangeSet, error) {
	if !slices.ContainsFunc(sets, func(cs adapter.ChangeSet) bool {
		return slices.ContainsFunc(cs.Changes, func(c adapter.Change) bool {
			effect := e.effect(cs.Tool, c.Key)
			return effect == adapter.LinkEffect || effect == adapter.AgentLinkEffect || effect == adapter.CopyEffect
		})
	}) {
		return sets, nil
	}
	if err := e.preflightCatalogRoots(); err != nil {
		return nil, err
	}
	for _, root := range []string{e.CatalogRoot, e.CommandCatalogRoot, e.SubagentCatalogRoot, e.PluginCatalogRoot} {
		entries, err := os.ReadDir(root)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if len(entries) != 0 {
			return sets, nil
		}
	}
	if err := e.runtime().Preflight(); err != nil {
		return nil, err
	}
	if err := e.materializeCatalog(); err != nil {
		return nil, err
	}
	if e.State.CatalogVersionRecorded() == "" {
		return sets, nil
	}
	// Only refresh the targets of already planned subagent links. Do not
	// add actions or adapters to the plan the user confirmed.
	sets = slices.Clone(sets)
	for i, cs := range sets {
		if !slices.ContainsFunc(cs.Changes, func(c adapter.Change) bool { return e.effect(cs.Tool, c.Key) == adapter.AgentLinkEffect }) {
			continue
		}
		a := e.adapterFor(cs.Tool)
		if a == nil {
			return nil, fmt.Errorf("snapshot: missing adapter %s", cs.Tool)
		}
		st, _ := stateFor(e, cs.Tool)
		fresh, err := a.Plan(e.Cfg, st)
		if err != nil {
			return nil, err
		}
		targets := make(map[string]adapter.Change)
		for _, c := range fresh.Changes {
			if e.effect(cs.Tool, c.Key) == adapter.AgentLinkEffect {
				targets[c.Key] = c
			}
		}
		sets[i].Changes = slices.Clone(cs.Changes)
		for n, c := range cs.Changes {
			if e.effect(cs.Tool, c.Key) != adapter.AgentLinkEffect {
				continue
			}
			target, ok := targets[c.Key]
			if !ok || target.Action != c.Action || target.Old != c.Old {
				return nil, fmt.Errorf("snapshot: %s %s changed during catalog preparation; re-run plan", cs.Tool, c.Key)
			}
			sets[i].Changes[n].New = target.New
		}
	}
	return sets, nil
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
			switch e.effect(cs.Tool, c.Key) {
			case adapter.LinkEffect, adapter.AgentLinkEffect:
				for _, op := range linkOps(e, cs.Tool, c) {
					tgt, err := os.Readlink(op.Path)
					if err != nil && !errors.Is(err, os.ErrNotExist) {
						return fmt.Errorf("snapshot: checkpoint link: %w", err)
					}
					op.Fact = tgt
					j.Disk = append(j.Disk, op)
				}
			case adapter.SharedEntryEffect:
				source, ok := e.adapterFor(cs.Tool).(interface {
					MCPCheckpoint(*config.Config, *state.State, adapter.Change) ([]mcpdoc.Edit, error)
				})
				if !ok {
					return fmt.Errorf("snapshot: missing MCP checkpoint for %s", cs.Tool)
				}
				st, _ := stateFor(e, cs.Tool)
				edits, err := source.MCPCheckpoint(e.Cfg, st, c)
				if err != nil {
					return err
				}
				j.MCP = append(j.MCP, edits...)
			case adapter.CopyEffect, adapter.FileEffect:
				if c.Action == adapter.ActionAdopt || c.Action == adapter.ActionNoop {
					continue
				}
				for _, dst := range slices.Compact([]string{c.Old, c.New}) {
					if dst != "" {
						if err := recordFileBefore(j, blobs, snapshot.MutCopy, dst); err != nil {
							return err
						}
						j.Disk[len(j.Disk)-1].Vacated = dst != c.New
					}
				}
			case adapter.RemoteEffect:
				// The remote lock file is the revocation/activation record.
				lockPath := e.remoteLockPath()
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

// linkOps records intent before the first write, including the absence left
// behind at the old destination of a scope switch.
func linkOps(e *Projector, tool string, c adapter.Change) []snapshot.DiskOp {
	if c.Action == adapter.ActionNoop || c.Action == adapter.ActionAdopt || c.Cause == adapter.CauseRelease {
		return nil
	}
	old, _ := recordedLinkDst(e, tool, c.Key)
	dst, target, paired := strings.Cut(c.New, " -> ")
	if !paired {
		// In-place relinks carry just the target; deletes carry no new value.
		dst, target = old, c.New
	}
	var ops []snapshot.DiskOp
	if old != "" && old != dst {
		ops = append(ops, snapshot.DiskOp{Kind: snapshot.MutLink, Path: old})
	}
	if dst != "" {
		ops = append(ops, snapshot.DiskOp{Kind: snapshot.MutLink, Path: dst, LinkAfter: target})
	}
	return ops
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
		// Record the action (notably adoption) under the same partition-local
		// tool name that Apply uses to store the entry.
		local := cs
		local.Tool, _, _ = strings.Cut(cs.Tool, "@")
		post := enrich(local, st)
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
	// Removing the final resource drops the harness from activeHarness on
	// the next invocation. Rebuild journal adapters before drift checks and
	// replay, without enabling them for future plans on this projector.
	replay := *e
	replay.Adapters = slices.Clone(e.Adapters)
	replay.RepoTargets = slices.Clone(e.RepoTargets)
	for _, step := range j.Changesets {
		if err := replay.ensureSnapshotAdapter(step.Tool); err != nil {
			return err
		}
	}
	e = &replay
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
		// Pre-merge journals restore the entire MCP file. The current drift
		// check only covers the server and would miss a newly added sibling.
		legacyCopy := func(path string) bool {
			return slices.ContainsFunc(j.Disk, func(op snapshot.DiskOp) bool {
				return op.Kind == snapshot.MutCopy && op.Path == path
			})
		}
		if mcp := p.After[config.HarnessGeneric]["genfile.mcp"]; filepath.IsAbs(mcp.Desired) && legacyCopy(mcp.Desired) {
			data, err := os.ReadFile(mcp.Desired)
			if err != nil || copyfile.Hash(data) != mcp.Applied {
				return fmt.Errorf("snapshot: refusing to restore an older whole-file snapshot over changes to %s", mcp.Desired)
			}
		}
		// Drift checks only see current destinations, not files that
		// reappeared at a removed or relocated generic path.
		for key, old := range p.Before[config.HarnessGeneric] {
			// A shared MCP document may remain after the managed entry moves.
			// Older journals still own a whole file through a MutCopy op.
			if key == "genfile.mcp" && !legacyCopy(old.Desired) {
				continue
			}
			if !(strings.HasPrefix(key, "genfile.") || strings.HasPrefix(key, "subagentcopy.")) ||
				old.Desired == p.After[config.HarnessGeneric][key].Desired {
				continue
			}
			if _, err := os.Lstat(old.Desired); !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("snapshot: expected %s to be absent; refusing to undo over a user edit", old.Desired)
			}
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

// restoreAll checks every link before writing, then restores managed documents
// on undo, disk facts and finally the state partitions.
func restoreAll(e *Projector, j *snapshot.Journal, undo bool) error {
	blobs := snapshot.NewBlobStore(snapshot.BlobDir(e.StateDir, j.ApplyID))
	for _, edit := range j.MCP {
		if err := edit.Check(e.ProjectRoot, !undo); err != nil {
			return err
		}
	}
	// A removed or relocated link no longer has a state entry at its old
	// path. Check those paths too, before restoring anything.
	for _, op := range j.Disk {
		if rel, err := filepath.Rel(e.ProjectRoot, op.Path); err == nil && filepath.IsLocal(rel) {
			if err := fsutil.RequireRealParents(e.ProjectRoot, filepath.Dir(op.Path)); err != nil {
				return err
			}
		}
		if undo && op.Vacated {
			if _, err := os.Lstat(op.Path); !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("snapshot: expected %s to be absent; refusing to undo over a user edit", op.Path)
			}
		}
		if op.Kind != snapshot.MutLink || op.Path == "" {
			continue
		}
		if _, err := checkLink(op, undo); err != nil {
			return err
		}
	}
	if undo {
		if err := e.reverseApplyStructured(j); err != nil {
			return err
		}
	}
	for _, edit := range slices.Backward(j.MCP) {
		if err := edit.Write(e.ProjectRoot, true); err != nil {
			return err
		}
	}
	for _, op := range j.Disk {
		switch op.Kind {
		case snapshot.MutLink:
			if err := restoreLink(op, undo); err != nil {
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
	// Publish the restored state only after the disk writes succeed.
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

// checkLink returns whether the link needs restoring. Undo requires the
// committed after-image. Recovery can also see the untouched before-image
// or an interrupted unlink/relink, but never owns a third target.
func checkLink(op snapshot.DiskOp, undo bool) (bool, error) {
	target, err := os.Readlink(op.Path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("snapshot: cannot restore link: %w", err)
	}
	if !undo && (target == "" || target == op.Fact) {
		return target != op.Fact, nil
	}
	if target != op.LinkAfter {
		return false, fmt.Errorf("snapshot: unexpected link at %s; refusing to overwrite a user edit", op.Path)
	}
	return target != op.Fact, nil
}

func restoreLink(op snapshot.DiskOp, undo bool) error {
	if op.Path == "" {
		return nil
	}
	if needed, err := checkLink(op, undo); err != nil || !needed {
		return err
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
	// Deleting the last link can prune an empty command directory.
	if err := os.MkdirAll(filepath.Dir(op.Path), 0o755); err != nil {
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

// reverseApplyStructured uses the journal, not the current configuration:
// re-planning from homonto.toml would simply apply the new values again.
func (e *Projector) reverseApplyStructured(j *snapshot.Journal) error {
	type reverse struct {
		a      adapter.Adapter
		cs     adapter.ChangeSet
		tool   string
		st     *state.State
		before map[string]state.Entry
	}
	parts := make(map[*state.State]snapshot.Partition)
	for _, p := range j.Partitions {
		parts[stateAt(e, p.Path)] = p
	}
	var plan []reverse
	for _, step := range j.Changesets {
		a := e.adapterFor(step.Tool)
		if a == nil {
			return fmt.Errorf("snapshot: missing adapter %s", step.Tool)
		}
		st, tool := stateFor(e, step.Tool)
		p := parts[st]
		before, after := p.Before[tool], p.After[tool]
		structured := func(key string) bool { return e.effect(step.Tool, key) == adapter.StructuredEffect }
		cs := adapter.ChangeSet{Tool: step.Tool, Changes: reverseChanges(before, after, structured)}
		if len(cs.Changes) == 0 {
			continue
		}
		// Adapters also reconcile links and copies on every Apply. Give
		// them only document state and no resource declarations.
		scratch := &state.State{Managed: map[string]map[string]state.Entry{tool: {}}}
		for key, entry := range after {
			if structured(key) {
				scratch.Managed[tool][key] = entry
			}
		}
		if err := e.checkReverse(a, tool, cs.Changes, before); err != nil {
			return err
		}
		plan = append(plan, reverse{a, cs, tool, scratch, before})
	}
	for _, r := range plan {
		if err := r.a.Apply(&config.Config{}, r.cs, e.Resolver, r.st); err != nil {
			return fmt.Errorf("%s: reverse apply: %w", r.cs.Tool, err)
		}
		// A resolved secret may have rotated since the original apply.
		for _, c := range r.cs.Changes {
			if entry, ok := r.st.Get(r.tool, c.Key); ok && c.Action != adapter.ActionDelete {
				old := r.before[c.Key]
				old.Applied = entry.Applied
				r.before[c.Key] = old
			}
		}
	}
	return nil
}

// Resolve every reference before writing. Keys deleted by the apply are
// absent from the after-state, so observeDrift cannot see their reappearance.
func (e *Projector) checkReverse(a adapter.Adapter, tool string, changes []adapter.Change, before map[string]state.Entry) error {
	removed := map[string]state.Entry{}
	for _, c := range changes {
		if c.Action == adapter.ActionDelete {
			continue
		}
		if _, err := e.Resolver.ResolveJSON(c.New); err != nil {
			return fmt.Errorf("snapshot: resolve %s %s: %w", a.Name(), c.Key, err)
		}
		if c.Action == adapter.ActionCreate {
			removed[c.Key] = before[c.Key]
		}
	}
	if len(removed) == 0 {
		return nil
	}
	observed, err := a.ObserveHashes(&state.State{Managed: map[string]map[string]state.Entry{tool: removed}})
	if err != nil {
		return fmt.Errorf("snapshot: checking removed settings for %s: %w", a.Name(), err)
	}
	for key := range removed {
		if _, present := observed[key]; present {
			return fmt.Errorf("snapshot: %s %s reappeared since the apply; refusing to undo over a user edit", a.Name(), key)
		}
	}
	return nil
}

func reverseChanges(before, after map[string]state.Entry, structured func(string) bool) []adapter.Change {
	var changes []adapter.Change
	var retiredTUI bool
	for key, old := range before {
		if !structured(key) {
			continue
		}
		// OpenCode 1 terminal keys are retired in state only (ADR 0081).
		// Never replay them against either tui.json or the new cli.json.
		if strings.HasPrefix(key, "tui.") && !strings.HasPrefix(key, "tui.cli.") {
			retiredTUI = true
			continue
		}
		cur, ok := after[key]
		if ok && old.Desired == cur.Desired && old.Applied == cur.Applied {
			continue
		}
		action := adapter.ActionUpdate
		if !ok {
			action = adapter.ActionCreate
		}
		changes = append(changes, adapter.Change{Key: key, Action: action, New: old.Desired})
	}
	for key, cur := range after {
		if _, existed := before[key]; existed || !structured(key) {
			continue
		}
		if retiredTUI && strings.HasPrefix(key, "tui.cli.") {
			continue // leave the migrated V2 settings available for re-adoption
		}
		if cur.LastEvent != nil && cur.LastEvent.Action == string(adapter.ActionAdopt) {
			continue // adoption took ownership without writing the user's value
		}
		changes = append(changes, adapter.Change{Key: key, Action: adapter.ActionDelete})
	}
	slices.SortFunc(changes, func(a, b adapter.Change) int { return strings.Compare(a.Key, b.Key) })
	return changes
}

func (e *Projector) effect(tool, key string) adapter.Effect {
	if d, ok := e.adapterFor(tool).(adapter.EffectDescriber); ok {
		return d.SnapshotEffect(key)
	}
	return adapter.UnknownEffect
}

func (e *Projector) ensureSnapshotAdapter(tool string) error {
	if e.adapterFor(tool) != nil {
		return nil
	}
	id, repo, named := strings.Cut(tool, "@")
	deps := e.adapterDeps
	if named {
		dir, ok := e.Cfg.RepoDirs()[repo]
		if !ok {
			return fmt.Errorf("snapshot: unknown repository for %s", tool)
		}
		deps.ProjectRoot, deps.Repo = dir, repo
	}
	a, err := registry.Builtins().BuildOne(id, deps)
	if err != nil {
		return fmt.Errorf("snapshot: missing adapter %s: %w", tool, err)
	}
	if !named {
		e.Adapters = append(e.Adapters, a)
		return nil
	}
	st := stateAt(e, stateFileName(e.StateDir, repo))
	if st == nil {
		st, err = state.LoadNamed(e.StateDir, repo)
		if err != nil {
			return err
		}
	}
	e.RepoTargets = append(e.RepoTargets, RepoTarget{Name: repo, Dir: deps.ProjectRoot, Adapter: a, State: st})
	return nil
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
