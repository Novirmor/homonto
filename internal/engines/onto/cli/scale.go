package ontocli

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Novirmor/homonto/internal/engines/onto/state"
	"github.com/spf13/cobra"
)

// scaleThresholdFiles / scaleThresholdLines are the size gates above which a
// change verifies at "full" scale. The file gate mirrors the tweak preset's ≤5
// non-test-file limit, so a change larger than a tweak gets full verification.
const (
	scaleThresholdFiles = 5
	scaleThresholdLines = 200
)

// diffScale measures the change's diff against its base ref and returns the
// non-test file count, total changed lines, and the derived level. It shells
// out to git; a non-repo/parse failure is surfaced by the caller.
//
// A missing base ref is an ERROR, not a fallback. The old fallback measured
// the worktree against HEAD — but the workflow commits per task, so at verify
// time the tree is clean and a 1000-line change scored {files:0, lines:0} →
// "light", silently selecting the weakest verification gate on the default
// path (nothing else requires base-ref to be recorded).
func diffScale(root, baseRef string, excluded ...string) (files, lines int, level string, err error) {
	if strings.TrimSpace(baseRef) == "" {
		return 0, 0, "", fmt.Errorf("onto scale: no base ref recorded for this change — the committed diff cannot be measured without one; run `onto set base-ref <change> <ref>` first")
	}
	if strings.HasPrefix(baseRef, "-") {
		return 0, 0, "", fmt.Errorf("onto scale: invalid base ref %q", baseRef)
	}
	args := []string{"diff", "--numstat", "-z", "--no-renames", baseRef + "..HEAD", "--"}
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
		return 0, 0, "", fmt.Errorf("onto scale: git diff failed (is %s a git repo, and is %q a valid ref?): %w", root, baseRef, err)
	}
	for _, entry := range strings.Split(string(out), "\x00") {
		cols := strings.SplitN(entry, "\t", 3)
		if len(cols) < 3 {
			continue
		}
		path := cols[2]
		// A binary file shows "-" for add/del; count it as one changed file, no lines.
		add, _ := strconv.Atoi(cols[0])
		del, _ := strconv.Atoi(cols[1])
		lines += add + del
		if !isTestPath(path) {
			files++
		}
	}
	level = "light"
	if files > scaleThresholdFiles || lines > scaleThresholdLines {
		level = "full"
	}
	return files, lines, level, nil
}

func stateDiffScale(root string, st ontostate.State) (files, lines int, level string, err error) {
	dirs, err := stateSourceDirs(root, st)
	if err != nil {
		return 0, 0, "", err
	}
	// Legacy state has only a config-repository diff anchor. Never reuse that
	// scalar SHA in another object store; retain its shipped measurement.
	if st.RepoMode != "explicit" {
		dirs = map[string]string{"": dirs[""]}
	}
	for alias, dir := range dirs {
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
		f, l, _, err := diffScale(dir, base, excluded...)
		if err != nil {
			return 0, 0, "", fmt.Errorf("repository %s: %w", entryDisplayName(alias), err)
		}
		files += f
		lines += l
	}
	level = "light"
	if files > scaleThresholdFiles || lines > scaleThresholdLines {
		level = "full"
	}
	return files, lines, level, nil
}

// isTestPath reports whether a changed path is a test file (excluded from the
// file-count gate, mirroring the preset limits that never count tests).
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

// scaleCmd builds "onto scale <change> [--set]": measure the change's diff and
// derive the verification level (light|full) from it — a measured fact rather
// than a judgment call (B1). --set records it via verify-scale.
func scaleCmd() *cobra.Command {
	var (
		dir    string
		doSet  bool
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "scale <change>",
		Short: "Derive the verification level from the change's measured diff",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if err := ontoFramework.ValidChangeName(name); err != nil {
				return err
			}
			var files, lines int
			var level string
			measure := func(st *ontostate.State) error {
				var err error
				files, lines, level, err = stateDiffScale(dir, *st)
				return err
			}
			if doSet {
				if err := updateChange(dir, name, func(st *ontostate.State) error {
					if err := measure(st); err != nil {
						return err
					}
					if level == "full" {
						if err := lightFullScale("onto scale --set", name, *st); err != nil {
							return err
						}
					}
					st.Verify.Scale = level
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
				fmt.Fprintf(cmd.OutOrStdout(), "{\"files\":%d,\"lines\":%d,\"level\":%q,\"recorded\":%t}\n", files, lines, level, doSet)
				return nil
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s: %d non-test file(s), %d changed line(s) → verify-scale %s%s\n",
				name, files, lines, level, map[bool]string{true: " (recorded)", false: ""}[doSet])
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", ".", "workspace root containing the change")
	cmd.Flags().BoolVar(&doSet, "set", false, "record the derived level via verify-scale")
	cmd.Flags().BoolVar(&asJSON, "json", false, "emit the measurement as JSON")
	return cmd
}
