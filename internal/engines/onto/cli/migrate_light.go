package ontocli

import (
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"

	"github.com/Novirmor/homonto/internal/engines/onto/state"
	"github.com/Novirmor/homonto/internal/workcli"
	"github.com/Novirmor/homonto/internal/workspace"
	"github.com/spf13/cobra"
)

func migrateLightCmd() *cobra.Command {
	var root string
	var all, dryRun bool
	cmd := &cobra.Command{
		Use:   "migrate-light (<change> | --all)",
		Short: "Upgrade active light changes and reduced verification to full onto",
		Args: func(_ *cobra.Command, args []string) error {
			if (all && len(args) != 0) || (!all && len(args) != 1) {
				return fmt.Errorf("onto migrate-light: specify one change or --all")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			wf, err := workcli.WorkflowRoot(root)
			if err != nil {
				return err
			}
			names := args
			if all {
				dirs, err := activeDirNames(filepath.Join(wf, "changes"))
				if err != nil {
					return err
				}
				names = slices.Sorted(maps.Keys(dirs))
			}
			run := func() error {
				return migrateLight(cmd.OutOrStdout(), root, names, all, dryRun)
			}
			if dryRun {
				return run()
			}
			// Freeze the same selection for the history journal and the writer.
			// Re-reading the directory in the writer could add an untracked change.
			var scope workspace.MutationScope
			for _, name := range names {
				scope.Paths = append(scope.Paths, "changes/"+name+"/onto-state.yaml")
			}
			return workspace.RunMutation(root, "onto migrate-light", run, scope)
		},
	}
	cmd.Flags().StringVar(&root, "dir", ".", "workspace root containing the changes")
	cmd.Flags().BoolVar(&all, "all", false, "inspect all active changes in the workspace")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "show affected changes and their new phases without writing")
	return cmd
}

// Inspect the entire selection before the first write. Each save is atomic;
// a retry after an interrupted batch skips changes already upgraded.
func migrateLight(out io.Writer, root string, names []string, all, dryRun bool) error {
	if !dryRun {
		if err := ontoFramework.Gate(root); err != nil {
			return err
		}
		unlock, err := lockOnto(root)
		if err != nil {
			return err
		}
		defer unlock()
		unlockState := acquireStateLockBestEffort(root)
		defer unlockState()
	}
	wf, err := workcli.WorkflowRoot(root)
	if err != nil {
		return err
	}
	plan, err := planLightMigration(wf, names, all)
	if err != nil {
		return fmt.Errorf("onto migrate-light: %w", err)
	}
	if len(plan) == 0 {
		fmt.Fprintln(out, "No light changes to migrate.")
		return nil
	}
	for _, st := range plan {
		if dryRun {
			fmt.Fprintf(out, "%s: would upgrade to full (phase: %s)\n", st.Change, st.Phase)
			continue
		}
		path := filepath.Join(wf, "changes", st.Change, "onto-state.yaml")
		if err := ontostate.Save(path, st); err != nil {
			return fmt.Errorf("onto migrate-light: %s: %w", st.Change, err)
		}
		fmt.Fprintf(out, "%s: updated to full (phase: %s)\n", st.Change, st.Phase)
	}
	return nil
}

func planLightMigration(wf string, names []string, all bool) ([]ontostate.State, error) {
	var plan []ontostate.State
	for _, name := range names {
		if name == "archive" {
			return nil, fmt.Errorf("archive is reserved")
		}
		_, st, err := inspectChange(wf, name)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if st.Archived || st.Abandoned {
			if all {
				continue
			}
			return nil, fmt.Errorf("%q is terminal; its state is immutable", name)
		}
		if st.UpgradeCommand() == "" {
			continue
		}
		upgradeToFull(&st)
		if err := st.Validate(); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		plan = append(plan, st)
	}
	return plan, nil
}

func upgradeToFull(st *ontostate.State) {
	// A full change with only a reduced verification scale keeps its design
	// and build. Neither kind of reduced pass can authorize close.
	if st.Workflow == "light" {
		st.Phase = "design"
		st.ProposalApproved = ""
		st.ApproachConfirmed = ""
		st.BuildMode = ""
		st.BuildPause = ""
		st.TDDMode = ""
		st.Guides = "pending"
		st.Observed.PresetEscalated = true
	} else if st.Phase == "close" {
		st.Phase = "verify"
	}
	st.Workflow = "full"
	st.Verify = ontostate.Verify{Scale: "full", Result: "pending"}
	st.Close = ontostate.Close{}
	st.CloseConfirmed = ""
}
