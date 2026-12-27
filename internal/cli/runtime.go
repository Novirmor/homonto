package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Novirmor/homonto/internal/buildinfo"
	"github.com/Novirmor/homonto/internal/config"
	"github.com/Novirmor/homonto/internal/hostruntime"
	"github.com/Novirmor/homonto/internal/integrations/antigravity"
	"github.com/Novirmor/homonto/internal/integrations/claude"
	"github.com/Novirmor/homonto/internal/integrations/generic"
	"github.com/Novirmor/homonto/internal/workflowstatus"
	"github.com/spf13/cobra"
)

// claudeSessionEnv is where Claude Code gives its MCP servers the session id
// its hooks report.
const claudeSessionEnv = "CLAUDE_CODE_SESSION_ID"

// runtimeCmd serves the workflow runtime to the harness integrations
// (ADR 0095, ADR 0097). Claude Code starts these commands from the projected
// .mcp.json and hooks, OpenCode's homonto-workflow plugin starts the relay;
// they are not meant to be run by hand.
func runtimeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:    "runtime",
		Short:  "Workflow runtime for harness integrations (internal)",
		Hidden: true,
	}
	cmd.AddCommand(runtimeMCPCmd(), runtimeOpenCodeCmd(), runtimeHookCmd(), runtimeStatusLineCmd())
	return cmd
}

// snapshotJSON is `homonto workflow snapshot --json` read in process.
func snapshotJSON(path string) (string, error) {
	b, err := json.Marshal(workflowstatus.ReadConfig(path))
	return string(b), err
}

// Runtime tools follow the same per-harness installation as the coordinator.
// An unreadable config must not enable an optional recovery path.
func runtimeFallback(path, harness string) string {
	cfg, err := config.Load(path)
	if err != nil {
		return ""
	}
	entries, err := cfg.ExpandedSubagentEntriesForTool(harness)
	if err != nil {
		return ""
	}
	var name string
	var coordinator bool
	for _, entry := range entries {
		if entry.Repo != "" {
			continue
		}
		switch entry.Resource.Source {
		case "builtin:homonto":
			coordinator = true
		case "builtin:safeguard_fallback":
			name = entry.Name
		}
	}
	if !coordinator {
		return ""
	}
	return name
}

func workflowWorkers(path, harness string, hosts []string) []string {
	if len(hosts) == 0 {
		return nil
	}
	workers := []string{"h-analyst", "h-review"}
	if cfg, err := config.Load(path); err == nil {
		entries, _ := cfg.ExpandedSubagentEntriesForTool(harness)
		for _, e := range entries {
			switch e.Resource.Source {
			case "builtin:h-analyst", "builtin:h-review":
				workers = append(workers, e.Name)
			}
		}
	}
	return workers
}

func runtimeOpenCodeCmd() *cobra.Command {
	var configPath string
	var hosts []string
	c := &cobra.Command{
		Use:   "opencode",
		Short: "Serve the runtime to OpenCode's workflow plugin over stdio (started by the plugin)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := absoluteConfig(configPath); err != nil {
				return err
			}
			relay, err := hostruntime.NewOpenCodeRelay(cmd.InOrStdin(), cmd.OutOrStdout(), hostruntime.RelayOptions{
				WorkflowWorkers: workflowWorkers(configPath, "opencode", hosts),
				Fallback:        runtimeFallback(configPath, "opencode"),
				ConfigPath:      configPath, Hosts: hosts, Version: buildinfo.Resolve(Version, buildinfo.DevVersion),
				Snapshot: func() (string, error) { return snapshotJSON(configPath) },
			})
			if err != nil {
				return err
			}
			return relay.Serve()
		},
	}
	c.Flags().StringVar(&configPath, "config", "", "absolute path of the selected homonto config")
	c.Flags().StringArrayVar(&hosts, "host", nil, "hosting provider to serve (github); repeatable")
	return c
}

func absoluteConfig(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return fmt.Errorf("--config must be the absolute selected config path")
	}
	return nil
}

func runtimeMCPCmd() *cobra.Command {
	var configPath, harness string
	var hosts []string
	var suggest bool
	c := &cobra.Command{
		Use:   "mcp",
		Short: "Serve the runtime as an MCP stdio server for the selected harness",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := absoluteConfig(configPath); err != nil {
				return err
			}
			opts := hostruntime.Options{
				ConfigPath: configPath,
				Hosts:      hosts,
				Suggest:    suggest,
				Version:    buildinfo.Resolve(Version, buildinfo.DevVersion),
			}
			var l net.Listener
			var err error
			switch harness {
			case "", "claude":
				opts.Fallback = runtimeFallback(configPath, "claude")
				session := os.Getenv(claudeSessionEnv)
				if session == "" {
					session = fmt.Sprintf("unbound-%d", os.Getpid())
				}
				opts.SessionID = session
				opts.Dialect = hostruntime.DialectClaude
				l, err = hostruntime.Listen(configPath, session)
			case "antigravity":
				opts.Fallback = runtimeFallback(configPath, "antigravity")
				opts.SessionID = "multi"
				opts.Dialect = hostruntime.DialectAntigravity
				opts.MultiSession = true
				l, err = hostruntime.ListenConfig(configPath)
			case "generic":
				opts.Fallback = runtimeFallback(configPath, "generic")
				opts.SessionID = "multi"
				opts.Dialect = hostruntime.DialectGeneric
				opts.MultiSession = true
				l, err = hostruntime.ListenGeneric(configPath)
			default:
				return fmt.Errorf("unknown runtime harness %q", harness)
			}
			if err != nil {
				return err
			}
			if harness == "" {
				harness = config.HarnessClaude
			}
			opts.WorkflowWorkers = workflowWorkers(configPath, harness, hosts)
			srv, err := hostruntime.NewServer(cmd.InOrStdin(), cmd.OutOrStdout(), opts)
			if err != nil {
				_ = l.Close()
				return err
			}
			return srv.Serve(l)
		},
	}
	c.Flags().StringVar(&configPath, "config", "", "absolute path of the selected homonto config")
	c.Flags().StringVar(&harness, "harness", "claude", "target harness (claude, antigravity, or generic)")
	c.Flags().StringArrayVar(&hosts, "host", nil, "hosting provider to serve (github); repeatable")
	c.Flags().BoolVar(&suggest, "suggest-permissions", false, "count approved shell commands for bash_allow_add suggestions")
	return c
}

