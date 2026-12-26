// Package gitenv builds the environment for the Git processes homonto starts.
// GIT_DIR and its relatives override even `git -C <dir>`, so a command run from
// a Git hook or `git rebase --exec` would otherwise reach the caller's
// repository instead of the one homonto named.
package gitenv

import (
	"os"
	"strings"
)

// repository names the variables that select a repository, index or object
// store, or change how pathspecs are read.
var repository = map[string]bool{
	"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_COMMON_DIR": true, "GIT_INDEX_FILE": true,
	"GIT_OBJECT_DIRECTORY": true, "GIT_ALTERNATE_OBJECT_DIRECTORIES": true,
	"GIT_PREFIX": true, "GIT_NAMESPACE": true,
	"GIT_LITERAL_PATHSPECS": true, "GIT_GLOB_PATHSPECS": true, "GIT_NOGLOB_PATHSPECS": true, "GIT_ICASE_PATHSPECS": true,
	"GIT_OPTIONAL_LOCKS": true,
}

// Isolated is the environment for local probes and worktree operations: no
// caller GIT_* setting survives, inspection does not refresh an index, and Git
// never prompts.
func Isolated() []string {
	env := without(func(key string) bool { return strings.HasPrefix(key, "GIT_") })
	return append(env, "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0")
}

// WithoutRepository drops only the repository overrides. Identity, transport
// and credential settings (GIT_AUTHOR_NAME, GIT_SSH_COMMAND, GIT_ASKPASS) stay,
// for commits and network fetches that need them.
func WithoutRepository() []string {
	return without(func(key string) bool { return repository[key] })
}

func without(drop func(key string) bool) []string {
	env := []string{}
	for _, entry := range os.Environ() {
		if key, _, _ := strings.Cut(entry, "="); !drop(key) {
			env = append(env, entry)
		}
	}
	return env
}
