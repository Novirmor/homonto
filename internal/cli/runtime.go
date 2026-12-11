package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Novirmor/homonto/internal/buildinfo"
	"github.com/Novirmor/homonto/internal/hostruntime"
	"github.com/Novirmor/homonto/internal/integrations/claude"
	"github.com/Novirmor/homonto/internal/workflowstatus"
	"github.com/spf13/cobra"
)

// claudeSessionEnv is where Claude Code gives its MCP servers the session id
// its hooks report.
const claudeSessionEnv = "CLAUDE_CODE_SESSION_ID"

// runtimeCmd serves the workflow runtime to the experimental Claude Code
// integration (ADR 0095). Claude Code starts these commands from the projected
// .mcp.json and hooks; they are not meant to be run by hand.
func runtimeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:    "runtime",
		Short:  "Workflow runtime for harness integrations (internal; experimental)",
		Hidden: true,
	}
	cmd.AddCommand(runtimeMCPCmd(), runtimeHookCmd(), runtimeStatusLineCmd())
	return cmd
}

func absoluteConfig(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return fmt.Errorf("--config must be the absolute selected config path")
	}
	return nil
}

func runtimeMCPCmd() *cobra.Command {
	var configPath string
	var hosts []string
	var suggest bool
	c := &cobra.Command{
		Use:   "mcp",
		Short: "Serve the runtime as an MCP stdio server (started by Claude Code)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := absoluteConfig(configPath); err != nil {
				return err
			}
			// Health checks (claude mcp list) start the server outside any
			// session; it serves tools but no hook ever reaches it.
			session := os.Getenv(claudeSessionEnv)
			if session == "" {
				session = fmt.Sprintf("unbound-%d", os.Getpid())
			}
			srv, err := hostruntime.NewServer(cmd.InOrStdin(), cmd.OutOrStdout(), hostruntime.Options{
				ConfigPath: configPath, Hosts: hosts, SessionID: session, Suggest: suggest,
				Version: buildinfo.Resolve(Version, buildinfo.DevVersion)})
			if err != nil {
				return err
			}
			l, err := hostruntime.Listen(configPath, session)
			if err != nil {
				return err
			}
			return srv.Serve(l)
		},
	}
	c.Flags().StringVar(&configPath, "config", "", "absolute path of the selected homonto config")
	c.Flags().StringArrayVar(&hosts, "host", nil, "hosting provider to serve (github); repeatable")
	c.Flags().BoolVar(&suggest, "suggest-permissions", false, "count approved shell commands for bash_allow_add suggestions")
	return c
}

func runtimeHookCmd() *cobra.Command {
	var configPath, coordinator string
	var agentDirs []string
	c := &cobra.Command{
		Use:   "hook",
		Short: "Handle one Claude Code hook event (started by Claude Code hooks)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return claude.RunHook(cmd.InOrStdin(), cmd.OutOrStdout(), configPath, claude.HookDeps{
				Snapshot: func(path string) (string, error) {
					b, err := json.Marshal(workflowstatus.ReadConfig(path))
					return string(b), err
				},
				Relay:       hostruntime.RelaySocket,
				AgentDirs:   agentDirs,
				Coordinator: coordinator,
				Suggest: func(agent, command string) string {
					return "permission suggestion for " + agent + ":\n" + renderSuggestions([]string{command}, "[subagents."+agent+".claude]")
				},
			})
		},
	}
	c.Flags().StringVar(&configPath, "config", "", "absolute path of the selected homonto config")
	c.Flags().StringVar(&coordinator, "coordinator", "", "agent the runtime tools belong to")
	c.Flags().StringArrayVar(&agentDirs, "agents-dir", nil, "directory of rendered Claude Code agents whose homonto policies apply; repeatable")
	return c
}

func runtimeStatusLineCmd() *cobra.Command {
	var configPath string
	c := &cobra.Command{
		Use:   "statusline",
		Short: "Print the one-line workflow status (Claude Code status line)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := absoluteConfig(configPath); err != nil {
				return err
			}
			// Claude Code passes session details on stdin; the line depends
			// only on the selected config.
			_, _ = io.Copy(io.Discard, io.LimitReader(cmd.InOrStdin(), 1<<20))
			var snap *hostruntime.WorkflowSnapshot
			if b, err := json.Marshal(workflowstatus.ReadConfig(configPath)); err == nil {
				if s, err := hostruntime.ParseSnapshot(string(b), configPath); err == nil {
					snap = &s
				}
			}
			fmt.Fprintln(cmd.OutOrStdout(), hostruntime.StatusLine(snap))
			return nil
		},
	}
	c.Flags().StringVar(&configPath, "config", "", "absolute path of the selected homonto config")
	return c
}
