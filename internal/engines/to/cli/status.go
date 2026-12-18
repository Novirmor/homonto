package tocli

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/Novirmor/homonto/internal/engines/onto/state"
	toplan "github.com/Novirmor/homonto/internal/engines/to/plan"
	"github.com/Novirmor/homonto/internal/workcli"
	"github.com/Novirmor/homonto/internal/workflowstatus"
	"github.com/spf13/cobra"
)

// statusEntry is one active change as "to status" reports it. Error is set
// when a change directory exists but its state is missing or malformed —
// status reports it rather than failing the whole listing.
type statusEntry struct {
	Change    string           `json:"change"`
	Phase     string           `json:"phase,omitempty"`
	Created   string           `json:"created,omitempty"`
	Verified  bool             `json:"verified,omitempty"`
	Repos     []string         `json:"repos,omitempty"`
	Progress  *toplan.Progress `json:"progress,omitempty"`
	PlanError string           `json:"planError,omitempty"`
	Error     string           `json:"error,omitempty"`
}

// statusCmd builds "to status": read-only, with config-free legacy recovery.
// Configured roots must resolve successfully. It lists every active (non-archived)
// change and its phase. With --all it also lists the onto workflow's active
// changes (global inventory, ADR 0042) — JSON then emits an object with
// "tasks" and "onto" arrays instead of the bare task array.
func statusCmd() *cobra.Command {
	var (
		dir      string
		jsonMode bool
		all      bool
		delivery bool
	)

	cmd := &cobra.Command{
		Use:   "status",
		Short: "List active changes and their phases (read-only; --all adds the onto workflow's)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if delivery {
				return deliveryStatus(cmd, dir, jsonMode)
			}
			entries, err := collectStatus(dir)
			if err != nil {
				return err
			}
			if all {
				siblings, err := collectSiblingStatus(dir)
				if err != nil {
					return err
				}
				if jsonMode {
					return printJSON(cmd, map[string]any{"tasks": entries, "onto": siblings})
				}
				for _, e := range entries {
					if e.Error != "" {
						cmd.Printf("%s\tinvalid\t%s\n", e.Change, e.Error)
						continue
					}
					cmd.Printf("%s\t%s\n", e.Change, phaseOf(e))
				}
				if len(siblings) > 0 {
					cmd.Println("onto:")
					for _, s := range siblings {
						if s.Error != "" {
							cmd.Printf("%s\tinvalid\t%s\n", s.Change, s.Error)
							continue
						}
						cmd.Printf("%s\t%s\n", s.Change, phaseOf(s))
					}
				}
				return nil
			}
			if jsonMode {
				return printJSON(cmd, entries)
			}
			if len(entries) == 0 {
				cmd.Println("no active changes")
				return nil
			}
			for _, e := range entries {
				if e.Error != "" {
					cmd.Printf("%s\tinvalid\t%s\n", e.Change, e.Error)
					continue
				}
				cmd.Printf("%s\t%s\n", e.Change, phaseOf(e))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", ".", "workspace root to inspect")
	cmd.Flags().BoolVar(&jsonMode, "json", false, "emit the result as JSON")
	cmd.Flags().BoolVar(&all, "all", false, "also list the onto workflow's active changes (combined inventory)")
	cmd.Flags().BoolVar(&delivery, "delivery", false, "list verified to generations for archive or delivery recovery (local records only)")
	cmd.MarkFlagsMutuallyExclusive("all", "delivery")
	return cmd
}

func deliveryStatus(cmd *cobra.Command, root string, jsonMode bool) error {
	wf, err := workcli.WorkflowRoot(root)
	if err != nil {
		return err
	}
	if err := validateWorkflowDir(root, archiveDir(root)); err != nil {
		return err
	}
	tasks, findings := workflowstatus.ReadToDelivery(wf)
	if jsonMode {
		return printJSON(cmd, map[string]any{"tasks": tasks, "findings": findings})
	}
	for _, task := range tasks {
		cmd.Printf("%s\t%s\tdelivery=%s\tid=%s\t%s\n", task.Change, task.RecoveryAction, task.Delivery, task.Identity, task.Path)
	}
	for _, f := range findings {
		cmd.Printf("%s\tinvalid\t%s\n", f.Change, f.Message)
	}
	if len(tasks) == 0 && len(findings) == 0 {
		cmd.Println("no verified to records")
	}
	return nil
}

// phaseOf renders one entry's status column (phase, with repo scope).
func phaseOf(e statusEntry) string {
	phase := e.Phase
	if len(e.Repos) > 0 {
		phase += fmt.Sprintf("\trepos=%v", e.Repos)
	}
	if e.PlanError != "" {
		return phase + "\tplan.md: " + e.PlanError
	}
	if p := e.Progress; p != nil && p.Total > 0 {
		phase += fmt.Sprintf("\t%d/%d", p.Completed, p.Total)
		if p.FirstUncheckedLine > 0 {
			phase += fmt.Sprintf("\tfirst open: plan.md:%d", p.FirstUncheckedLine)
		}
	}
	return phase
}

// collectSiblingStatus lists the onto workflow's active changes (name and
// recorded phase) for the combined --all inventory. Read-only; a missing
// changes/ tree is an empty listing.
func collectSiblingStatus(root string) ([]statusEntry, error) {
	wf, err := workcli.WorkflowRoot(root)
	if err != nil {
		return nil, err
	}
	if err := validateWorkflowDir(root, filepath.Join(wf, "changes")); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Join(wf, "changes"))
	if os.IsNotExist(err) {
		return []statusEntry{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("to status: reading sibling changes: %w", err)
	}
	out := []statusEntry{}
	for _, e := range entries {
		if !e.IsDir() || e.Name() == "archive" {
			continue
		}
		changeDir := filepath.Join(wf, "changes", e.Name())
		st, err := ontostate.LoadChange(changeDir)
		if err == nil {
			err = st.Validate()
		}
		if err != nil {
			out = append(out, statusEntry{Change: e.Name(), Error: err.Error()})
			continue
		}
		if st.Change != e.Name() {
			out = append(out, statusEntry{Change: e.Name(), Error: fmt.Sprintf("state identity mismatch: requested %q, recorded %q", e.Name(), st.Change)})
			continue
		}
		out = append(out, statusEntry{Change: e.Name(), Phase: st.Phase, Created: st.Created, Repos: st.Repos})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Change < out[j].Change })
	return out, nil
}

