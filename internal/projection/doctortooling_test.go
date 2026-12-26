package projection

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/config"
)

func absentPath(string) (string, error) { return "", errors.New("not found") }
func presentPath(n string) (string, error) {
	return filepath.Join("/usr/bin", n), nil
}

func hasWarnMentioning(findings []string, want string) bool {
	for _, f := range findings {
		if strings.HasPrefix(f, "warn:") && strings.Contains(f, want) {
			return true
		}
	}
	return false
}

func hasAnyWarn(findings []string) bool {
	for _, f := range findings {
		if strings.HasPrefix(f, "warn:") {
			return true
		}
	}
	return false
}

// A provider the user declared but that is nowhere to be found is a degraded
// workflow the user should hear about — as a warning, never a failure.
func TestToolingFindings_DeclaredButAbsentWarns(t *testing.T) {
	got := toolingFindings(config.Tooling{ShellProxy: "rtk", CodeIntel: "graphify"}, t.TempDir(), nil, absentPath)
	if !hasWarnMentioning(got, "rtk") {
		t.Errorf("absent rtk should warn, got %v", got)
	}
	if !hasWarnMentioning(got, "graphify") {
		t.Errorf("absent graphify should warn, got %v", got)
	}
}

// Nothing declared means nothing to probe and nothing to say.
func TestToolingFindings_NoneIsSilent(t *testing.T) {
	got := toolingFindings(config.Tooling{ShellProxy: "none", CodeIntel: "none"}, t.TempDir(), nil, absentPath)
	if len(got) != 0 {
		t.Errorf("undeclared providers should produce no findings, got %v", got)
	}
}

// A provider found on PATH reports ok, not a warning.
func TestToolingFindings_PresentOnPathIsOK(t *testing.T) {
	got := toolingFindings(config.Tooling{ShellProxy: "rtk", CodeIntel: "none"}, t.TempDir(), nil, presentPath)
	if hasAnyWarn(got) {
		t.Errorf("rtk present on PATH should not warn, got %v", got)
	}
	if len(got) != 1 || !strings.Contains(got[0], "binary /usr/bin/rtk") {
		t.Errorf("expected binary detail in finding, got %v", got)
	}
}

// An index directory counts as present even when the binary is not on PATH:
// grounding works off the index, which is the thing that matters.
func TestToolingFindings_IndexDirectoryCountsAsPresent(t *testing.T) {
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, "graphify-out"), 0o755); err != nil {
		t.Fatal(err)
	}
	got := toolingFindings(config.Tooling{ShellProxy: "none", CodeIntel: "graphify"}, repo, nil, absentPath)
	if hasAnyWarn(got) {
		t.Errorf("graphify index present should not warn, got %v", got)
	}
	if len(got) != 1 || !strings.Contains(got[0], "index directory graphify-out") {
		t.Errorf("expected index directory detail in finding, got %v", got)
	}
}

func TestToolingFindings_MultiRepoIndexDirectoryCountsAsPresent(t *testing.T) {
	root := t.TempDir()
	api := filepath.Join(root, "api")
	if err := os.MkdirAll(filepath.Join(api, ".codegraph"), 0o755); err != nil {
		t.Fatal(err)
	}
	got := toolingFindings(
		config.Tooling{ShellProxy: "none", CodeIntel: "graphify"},
		root,
		map[string]string{"api": api},
		absentPath,
	)
	if hasAnyWarn(got) {
		t.Errorf("repo index present should not warn, got %v", got)
	}
	if len(got) != 1 || !strings.Contains(got[0], "index directory api/.codegraph") {
		t.Errorf("expected repo index detail in finding, got %v", got)
	}
}

func TestToolingFindings_AbsentListsCheckedTargets(t *testing.T) {
	repos := map[string]string{"web": t.TempDir(), "api": t.TempDir()}
	got := toolingFindings(config.Tooling{ShellProxy: "rtk", CodeIntel: "graphify"}, t.TempDir(), repos, absentPath)
	if len(got) != 2 {
		t.Fatalf("expected 2 findings, got %v", got)
	}
	if !strings.Contains(got[0], "checked PATH: rtk") {
		t.Errorf("rtk warning missing checked PATH target: %v", got[0])
	}
	if !strings.Contains(got[1], "checked PATH: graphify; dirs: graphify-out, .codegraph, api/graphify-out, api/.codegraph, web/graphify-out, web/.codegraph") {
		t.Errorf("graphify warning missing checked targets: %v", got[1])
	}
}

func TestToolingFindings_OKFBundleCountsAsPresent(t *testing.T) {
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".okf"), 0o755); err != nil {
		t.Fatal(err)
	}
	got := toolingFindings(config.Tooling{ShellProxy: "none", CodeIntel: "okf"}, repo, nil, absentPath)
	if hasAnyWarn(got) {
		t.Errorf("okf bundle present should not warn, got %v", got)
	}
}

// The finding is advisory: a missing provider must never fail a projection.
func TestToolingFindings_NeverBlocksApply(t *testing.T) {
	for _, f := range toolingFindings(config.Tooling{ShellProxy: "rtk", CodeIntel: "okf"}, t.TempDir(), nil, absentPath) {
		if !strings.HasPrefix(f, "warn:") && !strings.HasPrefix(f, "ok:") {
			t.Errorf("finding %q is neither warn: nor ok: — doctor findings are advisory only", f)
		}
	}
}
