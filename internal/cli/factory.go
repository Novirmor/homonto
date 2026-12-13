package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Novirmor/homonto/internal/factory/runner"
	"github.com/Novirmor/homonto/internal/factory/scheduler"
	"github.com/Novirmor/homonto/internal/factory/server"
	"github.com/Novirmor/homonto/internal/factory/store"
	"github.com/spf13/cobra"
)

func factoryCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "factory",
		Short: "Parallel agent orchestrator, worktree queue, and web cockpit",
	}
	cmd.AddCommand(
		factoryServeCmd(),
		factoryRunCmd(),
		factoryLSCmd(),
		factoryStatusCmd(),
		factoryCancelCmd(),
		factoryProjectsCmd(),
	)
	return cmd
}

func resolveProjectDir(dir string) (string, error) {
	if dir == "" {
		return os.Getwd()
	}
	return filepath.Abs(dir)
}

func factoryServeCmd() *cobra.Command {
	var addr, token, projectDir string
	var dryRun bool
	var maxParallel int

	c := &cobra.Command{
		Use:   "serve",
		Short: "Start the factory scheduler and web cockpit",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			reg, err := store.OpenRegistry("")
			if err != nil {
				return err
			}
			dir, err := resolveProjectDir(projectDir)
			if err != nil {
				return err
			}
			if _, err := reg.Register(dir); err != nil {
				return err
			}
			if token == "" {
				token = os.Getenv("HOMONTO_FACTORY_TOKEN")
			}
			runners := runner.DefaultRegistry()
			sched := scheduler.New(reg, runners, scheduler.Options{
				DryRun:      dryRun,
				MaxParallel: maxParallel,
			})
			if err := sched.Recover(); err != nil {
				return err
			}
			srv, err := server.New(server.Options{
				Addr:      addr,
				Token:     token,
				DryRun:    dryRun,
				Registry:  reg,
				Runners:   runners,
				Scheduler: sched,
			})
			if err != nil {
				return err
			}

			fmt.Fprintf(cmd.ErrOrStderr(), "homonto factory listening on http://%s\n", addr)

			ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()

			errCh := make(chan error, 1)
			go func() {
				if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
					errCh <- err
				}
				close(errCh)
			}()

			select {
			case err := <-errCh:
				_ = sched.Shutdown(context.Background())
				return err
			case <-ctx.Done():
				shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = srv.Shutdown(shutCtx)
				return sched.Shutdown(shutCtx)
			}
		},
	}
	c.Flags().StringVar(&addr, "addr", "127.0.0.1:4321", "listen address")
	c.Flags().StringVar(&token, "token", "", "bearer token (required for non-loopback bind; also HOMONTO_FACTORY_TOKEN)")
	c.Flags().StringVar(&projectDir, "project", "", "project directory to register (default: current directory)")
	c.Flags().BoolVar(&dryRun, "dry-run", false, "use built-in mock runner and synthetic draft PRs")
	c.Flags().IntVar(&maxParallel, "max-parallel", 0, "override max concurrent runs")
	return c
}

func factoryRunCmd() *cobra.Command {
	var wf, rn, model, projectDir string
	var variants int
	var dryRun bool

	c := &cobra.Command{
		Use:   "run <task>",
		Short: "Run a single task headlessly and stream progress",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			reg, err := store.OpenRegistry("")
			if err != nil {
				return err
			}
			dir, err := resolveProjectDir(projectDir)
			if err != nil {
				return err
			}
			entry, err := reg.Register(dir)
			if err != nil {
				return err
			}
			sched := scheduler.New(reg, runner.DefaultRegistry(), scheduler.Options{DryRun: dryRun})
			defer func() { _ = sched.Shutdown(context.Background()) }()

			runs, err := sched.Submit(scheduler.SubmitRequest{
				ProjectID: entry.ID,
				Task:      args[0],
				Workflow:  wf,
				Runner:    rn,
				Model:     model,
				Variants:  variants,
				DryRun:    dryRun,
			})
			if err != nil {
				return err
			}
			target := runs[0]
			ch, unsub := sched.SubscribeRun(entry.ID, target.ID)
			defer unsub()

			for {
				r, ok, err := sched.GetRun(entry.ID, target.ID)
				if err != nil {
					return err
				}
				if ok && r.Status.IsTerminal() {
					fmt.Fprintf(cmd.ErrOrStderr(), "[%s] %s (%s)\n", r.ID, r.Status, r.WorktreePath)
					if r.Status == store.StatusFailed {
						return fmt.Errorf("run %s failed: %s", r.ID, r.Error)
					}
					return nil
				}
				select {
				case ev := <-ch:
					if ev.Text != "" {
						fmt.Fprintln(cmd.ErrOrStderr(), ev.Text)
					} else if ev.Error != "" {
						fmt.Fprintf(cmd.ErrOrStderr(), "ERROR: %s\n", ev.Error)
					}
				case <-time.After(100 * time.Millisecond):
				}
			}
		},
	}
	c.Flags().StringVar(&wf, "workflow", "quick", "workflow name")
	c.Flags().StringVar(&rn, "runner", "", "agent runner (claude, opencode, antigravity, mock)")
	c.Flags().StringVar(&model, "model", "", "model override")
	c.Flags().StringVar(&projectDir, "project", "", "project directory (default: current directory)")
	c.Flags().IntVar(&variants, "variants", 1, "number of parallel variants (1-3)")
	c.Flags().BoolVar(&dryRun, "dry-run", false, "use built-in mock runner")
	return c
}