// collectStatus scans docs/tasks/ for change directories, skipping the
// archive. A missing docs/tasks/ is an empty listing, not an error, so
// status works in any repo.
func collectStatus(root string) ([]statusEntry, error) {
	if err := validateWorkflowDir(root, tasksDir(root)); err != nil {
		return nil, err
	}
	dirents, err := os.ReadDir(tasksDir(root))
	if err != nil {
		if os.IsNotExist(err) {
			return []statusEntry{}, nil
		}
		return nil, fmt.Errorf("to status: reading %s: %w", tasksDir(root), err)
	}

	entries := []statusEntry{}
	for _, d := range dirents {
		if !d.IsDir() || d.Name() == "archive" {
			continue
		}
		name := d.Name()
		st, err := loadChange(root, name)
		if err == nil && st.SchemaVersion > 0 {
			_, _, err = resolvedSources(root, st)
		}
		if err != nil {
			entries = append(entries, statusEntry{Change: name, Error: err.Error()})
			continue
		}
		e := statusEntry{
			Change:   name,
			Phase:    st.Phase,
			Created:  st.Created,
			Verified: st.Verified,
			Repos:    st.Repos,
		}
		if !st.Terminal() {
			progress, err := scanPlan(planPath(root, name))
			if err != nil {
				e.PlanError = err.Error()
			} else {
				e.Progress = &progress
			}
		}
		entries = append(entries, e)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Change < entries[j].Change })
	return entries, nil
}

func scanPlan(path string) (toplan.Progress, error) {
	f, err := openPlan(path)
	if err != nil {
		return toplan.Progress{}, err
	}
	defer f.Close()
	return toplan.Scan(f)
}
