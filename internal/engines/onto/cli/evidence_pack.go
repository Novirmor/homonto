package ontocli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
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

// packLineLimit keeps every generated line well inside preflight's per-range
// budget, so a draft pack prints can always be shared as written.
const packLineLimit = 4 << 10

// Prefix every literal line, including blank lines. Neither a command's output
// nor a patch may introduce a machine-readable Result: or Scenario-ID: marker.
// A line longer than packLineLimit continues on lines prefixed with `>`;
// nothing is dropped.
func packLiteral(b *strings.Builder, text string) {
	for line := range strings.SplitSeq(text, "\n") {
		prefix := "    |"
		for {
			cut := len(line)
			if cut > packLineLimit {
				cut = packLineLimit
				for cut > 0 && !utf8.RuneStart(line[cut]) {
					cut--
				}
			}
			b.WriteString(prefix)
			b.WriteString(line[:cut])
			b.WriteByte('\n')
			line, prefix = line[cut:], "    >"
			if line == "" {
				break
			}
		}
	}
}

func inspectPackChange(root, name string) (string, ontostate.State, error) {
	dir, st, err := inspectActiveChange(root, name)
	if err != nil {
		return "", st, err
	}
	if err := requireFull(st); err != nil {
		return "", st, err
	}
	// The dispatcher may route a change to verify before the recorded phase
	// advances; honor the same derived phase the onto-verify entry check does.
	if st.Phase != "verify" && st.Phase != "close" && ontostate.DeriveWorkingPhase(dir, st) != "verify" {
		return "", st, fmt.Errorf("expected verify or close, got %q", st.Phase)
	}
	return dir, st, nil
}

func buildEvidencePack(root, name string, diff bool, checks []packCheck) (string, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	dir, st, err := inspectPackChange(root, name)
	if err != nil {
		return "", err
	}
	index, err := loadScenarioIndex(dir)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Verification: %s\n\nResult: pending\n\nChange directory: %q\n\nLiteral lines start with `|`; `>` continues a line longer than %d bytes.\n\n", name, dir, packLineLimit)
	b.WriteString("## Scenario index\n")
	for _, id := range slices.Sorted(maps.Keys(index)) {
		if problem := scenarioAmbiguity(id, index[id]); problem != "" {
			return "", fmt.Errorf("%s", problem)
		}
		d := index[id][0]
		if d.Path == "verification.md" {
			fmt.Fprintf(&b, "- %q declared below (previously at %q:%d)", id, d.Path, d.Line)
		} else {
			fmt.Fprintf(&b, "- %q at %q:%d", id, d.Path, d.Line)
		}
		if d.Name != "" {
			fmt.Fprintf(&b, " — %q / %q", d.Requirement, d.Name)
		}
		b.WriteByte('\n')
		if d.Path == "verification.md" {
			// Staging this draft replaces the declaration's original location.
			fmt.Fprintf(&b, "Scenario-ID: %s\n", id)
		}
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
		if _, declared := dirs[c.Repo]; !declared && c.Repo == entryDisplayName("") {
			// The draft names the config repository "config"; accept it back.
			c.Repo = ""
		} else if c.Repo == "" {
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

// Only the change record is a portable shared location for builtin skeptics.
// Opening a coordinator-supplied path would say nothing about worker access.
func evidencePreflightCmd() *cobra.Command {
	var root string
	cmd := &cobra.Command{
		Use:   "preflight <change>",
		Short: "Locate the shared pending verification draft and print bounded read ranges",
		Long: `Check the active change's verification.md, never a private scratch path.
Print the absolute path, digest and 1-based line ranges for all selected skeptics.
This checks the shared record, not runtime permissions or evidence completeness.
Confirm the workers read the draft before counting either pass.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, _, err := inspectPackChange(root, args[0])
			if err != nil {
				return err
			}
			path, err := filepath.Abs(filepath.Join(dir, "verification.md"))
			if err != nil {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("onto evidence preflight: %w; stage a safe pending draft or supply permitted evidence inline", err)
			}
			if line, ok := ontostate.ReadVerificationResult(bytes.NewReader(data)); !ok || line != "Result: pending" {
				return fmt.Errorf("onto evidence preflight: %s must have exactly one Result: pending line; preserve finalized reports", path)
			}
			ranges, err := draftReadRanges(data)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Shared draft: %q\nSHA-256: %x\nRead lines (1-based, inclusive): %s\n", path, sha256.Sum256(data), strings.Join(ranges, ", "))
			return err
		},
	}
	cmd.Flags().StringVar(&root, "dir", ".", "workspace root containing the change")
	return cmd
}

func draftReadRanges(data []byte) ([]string, error) {
	// Leave room for tool annotations and line numbers. Never truncate a line.
	const budget = 8 << 10
	var ranges []string
	start, end, size := 1, 0, 0
	for line := range bytes.SplitAfterSeq(data, []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		if len(line) > budget {
			return nil, fmt.Errorf("onto evidence preflight: line %d exceeds %d bytes; supply that evidence in smaller readable sections", end+1, budget)
		}
		if size+len(line) > budget {
			ranges = append(ranges, fmt.Sprintf("%d-%d", start, end))
			start, size = end+1, 0
		}
		end++
		size += len(line)
	}
	return append(ranges, fmt.Sprintf("%d-%d", start, end)), nil
}

// Generated section headings are the only unindented H2 lines. Keep their
// ranges on the headings so the caller can send exact slices to every lens.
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
	head, err := resolveCommit(dir, "HEAD")
	if err != nil {
		return "", err
	}
	if !fullCommitID.MatchString(base) {
		if st.RepoMode == "explicit" || alias == "" {
			return "", fmt.Errorf("missing frozen base_ref; cannot infer a diff anchor")
		}
		// Legacy scope froze only the config repository's diff anchor. Never
		// reuse that scalar SHA in another object store; list the candidate.
		fmt.Fprintf(b, "\n## Repo %q\n\n- Cwd: %q\n- Base: none recorded (legacy scope; no diff)\n- Candidate: %s\n", entryDisplayName(alias), dir, head)
		return head, nil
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
