package ontocli

import (
	"context"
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

type scaleMeasurement struct {
	Files     int    `json:"files"` // non-test files
	Lines     int    `json:"lines"` // total, including tests
	TestLines int    `json:"test_lines"`
	Level     string `json:"level"`
	Recorded  bool   `json:"recorded"`
}

func diffScale(root, baseRef, head string, pathspecs ...string) (scaleMeasurement, error) {
	var m scaleMeasurement
	if strings.TrimSpace(baseRef) == "" {
		return m, fmt.Errorf("onto scale: no base ref recorded for this change — the committed diff cannot be measured without one; run `onto set base-ref <change> <ref>` first")
	}
	if strings.HasPrefix(baseRef, "-") {
		return m, fmt.Errorf("onto scale: invalid base ref %q", baseRef)
	}
	args := []string{"diff", "--no-color", "--numstat", "-z", "--no-renames", "--ignore-submodules=none", baseRef + ".." + head, "--"}
	args = append(args, pathspecs...)
	ctx, cancel := context.WithTimeout(context.Background(), gitCmdTimeout)
	defer cancel()
	out, err := gitAt(ctx, root, args...).Output()
	if err != nil {
		return m, fmt.Errorf("onto scale: git diff failed (is %s a git repo, and is %q a valid ref?): %w", root, baseRef, err)
	}
	data := string(out)
	for data != "" {
		entry, rest, ok := strings.Cut(data, "\x00")
		data = rest
		cols := strings.SplitN(entry, "\t", 3)
		if !ok || len(cols) != 3 || cols[2] == "" {
			return m, fmt.Errorf("onto scale: malformed numstat")
		}
		var lines int
		if cols[0] != "-" || cols[1] != "-" { // binary changes have no line count
			add, addErr := strconv.Atoi(cols[0])
			del, delErr := strconv.Atoi(cols[1])
			if addErr != nil || delErr != nil || add < 0 || del < 0 {
				return m, fmt.Errorf("onto scale: invalid numstat counts")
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
	return m, nil
}

// sourcePathspecs keeps the measured and displayed source diffs in sync.
func sourcePathspecs(root, dir string) []string {
	prefix, combined := recordsGitPrefix(root, dir)
	if !combined {
		return nil
	}
	paths := []string{":(top)**"}
	for _, tree := range []string{"changes", "tasks", "specs", "adr", "guides", ".workflow"} {
		paths = append(paths, ":(top,exclude,literal)"+filepath.ToSlash(filepath.Join(prefix, tree)))
	}
	return paths
}

func stateDiffScale(root string, st ontostate.State) (scaleMeasurement, error) {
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
	for _, alias := range slices.Sorted(maps.Keys(dirs)) {
		dir := dirs[alias]
		base := st.BaseRef
		if st.RepoMode == "explicit" {
			base = st.RepoBases[alias].BaseRef
		}
		part, err := diffScale(dir, base, "HEAD", sourcePathspecs(root, dir)...)
		if err != nil {
			return m, fmt.Errorf("repository %s: %w", entryDisplayName(alias), err)
		}
		m.Files += part.Files
		m.Lines += part.Lines
		m.TestLines += part.TestLines
	}
	return m, nil
}

// isTestPath separates test lines from the source measurement.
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

// scaleCmd measures the committed source diff for the verification report.
func scaleCmd() *cobra.Command {
	var (
		dir    string
		doSet  bool
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "scale <change>",
		Short: "Measure the committed diff for full verification",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if err := ontoFramework.ValidChangeName(name); err != nil {
				return err
			}
			var m scaleMeasurement
			measure := func(st *ontostate.State) error {
				var err error
				m, err = stateDiffScale(dir, *st)
				return err
			}
			if doSet {
				if err := updateChange(dir, name, false, func(st *ontostate.State) error {
					if err := measure(st); err != nil {
						return err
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
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", ".", "workspace root containing the change")
	cmd.Flags().BoolVar(&doSet, "set", false, "record full verification scale")
	cmd.Flags().BoolVar(&asJSON, "json", false, "emit the measurement as JSON")
	return cmd
}
