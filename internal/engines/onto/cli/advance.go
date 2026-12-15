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
	var (
		dir string
		to  string
	)

	cmd := &cobra.Command{
		Use:   "advance <change> [--to build]",
		Short: "Advance a change to its next workflow phase, if all gates pass",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if to == "" {
				return runAdvance(cmd, dir, args[0])
			}
			return runAdvanceTo(cmd, dir, args[0], to)
		},
	}
	cmd.Flags().StringVar(&dir, "dir", ".", "workspace root containing the change")
	cmd.Flags().StringVar(&to, "to", "", "preset-only: walk the gated advances up to this phase (only \"build\")")
	return cmd
}

// runAdvanceTo walks single gated advances until the change reaches the
// target phase. It exists so a preset (which skips design) reaches build in
// one call instead of scripting two ceremonial advances — sugar, never a
// bypass: every hop runs runAdvance's full gate set, and a failing hop's
// error propagates unchanged. Full workflows are refused (they advance one
// gate at a time because each phase has distinct evidence), as is any target
// other than build (later phases require work between transitions).
func runAdvanceTo(cmd *cobra.Command, root, name, target string) error {
	// Same entry invariant as every other command: the framework gate and the
	// change-name validation run before ANY path is built from the name — a
	// traversal-carrying name must never cause an out-of-workspace read.
	if err := ontoFramework.Gate(root); err != nil {
		return err
	}
	if err := ontoFramework.ValidChangeName(name); err != nil {
		return err
	}
	if target != "build" {
		return fmt.Errorf("onto advance --to: only \"build\" is a valid target (got %q) — phases past build are never advanced mechanically", target)
	}
	changeDir := filepath.Join(changesDir(root), name)
	st, err := ontostate.Load(filepath.Join(changeDir, "onto-state.yaml"))
	if err != nil {
		return fmt.Errorf("onto advance: loading state: %w", err)
	}
	if err := st.Validate(); err != nil {
		return fmt.Errorf("onto advance: %w", err)
	}
	if st.Change != name {
		return fmt.Errorf("onto advance: state change %q does not match directory %q", st.Change, name)
	}
	if st.Workflow != "light" {
		return fmt.Errorf("onto advance --to build: workflow %q advances one gate at a time; --to is light-only (light skips design)", st.Workflow)
	}
	// Only a change BEFORE build may walk to build — the loop must never carry
	// a change past its declared target (a preset at verify running --to build
	// would otherwise advance verify→close and fail beyond it, mutating state
	// it was never asked to touch).
	if st.Phase != "open" && st.Phase != "design" {
		return fmt.Errorf("onto advance --to build: %q is at phase %q, not before build; nothing to walk", name, st.Phase)
	}
	for st.Phase != "build" {
		if err := runAdvance(cmd, root, name); err != nil {
			return err
		}
		st, err = ontostate.Load(filepath.Join(changeDir, "onto-state.yaml"))
		if err != nil {
			return fmt.Errorf("onto advance: reloading state: %w", err)
		}
	}
	return nil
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
	// Validate before any gate consults a state field: an unknown workflow,
	// isolation, or guides value must not bypass a downstream evidence gate
	// (close reads workflow to decide whether guides are required; the
	// build-entry check reads isolation). Load migrates but does not validate
	// (F9).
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
