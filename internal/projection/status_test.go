package projection

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/config"
	"github.com/Novirmor/homonto/internal/secret"
)

func TestOpenCodeV2PluginReadiness(t *testing.T) {
	disabled, enabled := false, true
	for _, tc := range []struct {
		name string
		cfg  config.Config
		want []string
	}{
		{name: "no plugins"},
		{name: "context only", cfg: config.Config{Integrations: config.Integrations{OpenCode: config.OpenCodeIntegrations{WorkflowContext: &enabled}}}},
		{name: "context replaces default", cfg: config.Config{Packages: map[string]config.Resource{"onto": {Source: "builtin:onto"}}, Integrations: config.Integrations{OpenCode: config.OpenCodeIntegrations{WorkflowContext: &enabled}}}},
		{name: "context with github", cfg: config.Config{Packages: map[string]config.Resource{"github": {Source: "builtin:h"}}, Integrations: config.Integrations{OpenCode: config.OpenCodeIntegrations{WorkflowContext: &enabled}}}, want: []string{"GitHub publication requires a bound local service"}},
		{name: "context retains explicit observer warning", cfg: config.Config{Integrations: config.Integrations{OpenCode: config.OpenCodeIntegrations{WorkflowContext: &enabled}}, Plugins: config.Plugins{OpenCode: map[string]config.Plugin{"observer": {Source: "permission-observer"}}}}, want: []string{"only two correlated explicit 'once' approvals"}},
		{name: "default V2 workflow", cfg: config.Config{Packages: map[string]config.Resource{"onto": {Source: "builtin:onto"}}}},
		{name: "stale bridge opt-out", cfg: config.Config{Packages: map[string]config.Resource{"to": {Source: "builtin:to"}}, Integrations: config.Integrations{OpenCode: config.OpenCodeIntegrations{WorkflowBridge: &disabled}}}},
		{name: "disabled observer", cfg: config.Config{Plugins: config.Plugins{OpenCode: map[string]config.Plugin{"observer": {Source: "permission-observer", Enabled: &disabled}}}}},
		{name: "enabled observer", cfg: config.Config{Plugins: config.Plugins{OpenCode: map[string]config.Plugin{"observer": {Source: "permission-observer"}}}}, want: []string{"only two correlated explicit 'once' approvals"}},
		{name: "deduplicate and sort", cfg: config.Config{Packages: map[string]config.Resource{"h": {Source: "builtin:h"}}, Plugins: config.Plugins{OpenCode: map[string]config.Plugin{"observer": {Source: "permission-observer"}, "external": {Source: "external-plugin"}}}}, want: []string{`compatibility unverified for plugin "external-plugin"`, "only two correlated explicit 'once' approvals", "GitHub publication requires a bound local service"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := &Projector{Cfg: &tc.cfg}
			got := e.IntegrationWarnings()
			if len(got) != len(tc.want) {
				t.Fatalf("warnings = %v, want %v", got, tc.want)
			}
			for i, want := range tc.want {
				if !strings.Contains(got[i], want) {
					t.Errorf("warning %q does not contain %q", got[i], want)
				}
			}
		})
	}
}

