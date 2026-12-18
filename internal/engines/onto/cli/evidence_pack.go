package ontocli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Novirmor/homonto/internal/engines/onto/state"
	"github.com/spf13/cobra"
)

// Pack inputs are observations from the caller, never commands to execute or
// evidence receipts. A missing exit status or output must not become a pass.
type packCheck struct {
	Repo      string   `json:"repo"`
	Head      string   `json:"head"`
	Scenarios []string `json:"scenarios"`
	Command   string   `json:"command"`
	Exit      *int     `json:"exit"`
	Output    *string  `json:"output"`
	Probe     string   `json:"probe"`
}

func evidencePackCmd() *cobra.Command {
	var root string
	var diff, checks bool
	cmd := &cobra.Command{
		Use:   "pack <change>",
		Short: "Print a pending verification draft for independent review",
		Long: `Print Markdown with source checkouts, frozen bases, candidate OIDs and
scenario locations. With --checks, read a JSON array from stdin. Each item
requires head (full OID), command, exit and output; repo is required for
multiple sources. Optional: scenarios (ID array), probe (literal script).
Only include results obtained at the listed checkout root. Review the draft
before sharing. Does not run checks, write records or decide a verdict.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var observations []packCheck
			if checks {
				var err error
				observations, err = readPackChecks(cmd.InOrStdin())
				if err != nil {
					return fmt.Errorf("onto evidence pack: --checks: %w", err)
				}
			}
			pack, err := buildEvidencePack(root, args[0], diff, observations)
			if err != nil {
				return fmt.Errorf("onto evidence pack: %w", err)
			}
			_, err = io.WriteString(cmd.OutOrStdout(), pack)
			return err
		},
	}
	cmd.Flags().StringVar(&root, "dir", ".", "workspace root containing the change")
	cmd.Flags().BoolVar(&diff, "diff", false, "include committed Git source patches (excluding workflow bookkeeping)")
	cmd.Flags().BoolVar(&checks, "checks", false, "include captured checks from a JSON array on stdin")
	return cmd
}

const packLimit = 1 << 20

func readPackChecks(r io.Reader) ([]packCheck, error) {
	data, err := io.ReadAll(io.LimitReader(r, packLimit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > packLimit || !utf8.Valid(data) {
		return nil, fmt.Errorf("expected UTF-8 JSON up to %d bytes", packLimit)
	}
	var checks []packCheck
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&checks); err != nil {
		return nil, err
	}
	if len(checks) == 0 || d.Decode(new(any)) != io.EOF {
		return nil, fmt.Errorf("expected one non-empty array")
	}
	return checks, nil
}

// Prefix every literal line, including blank lines. Neither a command's output
// nor a patch may introduce a machine-readable Result: or Scenario-ID: marker.
func packLiteral(b *strings.Builder, text string) {
	b.WriteString("    |")
	b.WriteString(strings.ReplaceAll(text, "\n", "\n    |"))
	b.WriteByte('\n')
}

func buildEvidencePack(root, name string, diff bool, checks []packCheck) (string, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	dir, st, err := inspectActiveChange(root, name)
	if err != nil {
		return "", err
	}
	if err := requireFull(st); err != nil {
		return "", err
	}
	if st.Phase != "verify" && st.Phase != "close" {
		return "", fmt.Errorf("expected verify or close, got %q", st.Phase)
	}
	index, err := loadScenarioIndex(dir)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Verification: %s\n\nResult: pending\n\nChange directory: %q\n\n", name, dir)
	b.WriteString("## Scenario index\n")
	for _, id := range slices.Sorted(maps.Keys(index)) {
		if problem := scenarioAmbiguity(id, index[id]); problem != "" {
			return "", fmt.Errorf("%s", problem)
		}
		d := index[id][0]
		fmt.Fprintf(&b, "- %q at %q:%d", id, d.Path, d.Line)
		if d.Name != "" {
			fmt.Fprintf(&b, " — %q / %q", d.Requirement, d.Name)
		}
		b.WriteByte('\n')
	}
	if len(index) == 0 {
		b.WriteString("No scenario IDs found. Check declarations before claiming coverage.\n")
	}
	dirs, err := stateSourceDirs(root, st)
	if err != nil {
		return "", err
	}
	heads := make(map[string]string, len(dirs))
	aliases := slices.Sorted(maps.Keys(dirs))
	for _, alias := range aliases {
		head, err := appendPackSource(&b, root, st, alias, dirs[alias], diff)
		if err != nil {
			return "", fmt.Errorf("repository %s: %w", entryDisplayName(alias), err)
		}
		heads[alias] = head
	}
	for i, c := range checks {
		if c.Repo == "" {
			if len(aliases) != 1 {
				return "", fmt.Errorf("E%d: specify repo for each check", i+1)
			}
			c.Repo = aliases[0]
		}
		if err := c.appendTo(&b, i+1, heads, index); err != nil {
			return "", err
		}
	}
	// Avoid publishing a mixture of revisions if a writer was still active.
	current, err := captureVerifyHeads(root, st)
	if err != nil {
		return "", err
	}
	if !maps.Equal(heads, current) {
		return "", fmt.Errorf("candidate changed while preparing evidence")
	}
	worktrees, err := sourceDirt(root, st, dirs)
	if err != nil {
		return "", err
	}
	for _, tree := range worktrees {
		for _, entry := range tree.Entries {
			if entry.Class == "source" {
				return "", fmt.Errorf("repository %s: uncommitted source %q is not covered by HEAD", tree.Name, entry.Path)
			}
		}
	}
	return numberPackSections(b.String()), nil
}

// Generated section headings are the only unindented H2 lines. Keep their
// ranges on the headings so the caller can send exact slices to both lenses.
func numberPackSections(draft string) string {
	var out strings.Builder
	intro, rest, _ := strings.Cut(draft, "\n## ")
	out.WriteString(intro)
	line := strings.Count(intro, "\n") + 2
	for section := range strings.SplitSeq(rest, "\n## ") {
		heading, body, _ := strings.Cut(section, "\n")
		end := line + strings.Count(strings.TrimSuffix(body, "\n"), "\n") + 1
		fmt.Fprintf(&out, "\n## %s (lines %d–%d)\n%s", heading, line, end, body)
		line += strings.Count(section, "\n") + 1
	}
	return out.String()
}

func (c packCheck) appendTo(b *strings.Builder, n int, heads map[string]string, index scenarioIndex) error {
	head, ok := heads[c.Repo]
	if !ok || c.Head != head {
		return fmt.Errorf("E%d: unknown repo or head does not match the candidate for %q", n, c.Repo)
	}
	if strings.TrimSpace(c.Command) == "" || c.Exit == nil || c.Output == nil {
		return fmt.Errorf("E%d: command, exit and output are required", n)
	}
	fmt.Fprintf(b, "\n## E%d — Repo %q, exit %d\n", n, entryDisplayName(c.Repo), *c.Exit)
	for _, id := range c.Scenarios {
		if len(index[id]) != 1 {
			return fmt.Errorf("E%d: unknown Scenario-ID %q", n, id)
		}
		fmt.Fprintf(b, "- %q\n", id)
	}
	b.WriteString("\nCommand:\n\n")
	packLiteral(b, c.Command)
	if c.Probe != "" {
		b.WriteString("\nProbe:\n\n")
		packLiteral(b, c.Probe)
	}
	fmt.Fprintf(b, "\nOutput (%d bytes):\n\n", len(*c.Output))
	packLiteral(b, *c.Output)
	return nil
}

func appendPackSource(b *strings.Builder, root string, st ontostate.State, alias, dir string, diff bool) (string, error) {
	base := st.RepoBases[alias].BaseRef
	if alias == "" && base == "" {
		base = st.BaseRef
	}
	if !fullCommitID.MatchString(base) {
		return "", fmt.Errorf("missing frozen base_ref; cannot infer a diff anchor")
	}
	head, err := resolveCommit(dir, "HEAD")
	if err != nil {
		return "", err
	}
	if err := isAncestor(dir, base, head); err != nil {
		return "", fmt.Errorf("invalid base_ref: %w", err)
	}
	fmt.Fprintf(b, "\n## Repo %q\n\n- Cwd: %q\n- Base: %s\n- Candidate: %s\n", entryDisplayName(alias), dir, base, head)
	if !diff {
		return head, nil
	}
	args := []string{"diff", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", "--ignore-submodules=none", "--full-index", base, head, "--"}
	args = append(args, sourcePathspecs(root, dir)...)
	ctx, cancel := context.WithTimeout(context.Background(), gitCmdTimeout)
	defer cancel()
	cmd := gitAt(ctx, dir, args...)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		return "", err
	}
	patch, err := io.ReadAll(io.LimitReader(pipe, packLimit+1))
	if err != nil || len(patch) > packLimit {
		cancel()
	}
	waitErr := cmd.Wait()
	if err != nil {
		return "", err
	}
	if len(patch) > packLimit || !utf8.Valid(patch) {
		return "", fmt.Errorf("diff exceeds %d bytes or is not UTF-8; omit --diff and supply the patch separately", packLimit)
	}
	if waitErr != nil {
		return "", fmt.Errorf("git diff: %w", waitErr)
	}
	b.WriteString("\nCommitted source diff (workflow bookkeeping excluded):\n\n")
	packLiteral(b, string(patch))
	return head, nil
}
