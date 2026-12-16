package harness

import (
	"path/filepath"
	"testing"
)

func TestServiceRejectsSharedSessionData(t *testing.T) {
	t.Parallel()
	h := New(t, "")
	if err := h.checkServiceHome(); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	for _, override := range []string{
		"HOME=" + other,
		"XDG_DATA_HOME=" + filepath.Join(other, ".local", "share"),
		"XDG_STATE_HOME=" + filepath.Join(other, ".local", "state"),
		"XDG_DATA_HOME=",
	} {
		copy := *h
		copy.Env = append(h.Env, override)
		if copy.checkServiceHome() == nil {
			t.Fatalf("accepted unsafe service override %q", override)
		}
	}
}
