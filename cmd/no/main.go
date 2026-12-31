// Command no routes the current session's implementation loop from an agent
// report. It does not record progress or perform the requested work.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/Novirmor/homonto/internal/buildinfo"
	"github.com/Novirmor/homonto/internal/workflowstage"
	"github.com/spf13/cobra"
)

// Version is stamped in release builds.
var Version = buildinfo.DevVersion

type result struct {
	workflowstage.Step
	Outcome string `json:"outcome,omitempty"`
}

var (
	plan      = workflowstage.Step{Stage: workflowstage.Plan}
	change    = workflowstage.Step{Stage: workflowstage.Implement, Substage: "change"}
	check     = workflowstage.Step{Stage: workflowstage.Implement, Substage: "check"}
	review    = workflowstage.Step{Stage: workflowstage.Implement, Substage: "review"}
	verify    = workflowstage.Step{Stage: workflowstage.Verify}
	finish    = workflowstage.Step{Stage: workflowstage.Finish}
	afterPass = map[workflowstage.Step]result{
		plan: {Step: change}, change: {Step: check}, check: {Step: review},
		review: {Step: verify}, verify: {Step: finish}, finish: {Outcome: "done"},
	}
)

func next(step workflowstage.Step, report string, moreTasks bool) (result, error) {
	if step == (workflowstage.Step{}) && report == "" && !moreTasks {
		return result{Step: plan}, nil
	}
	after, ok := afterPass[step]
	if !ok {
		return result{}, fmt.Errorf("unknown step: %q / %q", step.Stage, step.Substage)
	}
	if moreTasks {
		if step != review || report != "pass" {
			return result{}, fmt.Errorf("--more-tasks is valid only after a passing review")
		}
		return result{Step: change}, nil
	}
	switch report {
	case "pass":
		return after, nil
	case "repair":
		if step == check || step == review || step == verify {
			return result{Step: change}, nil
		}
		return result{}, fmt.Errorf("repair applies only after a check, review, or final verification")
	case "blocked":
		return result{Step: step, Outcome: "blocked"}, nil
	default:
		return result{}, fmt.Errorf("--result must be pass, repair, or blocked")
	}
}

func command() *cobra.Command {
	root := &cobra.Command{
		Use: "no", Short: "Route the no engine's session-only task loop",
		Version: buildinfo.Resolve(Version, buildinfo.DevVersion), SilenceUsage: true,
	}
	root.AddCommand(&cobra.Command{
		Use: "version", Short: "Print the no version", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "no %s\n", root.Version)
			return err
		},
	})
	var step workflowstage.Step
	var report string
	var moreTasks, jsonMode bool
	cmd := &cobra.Command{
		Use: "next", Short: "Return the next step from the agent's report", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out, err := next(step, report, moreTasks)
			if err != nil {
				return err
			}
			if jsonMode {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(out)
			}
			line := out.Label(out.Outcome)
			if out.Outcome == "blocked" {
				line += " (blocked)"
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), line)
			return err
		},
	}
	cmd.Flags().StringVar(&step.Stage, "stage", "", "reported stage: plan, implement, verify, or finish")
	cmd.Flags().StringVar(&step.Substage, "substage", "", "implement step: change, check, or review")
	cmd.Flags().StringVar(&report, "result", "", "agent report: pass, repair, or blocked")
	cmd.Flags().BoolVar(&moreTasks, "more-tasks", false, "start another task after a passing review")
	cmd.Flags().BoolVar(&jsonMode, "json", false, "emit JSON")
	root.AddCommand(cmd)
	return root
}

func main() {
	if err := command().Execute(); err != nil {
		os.Exit(1)
	}
}
