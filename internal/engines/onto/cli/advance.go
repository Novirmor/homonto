package ontocli

import (
	"fmt"
	"path/filepath"

	"github.com/Novirmor/homonto/internal/engines/onto/state"
	"github.com/spf13/cobra"
)

// advanceCmd builds the "onto advance <change>" subcommand: it enforces
// ontoFramework.Gate(dir), validates the change name, and only then attempts a
// single gated phase transition on that change's onto-state.yaml. It writes
// nothing unless every precondition below passes.
func advanceCmd() *cobra.Command {
	var dir string

	cmd := &cobra.Command{
		Use:   "advance <change>",
		Short: "Advance a change to its next workflow phase, if all gates pass",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAdvance(cmd, dir, args[0])
		},
	}
	cmd.Flags().StringVar(&dir, "dir", ".", "workspace root containing the change")
	return cmd
}

// Re-evaluate the same conditions as gate under the mutation lock. A prior
// read-only report is never authority to advance a changed workspace.
func runAdvance(cmd *cobra.Command, root, name string) error {
	if err := ontoFramework.Gate(root); err != nil {
		return err
	}

	if err := ontoFramework.ValidChangeName(name); err != nil {
		return err
	}

	unlockWs, err := lockOnto(root)
	if err != nil {
		return err
	}
	defer unlockWs()

	changeDir := filepath.Join(changesDir(root), name)
	statePath := filepath.Join(changeDir, "onto-state.yaml")

	st, err := ontostate.Load(statePath)
	if err != nil {
		return fmt.Errorf("onto advance: loading %s: %w", statePath, err)
	}
	// Load does not validate the decision fields used by the gates.
	if err := st.Validate(); err != nil {
		return fmt.Errorf("onto advance: %w", err)
	}
	if st.Change != name {
		return fmt.Errorf("onto advance: state change %q does not match directory %q", st.Change, name)
	}

	if st.Abandoned {
		return fmt.Errorf("onto advance: %q is abandoned (a terminal state); nothing to advance", name)
	}
	if st.Archived {
		return fmt.Errorf("onto advance: %q is archived (a terminal state); nothing to advance", name)
	}
	if err := requireFull(st); err != nil {
		return err
	}
	next, ok := ontostate.NextPhase(st.Phase)
	if !ok {
		return fmt.Errorf("onto advance: %q is at terminal/unknown phase %q; nothing to advance", name, st.Phase)
	}

	for _, g := range phaseGates(root, changeDir, name, st) {
		if g.Blocking {
			return fmt.Errorf("onto advance: %s", nonEmpty(g.refusal, g.Question))
		}
		if g.Kind == "warning" {
			fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", g.Question)
		}
	}

	old := st.Phase
	st.Phase = next
	if err := ontostate.Save(statePath, st); err != nil {
		return fmt.Errorf("onto advance: %w", err)
	}

	fmt.Fprintf(cmd.OutOrStdout(), "%s: %s → %s\n", name, old, next)
	return nil
}
