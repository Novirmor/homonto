package cli

import (
	"bufio"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"

	"github.com/Novirmor/homonto/internal/config"
	"github.com/spf13/cobra"
)

// permissionsCmd groups the permission-suggestion surface (ADR 0029). The
// OpenCode permission-observer plugin (shipped as catalog content) keeps
// approved commands in memory and sends a candidate once per session; this
// command validates and renders the suggestion. Nothing is ever written or
// recorded here — the user pastes the snippet into homonto.toml.
func permissionsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "permissions",
		Short: "Render reviewed Bash allowlist suggestions (writes nothing)",
	}
	cmd.AddCommand(permissionsSuggestCmd())
	return cmd
}

func permissionsSuggestCmd() *cobra.Command {
	var harness string
	cmd := &cobra.Command{
		Use:   "suggest",
		Short: "Render a bash_allow_add snippet for approved commands (stdin)",
		Long: "Reads one exact command per line from stdin, validates each against " +
			"the additive-allow rules (no patterns, no shell composition, no " +
			"credentials, no destructive or privilege-escalating commands), and " +
			"prints the [subagents.<name>.<harness>] bash_allow_add TOML snippet " +
			"(--harness opencode, the default, or claude). " +
			"Nothing is written; the user reviews and pastes.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !slices.Contains(config.HarnessIDs(), harness) {
				return fmt.Errorf("--harness %q: valid harnesses are %s", harness, strings.Join(config.HarnessIDs(), ", "))
			}
			cmds, err := readCommandLines(cmd.InOrStdin())
			if err != nil {
				return err
			}
			if len(cmds) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "no commands given (stdin was empty)")
				return nil
			}
			fmt.Fprint(cmd.OutOrStdout(), renderSuggestions(cmds, "[subagents.<name>."+harness+"]"))
			return nil
		},
	}
	cmd.Flags().StringVar(&harness, "harness", config.HarnessOpenCode, "harness whose [subagents.<name>.<harness>] block the snippet targets")
	return cmd
}

// renderSuggestions validates candidate commands and renders the reviewed
// bash_allow_add snippet for block. Nothing is written.
func renderSuggestions(cmds []string, block string) string {
	var b strings.Builder
	seen := map[string]bool{}
	var valid []string
	for _, c := range cmds {
		if seen[c] {
			continue
		}
		seen[c] = true
		if err := suggestToken(c); err != nil {
			fmt.Fprintf(&b, "# rejected: %s\n", err)
			continue
		}
		valid = append(valid, c)
	}
	if len(valid) == 0 {
		b.WriteString("# nothing to suggest\n")
		return b.String()
	}
	sort.Strings(valid)
	fmt.Fprintf(&b, "# reviewed suggestions — paste under the agent's %s block\n", block)
	b.WriteString("bash_allow_add = [\n")
	for _, c := range valid {
		fmt.Fprintf(&b, "  %q,\n", c)
	}
	b.WriteString("]\n")
	return b.String()
}

// readCommandLines reads one command per line; blank lines are skipped.
func readCommandLines(r io.Reader) ([]string, error) {
	var out []string
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 4096), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		out = append(out, line)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("permissions suggest: reading stdin: %w", err)
	}
	return out, nil
}

// suggestToken is the shared validation for a suggestion candidate — the same
// rules config load applies to bash_allow_add entries (ADR 0029): exact
// commands only, no shell composition, no credential-like or destructive
// content.
func suggestToken(cmdLine string) error {
	return config.ValidateBashAllowAdd(cmdLine)
}