func factoryLSCmd() *cobra.Command {
	var projectDir string
	var asJSON bool
	c := &cobra.Command{
		Use:   "ls",
		Short: "List factory runs for the current project",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			dir, err := resolveProjectDir(projectDir)
			if err != nil {
				return err
			}
			st, err := store.Open(dir)
			if err != nil {
				return err
			}
			runs, err := st.LoadRuns()
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(runs)
			}
			for _, r := range runs {
				fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\t%s\t%s\n", r.ID, r.Status, r.Workflow, r.Runner, r.Title)
			}
			return nil
		},
	}
	c.Flags().StringVar(&projectDir, "project", "", "project directory (default: current directory)")
	c.Flags().BoolVar(&asJSON, "json", false, "output JSON")
	return c
}

func factoryStatusCmd() *cobra.Command {
	var projectDir string
	var asJSON bool
	c := &cobra.Command{
		Use:   "status <run-id>",
		Short: "Show status and steps for a factory run",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := resolveProjectDir(projectDir)
			if err != nil {
				return err
			}
			st, err := store.Open(dir)
			if err != nil {
				return err
			}
			r, ok, err := st.GetRun(args[0])
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("run %q not found", args[0])
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(r)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s  %s  workflow=%s  runner=%s  title=%q\n", r.ID, r.Status, r.Workflow, r.Runner, r.Title)
			for _, s := range r.Steps {
				fmt.Fprintf(cmd.OutOrStdout(), "  - %s (%s): %s (attempts=%d)\n", s.ID, s.Kind, s.Status, s.Attempts)
			}
			return nil
		},
	}
	c.Flags().StringVar(&projectDir, "project", "", "project directory (default: current directory)")
	c.Flags().BoolVar(&asJSON, "json", false, "output JSON")
	return c
}

func factoryCancelCmd() *cobra.Command {
	var projectDir string
	c := &cobra.Command{
		Use:   "cancel <run-id>",
		Short: "Mark a queued or running factory run as cancelled",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := resolveProjectDir(projectDir)
			if err != nil {
				return err
			}
			st, err := store.Open(dir)
			if err != nil {
				return err
			}
			r, ok, err := st.GetRun(args[0])
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("run %q not found", args[0])
			}
			if r.Status.IsTerminal() {
				return nil
			}
			now := time.Now().UTC()
			r.Status = store.StatusCancelled
			r.FinishedAt = &now
			return st.SaveRun(r)
		},
	}
	c.Flags().StringVar(&projectDir, "project", "", "project directory (default: current directory)")
	return c
}

func factoryProjectsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "projects",
		Short: "Manage registered factory projects",
	}
	cmd.AddCommand(
		&cobra.Command{
			Use:   "ls",
			Short: "List registered projects",
			Args:  cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				reg, err := store.OpenRegistry("")
				if err != nil {
					return err
				}
				list, err := reg.List()
				if err != nil {
					return err
				}
				for _, p := range list {
					fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\n", p.ID, p.Name, p.Path)
				}
				return nil
			},
		},
		&cobra.Command{
			Use:   "add [dir]",
			Short: "Register a project directory",
			Args:  cobra.MaximumNArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				reg, err := store.OpenRegistry("")
				if err != nil {
					return err
				}
				dir := ""
				if len(args) > 0 {
					dir = args[0]
				}
				abs, err := resolveProjectDir(dir)
				if err != nil {
					return err
				}
				entry, err := reg.Register(abs)
				if err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "registered %s (%s)\n", entry.ID, entry.Path)
				return nil
			},
		},
		&cobra.Command{
			Use:   "remove <id>",
			Short: "Remove a project from the registry",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				reg, err := store.OpenRegistry("")
				if err != nil {
					return err
				}
				return reg.Remove(args[0])
			},
		},
	)
	return cmd
}
