package ontocli

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Novirmor/homonto/internal/engines/onto/state"
)

// phaseGates evaluates one recorded phase without writing state. The first
// blocking entry is the reason advance will refuse. Close has no successor:
// its decisions and receipts are reported here, but close owns archival.
func phaseGates(root, changeDir, name string, st ontostate.State) []pendingGate {
	if st.Archived || st.Abandoned {
		return nil
	}
	var gates []pendingGate
	block := func(id, header, detail string) {
		gates = append(gates, pendingGate{ID: id, Kind: "blocker", Blocking: true, Header: header, Question: detail})
	}
	if err := requireFull(st); err != nil {
		block("workflow-upgrade", "Retired workflow", err.Error())
		return gates
	}
	missingTasks := false
	for _, file := range ontostate.RequiredArtifacts(st.Phase) {
		if _, err := os.Stat(filepath.Join(changeDir, file)); err != nil {
			block("missing-"+file, "Missing "+file, fmt.Sprintf("cannot leave %q: missing %s", st.Phase, file))
			if file == "tasks.md" {
				missingTasks = true
			}
		}
	}
	if st.Phase == "build" && !missingTasks {
		done, err := ontostate.TasksAllChecked(filepath.Join(changeDir, "tasks.md"))
		if err != nil {
			block("tasks", "Task checklist", err.Error())
		} else if !done {
			block("tasks", "Task checklist", "cannot leave build: tasks.md has unchecked items")
		}
	}

	decisions := addInvalidReceiptGate(root, changeDir, name, st, pendingGates(name, st))
	for _, d := range decisions {
		d.Kind = "decision"
		// These guide execution, but were never prerequisites for leaving build.
		d.Blocking = d.ID != "build-mode" && d.ID != "tdd-mode"
		gates = append(gates, d)
	}

	if st.Phase == "design" {
		if err := buildDependencyError(root, name, st.Deps); err != nil {
			block("dependencies", "Dependencies", err.Error())
		}
	}
	if st.Phase == "verify" {
		dirt, err := stateWorktreeDirt(root, st)
		if err != nil {
			block("worktree-unavailable", "Worktree inspection", fmt.Sprintf("cannot verify scoped worktrees; refusing close: %v", err))
		} else if msg := scopedDirtGateError(dirt, name); msg != "" {
			block("dirty-worktree", "Dirty worktree", "dirty worktree blocks close: "+msg)
		}
	} else if st.Phase != "close" {
		if dirt, ok := worktreeDirt(root, name); ok && len(dirt) > 0 {
			gates = append(gates, pendingGate{
				ID: "dirty-worktree", Kind: "warning", Header: "Dirty worktree",
				Question: fmt.Sprintf("worktree has %d uncommitted path(s) (run `onto dirt %s` to classify)", len(dirt), name),
			})
		}
	}
	return gates
}

func buildDependencyError(root, name string, deps []string) error {
	_, edges, err := buildGraph(root)
	if err != nil {
		return fmt.Errorf("cannot enter build: reading change graph: %w", err)
	}
	for _, cycle := range detectDepCycles(edges) {
		if slices.Contains(cycle, name) {
			return fmt.Errorf("cannot enter build: %q is in a dependency cycle: %s → %s", name, strings.Join(cycle, " → "), cycle[0])
		}
	}
	if unresolved := ontostate.DepsResolved(root, deps); len(unresolved) > 0 {
		return fmt.Errorf("cannot enter build: unresolved dependencies: %v", unresolved)
	}
	return nil
}
