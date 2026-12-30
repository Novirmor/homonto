package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Novirmor/homonto/internal/worktask"
	"github.com/spf13/cobra"
)

// Pending checks are a view of the current selection and refreshed results,
// not a queue to persist or a delivery receipt.
func writeTaskView(cmd *cobra.Command, s *worktask.Store, t *worktask.Task) error {
	pending := []string{}
	for _, name := range s.Config.IntegrationChecksFor(t.Changed) {
		if r := t.Results[name]; r.Status != "passed" || r.Stale {
			pending = append(pending, name)
		}
	}
	return json.NewEncoder(cmd.OutOrStdout()).Encode(struct {
		*worktask.Task
		PendingChecks []string `json:"pending_checks"`
	}{t, pending})
}

func workspaceTaskCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "task", Short: "Allocate and verify a task's selected repository checkouts"}
	open := func(cmd *cobra.Command) (*worktask.Store, error) {
		path, err := cmd.Flags().GetString("config")
		if err != nil {
			return nil, err
		}
		return worktask.Open(path)
	}
	var engine, change, isolation string
	var repos, bases []string
	var overrides map[string]string
	create := &cobra.Command{Use: "create <name>", Short: "Record one engine and an explicit isolation choice (JSON output)", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		s, err := open(cmd)
		if err != nil {
			return err
		}
		t, err := s.Create(cmd.Context(), args[0], engine, change, isolation, repos, overrides, bases...)
		if err != nil {
			return err
		}
		return writeTaskView(cmd, s, t)
	}}
	create.Flags().StringVar(&engine, "engine", "", "selected engine: no, onto, or to (immutable for this task)")
	create.Flags().StringVar(&change, "change", "", "existing active lifecycle change (required for onto/to)")
	create.Flags().StringVar(&isolation, "isolation", "", "user-selected isolation: existing or worktree")
	create.Flags().StringArrayVar(&repos, "repo", nil, "changed repository alias (repeatable)")
	create.Flags().StringToStringVar(&overrides, "isolation-override", nil, "per-repository isolation, e.g. web=worktree")
	create.Flags().StringArrayVar(&bases, "base", nil, "local base alias=branch for a selected no worktree (repeatable; defaults to current HEAD)")
	for _, flag := range []string{"engine", "isolation", "repo"} {
		_ = create.MarkFlagRequired(flag)
	}
	inspect := &cobra.Command{Use: "inspect <name>", Short: "Resume recorded choices and inspect current integration evidence (JSON)", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		s, err := open(cmd)
		if err != nil {
			return err
		}
		t, err := s.Load(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		s.RefreshResults(cmd.Context(), t)
		return writeTaskView(cmd, s, t)
	}}
	var checkName string
	var paused bool
	var timeout time.Duration
	check := &cobra.Command{Use: "check <name>", Short: "Run matching configured integration checks; participating writers must be paused", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if !paused {
			return fmt.Errorf("pause participating writers, then pass --writers-paused")
		}
		if timeout <= 0 {
			return fmt.Errorf("timeout must be positive")
		}
		// A check runs in its own process group, so a terminal interrupt reaches
		// only this process. Turn it into cancellation, which kills the group and
		// still records the result; a second signal falls back to the default.
		ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
		defer stop()
		context.AfterFunc(ctx, stop)
		s, err := open(cmd)
		if err != nil {
			return err
		}
		t, err := s.Load(ctx, args[0])
		if err != nil {
			return err
		}
		names := s.Config.IntegrationChecksFor(t.Changed)
		if checkName != "" {
			names = []string{checkName}
		}
		if len(names) == 0 {
			cmd.Println("No configured check matches; choose and report task-specific integration verification.")
			return nil
		}
		var failures []error
		for _, name := range names {
			checkCtx, cancel := context.WithTimeout(ctx, timeout)
			result, err := s.RunCheck(checkCtx, t, name, cmd.ErrOrStderr())
			cancel()
			if encErr := json.NewEncoder(cmd.OutOrStdout()).Encode(struct {
				Name   string          `json:"name"`
				Result worktask.Result `json:"result"`
			}{name, result}); encErr != nil {
				return encErr
			}
			if err != nil {
				failures = append(failures, fmt.Errorf("%s: %w", name, err))
			}
			if ctx.Err() != nil {
				break
			}
		}
		return errors.Join(failures...)
	}}
	check.Flags().StringVar(&checkName, "check", "", "run one matching check (default: all matching checks)")
	check.Flags().BoolVar(&paused, "writers-paused", false, "confirm participating writers have been paused")
	check.Flags().DurationVar(&timeout, "timeout", 10*time.Minute, "time limit per integration check")
	var yes bool
	cleanup := &cobra.Command{Use: "cleanup <name>", Short: "Remove clean integrated task-owned worktrees; native onto/to bindings use worktree remove", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		s, err := open(cmd)
		if err != nil {
			return err
		}
		_, err = s.Cleanup(cmd.Context(), args[0], yes)
		return err
	}}
	cleanup.Flags().BoolVar(&yes, "yes", false, "confirm removal of task-owned worktrees")
	cmd.AddCommand(create, inspect, check, cleanup)
	return cmd
}
