package safety

import (
	"os"
	"testing"
)

// TestMain drops the project directory a surrounding Claude Code session
// exports: the hook under test would take it for the test project's.
func TestMain(m *testing.M) {
	_ = os.Unsetenv("CLAUDE_PROJECT_DIR")
	os.Exit(m.Run())
}
