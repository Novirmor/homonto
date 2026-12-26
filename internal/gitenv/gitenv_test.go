package gitenv

import (
	"slices"
	"testing"
)

func TestEnvironmentsDropRepositoryOverrides(t *testing.T) {
	t.Setenv("GIT_DIR", "/elsewhere/.git")
	t.Setenv("GIT_INDEX_FILE", "/elsewhere/index")
	t.Setenv("GIT_SSH_COMMAND", "ssh -i key")
	t.Setenv("HOMONTO_GITENV_TEST", "kept")
	for name, tc := range map[string]struct {
		env     []string
		wantSSH bool
	}{
		"isolated":           {Isolated(), false},
		"without repository": {WithoutRepository(), true},
	} {
		if slices.Contains(tc.env, "GIT_DIR=/elsewhere/.git") || slices.Contains(tc.env, "GIT_INDEX_FILE=/elsewhere/index") {
			t.Errorf("%s: a repository override survived", name)
		}
		if got := slices.Contains(tc.env, "GIT_SSH_COMMAND=ssh -i key"); got != tc.wantSSH {
			t.Errorf("%s: GIT_SSH_COMMAND kept = %v, want %v", name, got, tc.wantSSH)
		}
		if !slices.Contains(tc.env, "HOMONTO_GITENV_TEST=kept") {
			t.Errorf("%s: an unrelated variable was dropped", name)
		}
	}
}