func TestOpenCodeV2ReadinessDoesNotClaimSkippedAdapters(t *testing.T) {
	repo, home := t.TempDir(), t.TempDir()
	path := filepath.Join(repo, "homonto.toml")
	if err := os.WriteFile(path, []byte("[plugins.opencode.permission-observer]\nsource = 'permission-observer'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e := buildStatusEngine(t, repo, home)
	for range 2 {
		if _, err := e.Plan(); err != nil {
			t.Fatal(err)
		}
		if len(e.Warnings) != 0 {
			t.Fatalf("plan warnings: %v", e.Warnings)
		}
	}
	if !strings.Contains(strings.Join(e.Doctor(), "\n"), "warn: OpenCode V2 permission suggestions:") {
		t.Fatal("doctor omitted the V2 blocker")
	}
}

func TestGenericMCPConflictStopsPlanning(t *testing.T) {
	root := t.TempDir()
	cfg := writeClaudeConfig(t, root, `harnesses = ["generic"]
[settings.generic]
preset = "crush"
[engines.to]
source = "builtin:to"
scope = "project"
`)
	p, err := Build(t.Context(), cfg, t.TempDir(), "homonto")
	if err != nil {
		t.Fatal(err)
	}
	sets := mustPlan(t, p)
	path := filepath.Join(root, "crush.json")
	for _, doc := range []string{
		`{"mcp":[]}`,
		`{"mcp":{},"mcp":{}}`,
		`{"mcp":{"homonto":{},"homonto":{}}}`,
		`{"mcp":{"homonto":{"command":"user-server"}}}`,
	} {
		if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := p.Plan(); err == nil || !strings.Contains(err.Error(), path) {
			t.Fatalf("plan should refuse %s: %v", doc, err)
		}
	}
	if err := p.Apply(t.Context(), sets); err == nil {
		t.Fatal("applied stale plan over a foreign server")
	}
	if data, err := os.ReadFile(path); err != nil || !strings.Contains(string(data), "user-server") {
		t.Fatalf("lost user configuration: %s (%v)", data, err)
	}
}

func TestGenericUserLayoutMigrationAndDiagnostics(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	var previous []string
	for _, tc := range []struct{ settings, dir, commands string }{
		{``, ".config/homonto/generic", "commands"},
		{`preset = "pi"`, ".pi/agent", "prompts"},
		{`preset = "kilo"`, ".config/kilo", "commands"},
		{`preset = "crush"`, ".config/crush", "commands"},
		{`cli = "homonto-missing-test-host"
user_skills_dir = "example/skills"
user_commands_dir = "example/macros"
user_agents_dir = "example/agents"
mcp_file = "example.json"
hooks_format = "events"
mcp_format = "mcp"`, "example", "macros"},
	} {
		cfg := writeClaudeConfig(t, root, `harnesses = ["generic"]
[settings.generic]
`+tc.settings+`
[engines.to]
source = "builtin:to"
scope = "user"
`)
		p, err := Build(t.Context(), cfg, home, "homonto")
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Apply(t.Context(), mustPlan(t, p)); err != nil {
			t.Fatal(err)
		}
		for _, path := range previous {
			if _, err := os.Lstat(path); !os.IsNotExist(err) {
				t.Fatalf("stale resource at %s: %v", path, err)
			}
		}
		base := filepath.Join(home, tc.dir)
		previous = []string{filepath.Join(base, "skills/to"), filepath.Join(base, tc.commands, "to.md"), filepath.Join(base, "agents/to-reviewer.md")}
		for _, path := range previous {
			if _, err := os.Stat(path); err != nil {
				t.Fatal(err)
			}
		}
		if drift, pending, err := p.Status(); err != nil || len(drift) != 0 || pending != 0 {
			t.Fatalf("not converged: %v, %d, %v", drift, pending, err)
		}
		if tc.dir != "example" {
			continue
		}
		lines := strings.Join(p.Doctor(), "\n")
		for _, text := range []string{"`homonto-missing-test-host` is not on PATH", "best-effort projection", "mcp.homonto configured", "genfile.hooks matches", "skill.to linked at " + previous[0]} {
			if !strings.Contains(lines, text) {
				t.Errorf("missing %q in %s", text, lines)
			}
		}
		if err := os.Remove(previous[0]); err != nil {
			t.Fatal(err)
		}
		hooks := filepath.Join(root, ".agents/hooks.json")
		if data, err := os.ReadFile(hooks); err != nil || !strings.Contains(string(data), `"PreToolUse"`) ||
			strings.Contains(string(data), `"homonto-policy"`) || !strings.Contains(string(data), "example/agents") {
			t.Fatalf("flat event registration: %v: %s", err, data)
		}
		if err := os.WriteFile(hooks, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		lines = strings.Join(p.Doctor(), "\n")
		if !strings.Contains(lines, "skill.to missing") || !strings.Contains(lines, "genfile.hooks missing or changed") {
			t.Fatalf("doctor missed drift: %s", lines)
		}
	}
}

func TestDoctorFlagsMissingSkillContent(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	os.WriteFile(filepath.Join(repo, "homonto.toml"), []byte("[skills.ghost]\nsource=\"builtin:handoff\"\nscope=\"user\"\n"), 0o644)

	e, err := Build(context.Background(), filepath.Join(repo, "homonto.toml"), home, filepath.Join(repo, "content"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Join(e.Doctor(), "\n")
	if !strings.Contains(lines, "ghost") {
		t.Fatalf("doctor should flag missing skill 'ghost':\n%s", lines)
	}
}

// TestDoctorReportsLinkState covers a link to the user's own content (a
// local: subagent): content present but unlinked warns, a correct link is ok.
func TestDoctorReportsLinkState(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	os.WriteFile(filepath.Join(repo, "homonto.toml"), []byte("[subagents.graphify]\nsource=\"local:graphify\"\nscope=\"user\"\n"), 0o644)
	content := filepath.Join(repo, "content")
	src := filepath.Join(content, "subagents", "graphify.md")
	os.MkdirAll(filepath.Dir(src), 0o755)
	os.WriteFile(src, []byte("---\ndescription: test\n---\nbody\n"), 0o644)

	build := func() *Projector {
		e, err := Build(context.Background(), filepath.Join(repo, "homonto.toml"), home, content)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}

	// content present but no symlink yet -> not linked
	lines := strings.Join(build().Doctor(), "\n")
	if !strings.Contains(lines, `subagent "graphify" content present, not linked`) {
		t.Fatalf("doctor should report unlinked subagent:\n%s", lines)
	}

	// correct symlink -> linked
	dst := filepath.Join(home, ".config", "opencode", "agent", "graphify.md")
	os.MkdirAll(filepath.Dir(dst), 0o755)
	if err := os.Symlink(src, dst); err != nil {
		t.Fatal(err)
	}
	lines = strings.Join(build().Doctor(), "\n")
	if !strings.Contains(lines, `ok: subagent "graphify" linked`) {
		t.Fatalf("doctor should report linked subagent:\n%s", lines)
	}
}

// TestDoctorProjectScopeChecksProjectLocation: with scope=project, doctor must
// verify the tool link at the project root, not the home location.
func TestDoctorProjectScopeChecksProjectLocation(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	os.WriteFile(filepath.Join(repo, "homonto.toml"), []byte("[subagents.graphify]\nsource=\"local:graphify\"\nscope=\"project\"\n"), 0o644)
	content := filepath.Join(repo, "content")
	src := filepath.Join(content, "subagents", "graphify.md")
	os.MkdirAll(filepath.Dir(src), 0o755)
	os.WriteFile(src, []byte("---\ndescription: test\n---\nbody\n"), 0o644)
	build := func() *Projector {
		e, err := Build(context.Background(), filepath.Join(repo, "homonto.toml"), home, content)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}

	// No link yet -> reported unlinked at the project location.
	lines := strings.Join(build().Doctor(), "\n")
	if !strings.Contains(lines, `subagent "graphify" content present, not linked for opencode`) {
		t.Fatalf("project-scope doctor should report the project link missing:\n%s", lines)
	}

	// Create the project-location link.
	d := filepath.Join(repo, ".opencode", "agent", "graphify.md")
	os.MkdirAll(filepath.Dir(d), 0o755)
	if err := os.Symlink(src, d); err != nil {
		t.Fatal(err)
	}
	lines = strings.Join(build().Doctor(), "\n")
	if !strings.Contains(lines, `ok: subagent "graphify" linked (opencode)`) {
		t.Fatalf("project-scope doctor should verify the link at the project location:\n%s", lines)
	}
}

// TestDoctorChecksToolConfigLocations: doctor verifies the tool's config
// location exists — absent is a warning naming the path, present is ok.
func TestDoctorChecksToolConfigLocations(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	os.WriteFile(filepath.Join(repo, "homonto.toml"), []byte(""), 0o644)
	build := func() *Projector {
		e, err := Build(context.Background(), filepath.Join(repo, "homonto.toml"), home, filepath.Join(repo, "content"))
		if err != nil {
			t.Fatal(err)
		}
		return e
	}

	// No config dir yet -> a warning naming the location.
	loc := filepath.Join(home, ".config", "opencode")
	lines := strings.Join(build().Doctor(), "\n")
	if !strings.Contains(lines, loc) || !strings.Contains(lines, "not found") {
		t.Fatalf("doctor should warn about the missing opencode config location:\n%s", lines)
	}

	// Present -> ok.
	if err := os.MkdirAll(loc, 0o755); err != nil {
		t.Fatal(err)
	}
	lines = strings.Join(build().Doctor(), "\n")
	if !strings.Contains(lines, "ok: .config/opencode (OpenCode) config location present") {
		t.Fatalf("doctor should report the opencode config location present:\n%s", lines)
	}
}

// buildStatusEngine wires an engine over the given repo/home with a stubbed
// resolver so secret-free config applies without touching `pass`.
func buildStatusEngine(t *testing.T, repo, home string) *Projector {
	t.Helper()
	e, err := Build(context.Background(), filepath.Join(repo, "homonto.toml"), home, filepath.Join(repo, "content"))
	if err != nil {
		t.Fatal(err)
	}
	e.Resolver = &secret.Resolver{Getenv: func(string) string { return "" }, Pass: func(string) (string, error) { return "", nil }}
	return e
}

func TestStatusDetectsDriftAfterOutOfBandChange(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	os.WriteFile(filepath.Join(repo, "homonto.toml"), []byte("[settings.opencode]\nmodel=\"opus\"\n"), 0o644)

	e := buildStatusEngine(t, repo, home)
	sets, _ := e.Plan()
	if err := e.Apply(context.Background(), sets); err != nil {
		t.Fatal(err)
	}

	// no drift right after apply
	if d, pending, _ := buildStatusEngine(t, repo, home).Status(); len(d) != 0 || pending != 0 {
		t.Fatalf("unexpected status after clean apply: drift=%v pending=%d", d, pending)
	}

	// change the managed key ON DISK, out of band
	sj := filepath.Join(home, ".config", "opencode", "opencode.jsonc")
	os.WriteFile(sj, []byte(`{"model":"sonnet"}`), 0o644)

	drift, pending, err := buildStatusEngine(t, repo, home).Status()
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(drift, "\n")
	if len(drift) == 0 || !strings.Contains(joined, "model") || !strings.Contains(joined, "drifted") {
		t.Fatalf("expected drift on model, got %v", drift)
	}
	// The drifted key is reported as drift, not as pending config work.
	if pending != 0 {
		t.Fatalf("a disk-drifted key must not also count as pending, got pending=%d", pending)
	}
}

// TestStatusConfigEditIsPendingNotDrift is the load-bearing negative: a pure
// CONFIG edit (desired changes, disk unchanged) must NOT be reported as disk
// drift — it is a pending config change awaiting apply. The old Plan-based
// Drift mis-reported this as drift; this proves the fix.
func TestStatusConfigEditIsPendingNotDrift(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	os.WriteFile(filepath.Join(repo, "homonto.toml"), []byte("[settings.opencode]\nmodel=\"opus\"\n"), 0o644)

	e := buildStatusEngine(t, repo, home)
	sets, _ := e.Plan()
	if err := e.Apply(context.Background(), sets); err != nil {
		t.Fatal(err)
	}

	// Edit ONLY the config (desired), leaving the on-disk value untouched.
	os.WriteFile(filepath.Join(repo, "homonto.toml"), []byte("[settings.opencode]\nmodel=\"sonnet\"\n"), 0o644)

	drift, pending, err := buildStatusEngine(t, repo, home).Status()
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 0 {
		t.Fatalf("a pure config edit must not be reported as disk drift, got %v", drift)
	}
	if pending != 1 {
		t.Fatalf("a pure config edit must count as one pending change, got pending=%d", pending)
	}
}

// TestStatusReportsMissingManagedKey: a state-recorded key removed from disk out
// of band is reported as missing (and does not count toward pending).
func TestStatusReportsMissingManagedKey(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	os.WriteFile(filepath.Join(repo, "homonto.toml"), []byte("[settings.opencode]\nmodel=\"opus\"\n"), 0o644)

	e := buildStatusEngine(t, repo, home)
	sets, _ := e.Plan()
	if err := e.Apply(context.Background(), sets); err != nil {
		t.Fatal(err)
	}

	// remove the managed key from disk out of band
	sj := filepath.Join(home, ".config", "opencode", "opencode.jsonc")
	os.WriteFile(sj, []byte(`{}`), 0o644)

	drift, pending, err := buildStatusEngine(t, repo, home).Status()
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(drift, "\n")
	if !strings.Contains(joined, "model") || !strings.Contains(joined, "missing") {
		t.Fatalf("deleted managed key must report as missing, got %v", drift)
	}
	if pending != 0 {
		t.Fatalf("a missing (drifted) key must not count as pending, got pending=%d", pending)
	}
}

// TestStatusDriftedKeyExcludedFromPendingWhileOthersCount proves the pending
// exclusion is specific to the drifted key: a key that is BOTH disk-drifted and
// config-edited is reported once as drift and NOT counted in pending, while a
// sibling key that is a pure config edit (disk == Applied) still counts. This
// locks in that pending tallies only OTHER config work, never the drifted key.
func TestStatusDriftedKeyExcludedFromPendingWhileOthersCount(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	os.WriteFile(filepath.Join(repo, "homonto.toml"),
		[]byte("[settings.opencode]\nmodel=\"opus\"\ntheme=\"dark\"\n"), 0o644)

	e := buildStatusEngine(t, repo, home)
	sets, _ := e.Plan()
	if err := e.Apply(context.Background(), sets); err != nil {
		t.Fatal(err)
	}

	// model: change ON DISK to "sonnet" (disk drift) while editing desired to a
	// DIFFERENT "haiku" — so desired != disk != Applied, both disk-drifted AND a
	// config edit. theme: leave disk at "dark" (== Applied) but edit desired to
	// "light" — a pure config edit that must count as pending.
	sj := filepath.Join(home, ".config", "opencode", "opencode.jsonc")
	os.WriteFile(sj, []byte(`{"model":"sonnet","theme":"dark"}`), 0o644)
	os.WriteFile(filepath.Join(repo, "homonto.toml"),
		[]byte("[settings.opencode]\nmodel=\"haiku\"\ntheme=\"light\"\n"), 0o644)

	drift, pending, err := buildStatusEngine(t, repo, home).Status()
	if err != nil {
		t.Fatal(err)
	}
	// model appears exactly once as drift; the pure config edit on theme does not.
	if len(drift) != 1 || !strings.Contains(drift[0], "model") || !strings.Contains(drift[0], "drifted") {
		t.Fatalf("expected exactly one drift entry for model, got %v", drift)
	}
	if strings.Contains(strings.Join(drift, "\n"), "theme") {
		t.Fatalf("a pure config edit on theme must not be reported as drift, got %v", drift)
	}
	// pending counts only the non-drifted config edit (theme); the drifted model
	// key is excluded even though it is also a config change.
	if pending != 1 {
		t.Fatalf("pending must count only the non-drifted config edit, got pending=%d", pending)
	}
}

// TestStatusSkipsErroredAdapterButContinues proves a per-adapter drift-scan
// failure is isolated: a malformed opencode.jsonc makes the adapter's Plan and
// ObserveHashes both fail, so it is skipped with a warning — Status itself
// must not error, and the warning (which the CLI turns into a non-zero exit)
// says the drift scan was skipped rather than silently reporting a clean bill.
func TestStatusSkipsErroredAdapterButContinues(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	os.WriteFile(filepath.Join(repo, "homonto.toml"),
		[]byte("[settings.opencode]\ntheme=\"dark\"\n"), 0o644)

	e := buildStatusEngine(t, repo, home)
	sets, _ := e.Plan()
	if err := e.Apply(context.Background(), sets); err != nil {
		t.Fatal(err)
	}

	// Corrupt opencode.jsonc so the adapter cannot parse it: both its Plan and
	// ObserveHashes fail, exercising the skip-with-warning path.
	oc := filepath.Join(home, ".config", "opencode", "opencode.jsonc")
	os.WriteFile(oc, []byte(`{ not json`), 0o644)

	e2 := buildStatusEngine(t, repo, home)
	_, _, err := e2.Status()
	if err != nil {
		t.Fatal(err)
	}
	// The broken adapter is reported as a warning, not a hard failure.
	if len(e2.Warnings) == 0 || !strings.Contains(strings.Join(e2.Warnings, "\n"), "opencode") {
		t.Fatalf("expected a warning naming the skipped opencode adapter, got %v", e2.Warnings)
	}
}

func TestDoctorReportsBuiltinSkillLinked(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	os.WriteFile(filepath.Join(repo, "homonto.toml"), []byte(ontoTOML), 0o644)

	e := buildEngine(t, home, repo)
	sets, _ := e.Plan()
	if err := e.Apply(context.Background(), sets); err != nil {
		t.Fatalf("apply: %v", err)
	}

	out := e.Doctor()
	joined := strings.Join(out, "\n")
	if !strings.Contains(joined, `skill "onto-open" linked (opencode)`) {
		t.Fatalf("doctor did not report the builtin skill as linked:\n%s", joined)
	}
}

func TestDoctorReportsLinkedCommand(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	os.WriteFile(filepath.Join(repo, "homonto.toml"), []byte(commandTOML), 0o644)

	e := buildEngine(t, home, repo)
	sets, _ := e.Plan()
	if err := e.Apply(context.Background(), sets); err != nil {
		t.Fatalf("apply: %v", err)
	}

	var found bool
	for _, line := range e.Doctor() {
		if strings.Contains(line, "ok: command \"grill\" linked (opencode)") {
			found = true
		}
	}
	if !found {
		t.Fatalf("doctor did not report grill linked; got %v", e.Doctor())
	}
}

const subagentOpenCodeTOML = `
[subagents.onto-reviewer]
source = "builtin:onto-reviewer"
scope = "project"
targets = ["opencode"]

[subagents.onto-reviewer.opencode]
model = "anthropic/claude-opus-4-8"
`

func TestDoctorReportsLinkedSubagent(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	os.WriteFile(filepath.Join(repo, "homonto.toml"), []byte(subagentOpenCodeTOML), 0o644)

	e := buildEngine(t, home, repo)
	sets, _ := e.Plan()
	if err := e.Apply(context.Background(), sets); err != nil {
		t.Fatalf("apply: %v", err)
	}

	joined := strings.Join(e.Doctor(), "\n")
	if !strings.Contains(joined, `ok: subagent "onto-reviewer" linked (opencode)`) {
		t.Fatalf("doctor did not report onto-reviewer linked for opencode; got %s", joined)
	}
}

func TestStatusCleanAfterApply(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	os.WriteFile(filepath.Join(repo, "homonto.toml"), []byte("[settings.opencode]\nmodel=\"opus\"\n"), 0o644)

	e := buildStatusEngine(t, repo, home)
	sets, _ := e.Plan()
	if err := e.Apply(context.Background(), sets); err != nil {
		t.Fatal(err)
	}

	drift, pending, err := buildStatusEngine(t, repo, home).Status()
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 0 || pending != 0 {
		t.Fatalf("clean apply must yield no drift and no pending, got drift=%v pending=%d", drift, pending)
	}
}

// TestDoctorReportsDeclaredRepos verifies the [repos] doctor lines (ADR 0024
// stage 1): a present git worktree reports ok, and a repo deleted after load
// fails the NEXT load closed naming the repo — every CLI run rebuilds the
// engine, so the load error is the contract users hit, not a doctor warning.
func TestDoctorReportsDeclaredRepos(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	svc := filepath.Join(repo, "service-a")
	if err := os.MkdirAll(filepath.Join(svc, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(repo, "homonto.toml")
	if err := os.WriteFile(cfgPath, []byte("[repos]\nservice-a = \"service-a\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	build := func() *Projector {
		e, err := Build(context.Background(), cfgPath, home, filepath.Join(repo, "content"))
		if err != nil {
			t.Fatal(err)
		}
		return e
	}

	if lines := strings.Join(build().Doctor(), "\n"); !strings.Contains(lines, "ok: declared repo service-a") {
		t.Fatalf("doctor should report the declared repo healthy:\n%s", lines)
	}

	if err := os.RemoveAll(svc); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(context.Background(), cfgPath, home, filepath.Join(repo, "content")); err == nil ||
		!strings.Contains(err.Error(), "repos.service-a") {
		t.Fatalf("rebuild after repo deletion should fail closed naming the repo, got %v", err)
	}
}