func runtimeHookCmd() *cobra.Command {
	var configPath, coordinator, harness string
	var agentDirs []string
	c := &cobra.Command{
		Use:   "hook",
		Short: "Handle one hook event for the selected harness",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			switch harness {
			case "", "claude":
				return claude.RunHook(cmd.InOrStdin(), cmd.OutOrStdout(), configPath, claude.HookDeps{
					Snapshot:    snapshotJSON,
					Relay:       hostruntime.RelaySocket,
					AgentDirs:   agentDirs,
					Coordinator: coordinator,
					Suggest: func(agent, command string) string {
						return "permission suggestion for " + agent + ":\n" + renderSuggestions([]string{command}, "[subagents."+agent+".claude]")
					},
				})
			case "antigravity":
				return antigravity.RunHook(cmd.InOrStdin(), cmd.OutOrStdout(), configPath, antigravity.HookDeps{
					Snapshot:    snapshotJSON,
					Relay:       hostruntime.RelayConfigSocket,
					AgentDirs:   agentDirs,
					Coordinator: coordinator,
				})
			case "generic":
				return generic.RunHook(cmd.InOrStdin(), cmd.OutOrStdout(), configPath, generic.HookDeps{
					Snapshot:    snapshotJSON,
					Relay:       hostruntime.RelayGenericSocket,
					AgentDirs:   agentDirs,
					Coordinator: coordinator,
				})
			default:
				return fmt.Errorf("unknown runtime harness %q", harness)
			}
		},
	}
	c.Flags().StringVar(&configPath, "config", "", "absolute path of the selected homonto config")
	c.Flags().StringVar(&harness, "harness", "claude", "target harness (claude, antigravity, or generic)")
	c.Flags().StringVar(&coordinator, "coordinator", "", "agent the runtime tools belong to")
	c.Flags().StringArrayVar(&agentDirs, "agents-dir", nil, "directory of rendered agents whose homonto policies apply; repeatable")
	return c
}

func runtimeStatusLineCmd() *cobra.Command {
	var configPath string
	var workflow, hud bool
	c := &cobra.Command{
		Use:   "statusline",
		Short: "Print homonto's Claude Code status line rows",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := absoluteConfig(configPath); err != nil {
				return err
			}
			// Claude Code passes session details on stdin. homonto's row
			// depends only on the selected config; the user's own status line
			// (a HUD, say) gets the same input and keeps its rows above.
			input, _ := io.ReadAll(io.LimitReader(cmd.InOrStdin(), 1<<20))
			if home, err := os.UserHomeDir(); err == nil {
				if own := userStatusLine(cmd.Context(), home, input); own != "" {
					fmt.Fprintln(cmd.OutOrStdout(), own)
				}
			}
			if workflow {
				var snap *hostruntime.WorkflowSnapshot
				if b, err := json.Marshal(workflowstatus.ReadConfig(configPath)); err == nil {
					if s, err := hostruntime.ParseSnapshot(string(b), configPath); err == nil {
						snap = &s
					}
				}
				fmt.Fprintln(cmd.OutOrStdout(), hostruntime.StatusLine(snap))
			}
			if hud {
				fmt.Fprintln(cmd.OutOrStdout(), hostruntime.HUDPlaceholder)
			}
			return nil
		},
	}
	c.Flags().StringVar(&configPath, "config", "", "absolute path of the selected homonto config")
	c.Flags().BoolVar(&workflow, "workflow", false, "print the workflow row (the homonto plugin's status_line)")
	c.Flags().BoolVar(&hud, "hud", false, "print the HUD plugin's row")
	return c
}

// userStatusLine runs the status line command from the user's own Claude
// Code settings with the same input and returns its output, or "" when there
// is none. The project setting homonto owns replaces the user's, so this
// keeps the user's rows. Failures and slow commands yield nothing.
func userStatusLine(ctx context.Context, home string, input []byte) string {
	data, err := os.ReadFile(filepath.Join(home, ".claude", "settings.json"))
	if err != nil {
		return ""
	}
	var settings struct {
		StatusLine struct {
			Type    string `json:"type"`
			Command string `json:"command"`
		} `json:"statusLine"`
	}
	if json.Unmarshal(data, &settings) != nil || settings.StatusLine.Type != "command" {
		return ""
	}
	command := strings.TrimSpace(settings.StatusLine.Command)
	if command == "" || strings.Contains(command, "homonto runtime statusline") {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, "sh", "-c", command)
	c.Stdin = bytes.NewReader(input)
	out, err := c.Output()
	if err != nil || len(out) > 64*1024 {
		return ""
	}
	return strings.TrimRight(string(out), "\n")
}
