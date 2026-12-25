package ontocli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Novirmor/homonto/internal/engines/onto/state"
	"github.com/Novirmor/homonto/internal/fsutil"
	"github.com/Novirmor/homonto/internal/workcli"
	"github.com/spf13/cobra"
)

// nextWork distinguishes the recorded transition's first blocker from the
// phase that owns the next work. A suggested skill never authorizes a write.
type nextWork struct {
	Change        string `json:"change"`
	Workflow      string `json:"workflow"`
	Phase         string `json:"phase"`
	Derived       string `json:"derived_phase"`
	Step          string `json:"step"`
	Skill         string `json:"skill"`
	Action        string `json:"action"`
	Reason        string `json:"reason"`
	Blocker       string `json:"blocker,omitempty"`
	BlockerDetail string `json:"blocker_detail,omitempty"`
}

func nextCmd() *cobra.Command {
	var root string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "next <change>",
		Short: "Show the next work and first blocking gate for an active change (read-only)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			next, err := inspectNext(root, args[0])
			if err != nil {
				return fmt.Errorf("onto next: %w", err)
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(next)
			}
			cmd.Printf("%s (%s): recorded %s, derived %s\n", next.Change, next.Workflow, next.Phase, next.Derived)
			cmd.Printf("next: %s (%s, %s) — %s\n", next.Skill, next.Step, next.Action, next.Reason)
			if next.Blocker != "" {
				cmd.Printf("recorded phase blocker: %s — %s\n", next.Blocker, next.BlockerDetail)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&root, "dir", ".", "workspace root containing the change")
	cmd.Flags().BoolVar(&asJSON, "json", false, "emit the next work as JSON")
	return cmd
}

func inspectNext(root, name string) (nextWork, error) {
	dir, st, err := inspectActiveChange(root, name)
	if err != nil {
		return nextWork{}, err
	}
	n := nextWork{Change: name, Workflow: st.Workflow, Phase: st.Phase, Derived: ontostate.DeriveWorkingPhase(dir, st)}
	gates := phaseGates(root, dir, name, st)
	for _, g := range gates {
		if g.Blocking {
			n.Blocker, n.BlockerDetail = g.ID, g.Question
			break
		}
	}
	n.route()
	return n, nil
}

func inspectActiveChange(root, name string) (string, ontostate.State, error) {
	wf, err := workcli.WorkflowRoot(root)
	if err != nil {
		return "", ontostate.State{}, err
	}
	dir, st, err := inspectChange(wf, name)
	if err == nil && (st.Archived || st.Abandoned) {
		return "", ontostate.State{}, fmt.Errorf("expected an active change matching %q; inspect onto status and recovery records", name)
	}
	return dir, st, err
}

func inspectChange(wf, name string) (string, ontostate.State, error) {
	if err := ontoFramework.ValidChangeName(name); err != nil {
		return "", ontostate.State{}, err
	}
	dir := filepath.Join(wf, "changes", name)
	if err := fsutil.RequireRealParents(wf, dir); err != nil {
		return "", ontostate.State{}, err
	}
	for _, file := range []string{"onto-state.yaml", "proposal.md", "design.md", "tasks.md", "plan.md", "verification.md"} {
		info, err := os.Lstat(filepath.Join(dir, file))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", ontostate.State{}, err
		}
		if !info.Mode().IsRegular() {
			return "", ontostate.State{}, fmt.Errorf("%s must be a regular file", file)
		}
	}
	st, err := ontostate.LoadChange(dir)
	if err != nil {
		return "", ontostate.State{}, err
	}
	if err := st.Validate(); err != nil {
		return "", ontostate.State{}, err
	}
	if st.Change != name {
		return "", ontostate.State{}, fmt.Errorf("state change %q does not match directory %q", st.Change, name)
	}
	return dir, st, nil
}

func (n *nextWork) route() {
	if n.Blocker == "workflow-upgrade" {
		n.Skill, n.Step, n.Action = "onto", "upgrade", "upgrade"
		n.Reason = "Upgrade the existing change before resuming."
		return
	}
	// Prepared artifacts cannot skip a recorded exit review. Earlier work
	// can be repaired in place even when the recorded phase is already ahead.
	n.Step = n.Phase
	if ontostate.PhaseBefore(n.Derived, n.Step) {
		n.Step = n.Derived
	}
	owner := map[string]string{
		"missing-proposal.md": "open", "missing-tasks.md": "design", "missing-design.md": "design",
		"missing-plan.md": "build", "missing-verification.md": "verify", "verify-result": "verify",
	}[n.Blocker]
	if owner != "" && ontostate.PhaseBefore(owner, n.Step) {
		n.Step = owner
	}
	n.Skill = "onto-" + n.Step
	switch {
	case n.Step != n.Phase:
		n.Action = "repair"
		n.Reason = "Repair " + n.Step + " evidence in place; keep the recorded phase."
	case n.Blocker != "":
		n.Action, n.Reason = "resolve", "Address the first blocking gate in the current phase."
	case n.Phase == "close":
		n.Action, n.Reason = "review-close", "Review archive and delivery prerequisites with the close skill."
	default:
		n.Action, n.Reason = "review-exit", "Review the recorded phase's exit checklist before advancing."
	}
}
