package ontocli

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Novirmor/homonto/internal/engines/onto/state"
	"github.com/spf13/cobra"
)

// Size triggers reassessment, not a design requirement (ADR 0113).
const (
	scaleThresholdFiles = 5
	scaleThresholdLines = 200
)

type scaleMeasurement struct {
	Files     int    `json:"files"` // non-test files
	Lines     int    `json:"lines"` // total, including tests
	TestLines int    `json:"test_lines"`
	Level     string `json:"level"`
	ScopeID   string `json:"scope_id,omitempty"`
	Recorded  bool   `json:"recorded"`
}

func (m scaleMeasurement) needsReview() bool {
	return m.Files > scaleThresholdFiles || m.Lines-m.TestLines > scaleThresholdLines
}

// Hash Git's raw paths, modes and full blob IDs along with numstat. Equal
// counts do not identify a candidate, and hashing HEAD would invalidate the
// decision when its own verification report is committed.
func diffScale(root, baseRef, head string, excluded ...string) (scaleMeasurement, [32]byte, error) {
	var m scaleMeasurement
	if strings.TrimSpace(baseRef) == "" {
		return m, [32]byte{}, fmt.Errorf("onto scale: no base ref recorded for this change — the committed diff cannot be measured without one; run `onto set base-ref <change> <ref>` first")
	}
	if strings.HasPrefix(baseRef, "-") {
		return m, [32]byte{}, fmt.Errorf("onto scale: invalid base ref %q", baseRef)
	}
	args := []string{"diff", "--no-color", "--raw", "--no-abbrev", "--numstat", "-z", "--no-renames", "--ignore-submodules=none", baseRef + ".." + head, "--"}
	if len(excluded) > 0 {
		args = append(args, ":(top)**")
		for _, path := range excluded {
			args = append(args, ":(top,exclude,literal)"+path)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), gitCmdTimeout)
	defer cancel()
	out, err := gitAt(ctx, root, args...).Output()
	if err != nil {
		return m, [32]byte{}, fmt.Errorf("onto scale: git diff failed (is %s a git repo, and is %q a valid ref?): %w", root, baseRef, err)
	}
	// With --no-renames every raw record is a header and one NUL-delimited
	// path. Consume both before parsing numstat, even for paths with tabs.
	data := string(out)
	var rawCount int
	for strings.HasPrefix(data, ":") {
		_, rest, ok := strings.Cut(data, "\x00")
		_, next, complete := strings.Cut(rest, "\x00")
		if !ok || !complete {
			return m, [32]byte{}, fmt.Errorf("onto scale: incomplete raw diff")
		}
		data = next
		rawCount++
	}
	for data != "" {
		entry, rest, ok := strings.Cut(data, "\x00")
		data = rest
		cols := strings.SplitN(entry, "\t", 3)
		if !ok || len(cols) != 3 || cols[2] == "" {
			return m, [32]byte{}, fmt.Errorf("onto scale: malformed numstat")
		}
		rawCount--
		var lines int
		if cols[0] != "-" || cols[1] != "-" { // binary changes have no line count
			add, addErr := strconv.Atoi(cols[0])
			del, delErr := strconv.Atoi(cols[1])
			if addErr != nil || delErr != nil || add < 0 || del < 0 {
				return m, [32]byte{}, fmt.Errorf("onto scale: invalid numstat counts")
			}
			lines = add + del
		}
		m.Lines += lines
		if isTestPath(cols[2]) {
			m.TestLines += lines
		} else {
			m.Files++
		}
	}
	if rawCount != 0 {
		return m, [32]byte{}, fmt.Errorf("onto scale: raw diff and numstat disagree")
	}
	return m, sha256.Sum256(out), nil
}

