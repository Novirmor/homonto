package projection

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	embedded "github.com/Novirmor/homonto/catalog"
	"github.com/Novirmor/homonto/internal/agentfm"
	"github.com/Novirmor/homonto/test/ocpolicy"
)

func expertModels(names ...string) string {
	var b strings.Builder
	for _, name := range names {
		fmt.Fprintf(&b, "\n[subagents.%s.opencode]\nmodel='provider/model'\n", name)
	}
	return b.String()
}

func expertWrite(t *testing.T, root, name, text string) {
	t.Helper()
	p := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func expertRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func expertApply(t *testing.T, home, root, doc string) *Projector {
	t.Helper()
	expertWrite(t, root, "homonto.toml", doc)
	e, err := Build(context.Background(), filepath.Join(root, "homonto.toml"), home, "homonto")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Apply(context.Background(), mustPlan(t, e)); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestExpertOnlyApplyNonGitAndRepairInventory(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	doc := "[experts.architecture]\nsource='builtin:architecture'\nscope='project'\n" + expertModels("homonto", "expert-architecture", "expert-architecture-reviewer")
	e := expertApply(t, home, root, doc)
	for _, p := range []string{".git", "docs/changes", "docs/tasks"} {
		if _, err := os.Stat(filepath.Join(root, p)); !os.IsNotExist(err) {
			t.Fatalf("expert created lifecycle surface %s: %v", p, err)
		}
	}
	coordinator := expertRead(t, filepath.Join(e.SubagentDir(), "homonto.opencode.md"))
	spawn := ocpolicy.Parse(t, []byte(coordinator))["subagent"]
	if spawn.Match("expert-architecture") != "allow" || spawn.Match("onto-implementer") != "deny" {
		t.Fatalf("coordinator dispatch not limited to installed roles:\n%s", coordinator)
	}
	if !strings.Contains(coordinator, `"skill": "expert-architecture"`) {
		t.Fatal("missing runtime inventory")
	}
	ref := filepath.Join(e.SubagentDir(), "homonto.opencode.md")
	if e.CatalogNeedsMaterialize() {
		t.Fatal("unchanged expert apply is not idempotent")
	}
	if err := os.Remove(ref); err != nil {
		t.Fatal(err)
	}
	if !e.CatalogNeedsMaterialize() {
		t.Fatal("deleted inventory not detected")
	}
	if err := e.Apply(context.Background(), mustPlan(t, e)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(expertRead(t, ref), "expert-architecture") {
		t.Fatal("inventory not repaired")
	}
}

func TestExpertDispatchFollowsHarnessWithoutWorkflowRuntime(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	doc := `harnesses = ["claude","antigravity"]
[experts.database]
source = "builtin:database"
scope = "project"
[experts.review]
source = "external:team/checker"
description = "Native reviewer"
scope = "project"
targets = ["opencode"]
` + expertModels("homonto")
	e := expertApply(t, home, root, doc)
	var settings struct {
		Agent string
		Hooks map[string]json.RawMessage
	}
	if err := json.Unmarshal([]byte(expertRead(t, filepath.Join(root, ".claude/settings.json"))), &settings); err != nil {
		t.Fatal(err)
	}
	if settings.Agent != "homonto" || len(settings.Hooks) != 1 || settings.Hooks["PreToolUse"] == nil {
		t.Fatalf("want coordinator and policy hook only, got %+v", settings)
	}
	if _, err := os.Stat(filepath.Join(root, ".mcp.json")); !os.IsNotExist(err) || e.Cfg.WorkflowContextEnabled() {
		t.Fatal("expert-only workspace activated a workflow runtime")
	}
	claude := expertRead(t, filepath.Join(root, ".claude/agents/homonto.md"))
	policy, ok, err := agentfm.ClaudePolicyOf([]byte(claude))
	if err != nil || !ok || policy.Spawn == nil || len(*policy.Spawn) != 2 || strings.Contains(claude, "team/checker") {
		t.Fatalf("unexpected Claude dispatch: %+v, %v", policy.Spawn, err)
	}
	oc := expertRead(t, filepath.Join(root, ".opencode/agent/homonto.md"))
	spawn := ocpolicy.Parse(t, []byte(oc))["subagent"]
	if strings.Contains(oc, "expert-database") || spawn.Match("team/checker") != "allow" || spawn.Match("expert-database") != "deny" {
		t.Fatal("OpenCode inventory or dispatch crossed harness boundaries")
	}
	plugin := filepath.Join(root, ".agents/plugins/homonto")
	if _, err := os.Stat(filepath.Join(plugin, "mcp_config.json")); !os.IsNotExist(err) {
		t.Fatalf("expert-only Antigravity must not install MCP: %v", err)
	}
	hooks := expertRead(t, filepath.Join(plugin, "hooks.json"))
	if !strings.Contains(hooks, "PreToolUse") || strings.Contains(hooks, "SessionStart") {
		t.Fatalf("unexpected expert-only hooks: %s", hooks)
	}
	agent := expertRead(t, filepath.Join(plugin, "agents/homonto.md"))
	agy, found, err := agentfm.AntigravityPolicyOf([]byte(agent))
	if err != nil || !found || agy.Spawn == nil || len(*agy.Spawn) != 2 || !strings.Contains(agent, `"skill": "expert-database"`) || strings.Contains(agent, "team/checker") {
		t.Fatalf("unexpected Antigravity expert inventory: %+v, %v", agy.Spawn, err)
	}
}

func TestLocalExpertCompositionUpdateAndRemoval(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	expertWrite(t, root, "custom/framework.toml", `name='company'
kind='expert'
version='0.1.0'
description='Company design conventions'
[expert]
skill='company-design'
analyst='company-advisor'
reviewer='company-reviewer'
[skills]
company-design='skills/design'
[subagents]
company-advisor='agents/advisor.md'
company-reviewer='agents/reviewer.md'
`)
	expertWrite(t, root, "custom/skills/design/SKILL.md", "---\nname: company-design\ndescription: Company conventions\n---\nOriginal guidance\n")
	worker := "---\ndescription: Company expert\nhomonto:\n  read_only: true\n  bash: false\n  dialogs: false\n  spawn: []\n---\nUse company-design; return advice to the parent.\n"
	for _, name := range []string{"advisor", "reviewer"} {
		expertWrite(t, root, "custom/agents/"+name+".md", worker)
	}
	base := "harnesses=['opencode','claude']\n[engines.no]\nsource='builtin:no'\nscope='project'\n" + expertModels("no-implementer", "no-reviewer", "homonto")
	doc := base + "\n[experts.company]\nsource='local:./custom'\nscope='project'\n" + expertModels("company-advisor", "company-reviewer")
	e := expertApply(t, home, root, doc)
	advisor := expertRead(t, filepath.Join(e.SubagentDir(), "company-advisor.opencode.md"))
	if !strings.Contains(expertRead(t, filepath.Join(root, ".claude/agents/company-advisor.md")), `name: "company-advisor"`) {
		t.Fatal("local Claude advisor is missing its manifest name")
	}
	perms := ocpolicy.Parse(t, []byte(advisor))
	for _, want := range []string{"edit", "shell", "subagent", "homonto_github_publish", "external_directory"} {
		if perms[want].Exact("*") != "deny" {
			t.Fatalf("BYO worker lacks %q:\n%s", want, advisor)
		}
	}
	coordinator := expertRead(t, filepath.Join(e.SubagentDir(), "homonto.opencode.md"))
	spawn := ocpolicy.Parse(t, []byte(coordinator))["subagent"]
	for _, name := range []string{"company-advisor", "company-reviewer", "no-implementer", "no-reviewer", "no-skeptic"} {
		if spawn.Match(name) != "allow" {
			t.Fatalf("missing installed worker %s", name)
		}
	}
	expertWrite(t, root, "custom/skills/design/SKILL.md", "---\nname: company-design\ndescription: Updated conventions\n---\nUpdated guidance\n")
	e = expertApply(t, home, root, doc)
	if !strings.Contains(expertRead(t, filepath.Join(e.CatalogDir(), "company-design", "SKILL.md")), "Updated guidance") {
		t.Fatal("local expert content stayed stale")
	}
	expertApply(t, home, root, strings.ReplaceAll(base, expertModels("homonto"), ""))
	for _, p := range []string{".opencode/agent/company-advisor.md", ".homonto/catalog/skills/company-design", ".homonto/catalog/subagents/homonto.opencode.md"} {
		if _, err := os.Lstat(filepath.Join(root, p)); !os.IsNotExist(err) {
			t.Fatalf("removed expert resource survives %s: %v", p, err)
		}
	}
	if !strings.Contains(expertRead(t, filepath.Join(root, "custom/skills/design/SKILL.md")), "Updated guidance") {
		t.Fatal("BYO source modified")
	}
}

func TestExternalExpertReferencePreservesNativeFiles(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	native := "---\ndescription: Native advisor\nmode: subagent\n---\nUser-owned content\n"
	expertWrite(t, root, ".opencode/agent/team/advisor.md", native)
	base := toFrameworkTOML
	e := expertApply(t, home, root, base+"\n[experts.own]\nsource='external:team/advisor'\nscope='project'\ndescription='Own expert'\n")
	if ocpolicy.Parse(t, []byte(expertRead(t, filepath.Join(e.SubagentDir(), "homonto.opencode.md"))))["subagent"].Match("team/advisor") != "allow" {
		t.Fatal("external reference not dispatchable")
	}
	for _, keys := range e.State.Managed {
		for key := range keys {
			if strings.Contains(key, "team/advisor") {
				t.Fatalf("native agent adopted into state: %s", key)
			}
		}
	}
	e = expertApply(t, home, root, base)
	if got := expertRead(t, filepath.Join(root, ".opencode/agent/team/advisor.md")); got != native {
		t.Fatal("native file modified")
	}
	if ocpolicy.Parse(t, []byte(expertRead(t, filepath.Join(e.SubagentDir(), "homonto.opencode.md"))))["subagent"].Match("team/advisor") != "deny" {
		t.Fatal("removed native reference remains dispatchable")
	}
}

func TestAllBuiltinExpertsInstallTogether(t *testing.T) {
	var doc strings.Builder
	doc.WriteString("harnesses=['opencode','claude']\n")
	doc.WriteString(expertModels("homonto"))
	for _, domain := range []string{"architecture", "ui-ux", "database", "security"} {
		fmt.Fprintf(&doc, "\n[experts.%s]\nsource='builtin:%s'\nscope='project'\n", domain, domain)
		doc.WriteString(expertModels("expert-"+domain, "expert-"+domain+"-reviewer"))
	}
	e := expertApply(t, t.TempDir(), t.TempDir(), doc.String())
	for _, domain := range []string{"architecture", "ui-ux", "database", "security"} {
		for _, suffix := range []string{"", "-reviewer"} {
			worker := expertRead(t, filepath.Join(e.SubagentDir(), "expert-"+domain+suffix+".opencode.md"))
			perms := ocpolicy.Parse(t, []byte(worker))
			for _, rule := range []string{"edit", "shell", "subagent", "question", "homonto_github_publish"} {
				if perms[rule].Exact("*") != "deny" {
					t.Fatalf("%s lacks %s", domain+suffix, rule)
				}
			}
			claude := expertRead(t, filepath.Join(e.SubagentDir(), "expert-"+domain+suffix+".claude.md"))
			policy, ok, err := agentfm.ClaudePolicyOf([]byte(claude))
			if err != nil || !ok || !policy.Scoped {
				t.Fatalf("Claude expert not scoped: %s, %v", claude, err)
			}
		}
	}
	if e.CatalogNeedsMaterialize() {
		t.Fatal("combined expert install is not idempotent")
	}
}

func TestExpertMetadataOnlyRefresh(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	doc := "[experts.own]\nsource='external:team/advisor'\nscope='project'\ndescription='Original expertise'\n" + expertModels("homonto")
	e := expertApply(t, home, root, doc)
	old := e.State.RenderFingerprintRecorded()
	doc = strings.ReplaceAll(doc, "Original expertise", "Updated expertise")
	expertWrite(t, root, "homonto.toml", doc)
	e, err := Build(context.Background(), filepath.Join(root, "homonto.toml"), home, "homonto")
	if err != nil {
		t.Fatal(err)
	}
	if !e.CatalogNeedsMaterialize() {
		t.Fatal("metadata-only edit was missed")
	}
	if err := e.Apply(context.Background(), mustPlan(t, e)); err != nil {
		t.Fatal(err)
	}
	if e.State.RenderFingerprintRecorded() == old {
		t.Fatal("metadata absent from fingerprint")
	}
	text := expertRead(t, filepath.Join(e.SubagentDir(), "homonto.opencode.md"))
	if !strings.Contains(text, "Updated expertise") || strings.Contains(text, "Original expertise") {
		t.Fatal("stale coordinator inventory")
	}
}

func TestPinnedRemoteExpert(t *testing.T) {
	// Repackage the real architecture expert as a remote-only package. This
	// exercises the same advisory contract through digest verification and reload.
	var archive bytes.Buffer
	zw := gzip.NewWriter(&archive)
	tw := tar.NewWriter(zw)
	for _, name := range []string{"framework.toml", "skills/expert-architecture/SKILL.md", "skills/expert-architecture/references/design.md", "subagents/expert-architecture.md", "subagents/expert-architecture-reviewer.md", "commands/architecture.md"} {
		data, err := fs.ReadFile(embedded.FS, "experts/architecture/"+name)
		if err != nil {
			t.Fatal(err)
		}
		body := strings.ReplaceAll(strings.ReplaceAll(string(data), "experts/architecture/", ""), "architecture", "remote-design")
		name = strings.ReplaceAll(name, "architecture", "remote-design")
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(t.TempDir(), "expert.tar.gz")
	if err := os.WriteFile(fixture, archive.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	validPin := pinFor(t, fixture).String()
	for _, tc := range []struct {
		name, pin    string
		missingModel bool
	}{
		{"valid", validPin, false},
		{"wrong digest", "sha256:" + strings.Repeat("0", 64), false},
		{"missing reviewer route", validPin, true},
		{"unknown tune-only agent", validPin, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home, root := t.TempDir(), t.TempDir()
			doc := fmt.Sprintf("[experts.remote-design]\nsource='remote:file://%s'\ndigest='%s'\nscope='project'\n", fixture, tc.pin) + expertModels("homonto", "expert-remote-design")
			if !tc.missingModel {
				doc += expertModels("expert-remote-design-reviewer")
			}
			if tc.name == "unknown tune-only agent" {
				doc += expertModels("uninstalled-advisor")
			}
			expertWrite(t, root, "homonto.toml", doc)
			e, err := Build(context.Background(), filepath.Join(root, "homonto.toml"), home, "homonto")
			if tc.name != "valid" {
				if err == nil {
					t.Fatal("invalid remote expert built successfully")
				}
				if _, statErr := os.Stat(filepath.Join(root, ".opencode", "agent", "homonto.md")); !os.IsNotExist(statErr) {
					t.Fatal("invalid expert projected files")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			skills, err := e.Cfg.ExpandedSkillEntriesForTool("opencode")
			if err != nil {
				t.Fatal(err)
			}
			for _, skill := range skills {
				for _, origin := range skill.Origins {
					if !strings.HasPrefix(origin.Source, "builtin:") {
						t.Fatalf("resource provenance exposes the remote locator: %+v", origin)
					}
				}
			}
			if err := e.Apply(context.Background(), mustPlan(t, e)); err != nil {
				t.Fatal(err)
			}
			if ocpolicy.Parse(t, []byte(expertRead(t, filepath.Join(e.SubagentDir(), "homonto.opencode.md"))))["subagent"].Match("expert-remote-design") != "allow" {
				t.Fatal("remote expert not dispatchable")
			}
			if e.CatalogNeedsMaterialize() {
				t.Fatal("remote expert is not idempotent")
			}
		})
	}
}
