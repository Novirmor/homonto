package engine

import (
	"os/exec"
	"strings"
	"testing"
)

// A repository the lane creates keeps git's automatic maintenance off: its
// lock appears and disappears while interrupt_test.go copies the workspace.
func TestLaneRepositoriesDisableAutomaticGitMaintenance(t *testing.T) {
	t.Parallel()
	w := newWorkspace(t, "to")
	for key, want := range map[string]string{"gc.auto": "0", "maintenance.auto": "false"} {
		cmd := exec.Command("git", "config", "--local", "--get", key)
		cmd.Dir = w.root
		out, err := cmd.Output()
		if got := strings.TrimSpace(string(out)); err != nil || got != want {
			t.Errorf("repository %s = %q, %v; want %q", key, got, err, want)
		}
	}
}