func stateDiffScale(root string, st ontostate.State, heads map[string]string) (scaleMeasurement, error) {
	m := scaleMeasurement{Level: "full"}
	dirs, err := stateSourceDirs(root, st)
	if err != nil {
		return m, err
	}
	// Legacy state has only a config-repository diff anchor. Never reuse that
	// scalar SHA in another object store; retain its shipped measurement.
	if st.RepoMode != "explicit" {
		dirs = map[string]string{"": dirs[""]}
	}
	scope := sha256.New()
	for _, alias := range slices.Sorted(maps.Keys(dirs)) {
		dir := dirs[alias]
		base := st.BaseRef
		if st.RepoMode == "explicit" {
			base = st.RepoBases[alias].BaseRef
		}
		var excluded []string
		if prefix, combined := recordsGitPrefix(root, dir); combined {
			for _, tree := range []string{"changes", "tasks", "specs", "adr", "guides", ".workflow"} {
				excluded = append(excluded, filepath.ToSlash(filepath.Join(prefix, tree)))
			}
		}
		head := "HEAD"
		if heads != nil {
			head = heads[alias]
			if !fullCommitID.MatchString(head) {
				return m, fmt.Errorf("onto scale: missing canonical head for %s", entryDisplayName(alias))
			}
		}
		part, digest, err := diffScale(dir, base, head, excluded...)
		if err != nil {
			return m, fmt.Errorf("repository %s: %w", entryDisplayName(alias), err)
		}
		fmt.Fprintf(scope, "%s\x00%s\x00%x\n", alias, base, digest)
		m.Files += part.Files
		m.Lines += part.Lines
		m.TestLines += part.TestLines
	}
	if st.Workflow == "light" && st.Verify.Scale != "full" {
		m.Level = "light"
		if m.needsReview() {
			m.ScopeID = fmt.Sprintf("%x", scope.Sum(nil))
		}
	}
	return m, nil
}

// checkLightScope is independent of whether the caller ran scale --set.
// On pass, measure the heads being recorded. Later checks remeasure the live
// candidate, including on recovery after the archive directory already moved.
func checkLightScope(root, changeDir string, st ontostate.State, heads map[string]string) error {
	if st.Workflow != "light" {
		return nil
	}
	if st.Verify.Scale == "full" {
		return lightFullScale("onto verification", st.Change, st)
	}
	m, err := stateDiffScale(root, st, heads)
	if err != nil {
		return err
	}
	if m.ScopeID != "" && !ontostate.LightScopeReason(filepath.Join(changeDir, "verification.md"), m.ScopeID) {
		return fmt.Errorf("reassess scope: %d non-test files, %d non-test lines; record `Light scope: %s <reason>` in verification.md or run `onto set workflow %s full`", m.Files, m.Lines-m.TestLines, m.ScopeID, st.Change)
	}
	return nil
}

// isTestPath identifies tests excluded from both size signals.
func isTestPath(path string) bool {
	base := filepath.Base(path)
	if strings.HasSuffix(base, "_test.go") ||
		strings.Contains(base, ".test.") || strings.Contains(base, ".spec.") ||
		strings.HasPrefix(base, "test_") {
		return true
	}
	// Any path segment named "test" or "tests" marks a test tree, whether the
	// path is rooted (test/…) or nested (internal/x/tests/…).
	for _, seg := range strings.Split(path, "/") {
		if seg == "test" || seg == "tests" {
			return true
		}
	}
	return false
}

// scaleCmd reports the workflow's level and any outstanding size signal.
func scaleCmd() *cobra.Command {
	var (
		dir    string
		doSet  bool
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "scale <change>",
		Short: "Measure the committed diff and flag light changes needing a scope review",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if err := ontoFramework.ValidChangeName(name); err != nil {
				return err
			}
			var m scaleMeasurement
			measure := func(st *ontostate.State) error {
				var err error
				m, err = stateDiffScale(dir, *st, nil)
				return err
			}
			if doSet {
				if err := updateChange(dir, name, func(st *ontostate.State) error {
					if err := measure(st); err != nil {
						return err
					}
					if m.Level == "full" {
						if err := lightFullScale("onto scale --set", name, *st); err != nil {
							return err
						}
					}
					st.Verify.Scale = m.Level
					m.Recorded = true
					return nil
				}); err != nil {
					return err
				}
			} else {
				st, err := ontostate.LoadChange(filepath.Join(changesDir(dir), name))
				if err != nil {
					return err
				}
				if st.Change != name {
					return fmt.Errorf("onto scale: state change %q does not match directory %q", st.Change, name)
				}
				if err := measure(&st); err != nil {
					return err
				}
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(m)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s: %d non-test file(s), %d changed line(s) (%d in tests) → verify-scale %s%s\n",
				name, m.Files, m.Lines, m.TestLines, m.Level, map[bool]string{true: " (recorded)", false: ""}[doSet])
			if m.ScopeID != "" {
				fmt.Fprintf(cmd.OutOrStdout(), "Reassess risk before pass: record `Light scope: %s <reason>` in verification.md or run `onto set workflow %s full`.\n", m.ScopeID, name)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", ".", "workspace root containing the change")
	cmd.Flags().BoolVar(&doSet, "set", false, "record the workflow's verification level; does not satisfy a scope review")
	cmd.Flags().BoolVar(&asJSON, "json", false, "emit the measurement as JSON")
	return cmd
}
