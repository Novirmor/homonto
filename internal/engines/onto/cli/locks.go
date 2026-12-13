package ontocli

import (
	"fmt"
	"path/filepath"

	"github.com/Novirmor/homonto/internal/workcli"
	"github.com/Novirmor/homonto/internal/writepoint"
)

// lockOnto takes the exclusive onto workspace lock
// (<workflow-root>/changes/.onto.lock): every onto command that mutates an
// existing change (advance, set, abandon, close, bypass, merge-deltas) and
// `onto demote` (as the source-side exclusion) hold it, so two writers never
// interleave on the same change. The guardian lives in the workspace control
// metadata and the legacy O_EXCL pathname remains a compatible claim.
//
// Lock order is global and fixed: to workspace lock → shared destination
// lock → onto workspace lock. Commands holding only this lock acquire it
// alone; only demote holds all three, in that order.
func lockOnto(root string) (func(), error) {
	if err := writepoint.MkdirAll(changesDir(root), 0o755); err != nil {
		return nil, fmt.Errorf("onto: lock: %w", err)
	}
	return lockAndSweep("onto", root, changesDir(root), ".onto.lock")
}

// lockToWorkspace takes the `to` workspace lock
// (<workflow-root>/tasks/.to.lock) — the same lock the `to` binary's mutating
// commands and `to promote` hold. `onto demote` takes it first (it creates
// in tasks/) so a demotion and a `to new` of the same name cannot race.
func lockToWorkspace(root string) (func(), error) {
	tasks := filepath.Join(workflowRoot(root), "tasks")
	if err := writepoint.MkdirAll(tasks, 0o755); err != nil {
		return nil, fmt.Errorf("onto: lock: %w", err)
	}
	return lockAndSweep("to", root, tasks, ".to.lock")
}

// lockAndSweep takes a workspace lock and removes what an interrupted atomic
// write left in its tree, so a stray temp file never blocks a gate.
func lockAndSweep(prefix, root, dir, lockName string) (func(), error) {
	unlock, err := workcli.LockWorkspace(prefix, root, filepath.Join(dir, lockName))
	if err != nil {
		return nil, err
	}
	if err := workcli.RemoveInterruptedWrites(dir); err != nil {
		unlock()
		return nil, fmt.Errorf("%s: %w", prefix, err)
	}
	return unlock, nil
}
