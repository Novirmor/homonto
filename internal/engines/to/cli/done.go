package tocli

import (
	"fmt"
	"io"
	"strings"

	toplan "github.com/Novirmor/homonto/internal/engines/to/plan"
	"github.com/Novirmor/homonto/internal/engines/to/state"
	"github.com/spf13/cobra"
)

// doneCmd checks the shape of the completion record. Only the caller can
// attest that the stated verification actually ran and passed.
//
// Re-running done on a change whose state is already done but which never
// made it into the archive (a crash between the state write and the rename)
// completes the archive move instead of refusing.
func doneCmd() *cobra.Command {
	var (
		dir      string
		jsonMode bool
		verified bool
		evidence string
	)

	cmd := &cobra.Command{
		Use:   "done <change-name> --verified --evidence <result>",
		Short: "Archive a completed plan with the caller's verification result",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDone(cmd, dir, args[0], verified, evidence, jsonMode)
		},
	}
	cmd.Flags().StringVar(&dir, "dir", ".", "workspace root")
	cmd.Flags().BoolVar(&jsonMode, "json", false, "emit the result as JSON")
	cmd.Flags().BoolVar(&verified, "verified", false, "assert that the change was verified (recorded verbatim, not checked)")
	cmd.Flags().StringVar(&evidence, "evidence", "", "verification command and outcome (required on first completion)")
	return cmd
}

func runDone(cmd *cobra.Command, root, name string, verified bool, evidence string, jsonMode bool) error {
	if err := toFramework.Gate(root); err != nil {
		return err
	}
	if !verified {
		return fmt.Errorf("to done: --verified is required; verify the change first (the to-done skill), then assert it")
	}
	unlock, err := lock(root)
	if err != nil {
		return err
	}
	defer unlock()

	st, err := loadChange(root, name)
	if err != nil {
		return err
	}

	completed := false
	switch st.Phase {
	case tostate.PhaseDo:
		// the one phase done may leave from
	case tostate.PhaseDone:
		// A crash between the terminal state write and the archive rename left
		// this change done-but-active; converge by completing the move.
		completed = true
	case tostate.PhasePlan:
		return fmt.Errorf("to done: change %q is still at plan; advance it with `to phase %s` first", name, name)
	default:
		return fmt.Errorf("to done: change %q is %s, which is terminal", name, st.Phase)
	}
	// Scoped changes audit execution checkouts, not dirty original sources or
	// independent records. Unscoped changes have no cleanliness gate.
	dirs, err := cleanExecutionDirs(root, st)
	if err != nil {
		return fmt.Errorf("to done: cannot finish cross-repo change %q: %w", name, err)
	}

	var dest string
	if completed {
		dest, err = completeArchive(cmd.Context(), root, st)
	} else {
		if err := checkCompletion(planPath(root, name), evidence); err != nil {
			return fmt.Errorf("to done: %w", err)
		}
		st.CompletionHeads, err = completionHeads(root, st, dirs)
		if err != nil {
			return fmt.Errorf("to done: %w", err)
		}
		st.Phase = tostate.PhaseDone
		st.Verified = true
		st.Evidence = evidence
		st.Finished = todayFn()
		dest, err = finishAndArchive(cmd.Context(), root, st)
	}
	if err != nil {
		return fmt.Errorf("to done: %w", err)
	}

	if jsonMode {
		result := map[string]any{
			"change": name, "phase": tostate.PhaseDone, "verified": st.Verified, "archived": dest,
		}
		if st.Verified {
			result["delivery"] = "unknown"
		}
		return printJSON(cmd, result)
	}
	if completed {
		cmd.Printf("change %q was already done; completed the archive at %s\n", name, dest)
	} else {
		cmd.Printf("change %q done, archived at %s\n", name, dest)
	}
	if st.Verified {
		cmd.Println("delivery unknown; check the requested endpoint (to status --delivery)")
	}
	return nil
}

func checkCompletion(path, evidence string) error {
	f, err := openPlan(path)
	if err != nil {
		return err
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	plan := string(data)
	if toplan.HasUncheckedTask(plan) {
		return fmt.Errorf("plan.md has unchecked tasks; finish them before archiving")
	}
	if findings := toplan.Findings(plan); len(findings) > 0 {
		return fmt.Errorf("%s", strings.Join(findings, "; "))
	}
	if strings.TrimSpace(evidence) == "" {
		return fmt.Errorf("--evidence is required; record the verification command and its result")
	}
	return nil
}
