package projection

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeClaudeConfig(t *testing.T, repo, body string) string {
	t.Helper()
	cfgPath := filepath.Join(repo, "homonto.toml")
	if err := os.WriteFile(cfgPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return cfgPath
}

func TestClaudeDoctorReportsTheRuntimeServer(t *testing.T) {
	ctx := context.Background()
	home, repo := t.TempDir(), t.TempDir()
	cfgPath := writeClaudeConfig(t, repo, "harnesses = [\"claude\"]\n[engines.to]\nsource = \"builtin:to\"\nscope = \"project\"\n")
	p, err := Build(ctx, cfgPath, home, "homonto")
	if err != nil {
		t.Fatal(err)
	}
	has := func(lines []string, want string) bool {
		for _, l := range lines {
			if strings.Contains(l, want) {
				return true
			}
		}
		return false
	}
	if diag := p.harnessContext().ConfigDiagnostics(); !has(diag, `runtime MCP server "homonto" is not registered`) {
		t.Fatalf("doctor before apply: %v", diag)
	}
	if err := p.Apply(ctx, mustPlan(t, p)); err != nil {
		t.Fatal(err)
	}
	if diag := p.harnessContext().ConfigDiagnostics(); !has(diag, `ok: claude: runtime MCP server "homonto" registered`) {
		t.Fatalf("doctor after apply: %v", diag)
	}
	if w := p.harnessContext().Warnings(); has(w, "experimental") {
		t.Fatalf("Claude Code is no longer experimental (ADR 0097): %v", w)
	}
}

func TestClaudeNoSkepticInheritsReviewerModelAndEffort(t *testing.T) {
	root := t.TempDir()
	cfg := writeClaudeConfig(t, root, "harnesses = [\"claude\"]\n[engines.no]\nsource = \"builtin:no\"\nscope = \"project\"\n[subagents.no-reviewer.claude]\nmodel = \"opus\"\neffort = \"high\"\n")
	p, err := Build(context.Background(), cfg, t.TempDir(), "homonto")
	if err != nil {
		t.Fatal(err)
	}
	got := mustSubagentRenderContext(t, p)["claude"].Overrides["no-skeptic"]
	if got.Model != "opus" || got.Effort != "high" {
		t.Fatalf("no-skeptic = %+v", got)
	}
}
