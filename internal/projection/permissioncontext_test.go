package projection

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/agentfm"
	"github.com/Novirmor/homonto/test/ocpolicy"
	"gopkg.in/yaml.v3"
)

func mustSubagentRenderContext(t *testing.T, e *Projector) map[string]agentfm.RenderContext {
	t.Helper()
	ctx, err := e.subagentRenderContextFor(nil)
	if err != nil {
		t.Fatal(err)
	}
	return ctx
}

func projectedPermissions(t *testing.T, path string) map[string]ocpolicy.Rules {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return ocpolicy.Parse(t, data)
}

func permissionAction(rules ocpolicy.Rules, request string) string {
	return rules.Match(filepath.ToSlash(request))
}

func TestRenamedFrameworkProtectsNativeRecordsAndGrantsOnlyInstalledSkills(t *testing.T) {
	root, realHome, base := t.TempDir(), t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "record-store"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("record-store", filepath.Join(root, "docs")); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(base, "home-alias")
	if err := os.Symlink(realHome, home); err != nil {
		t.Fatal(err)
	}
	content, canonicalContent := filepath.Join(base, "content"), t.TempDir()
	if err := os.Symlink(canonicalContent, content); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(canonicalContent, "skills", "chosen", "references"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(canonicalContent, "skills", "chosen", "SKILL.md"), []byte("---\nname: chosen\ndescription: test\n---\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := strings.Replace(ontoFrameworkTOML, "[engines.onto]", "[engines.delivery]", 1)
	doc = strings.Replace(doc, `scope = "project"`, `scope = "user"`, 1)
	doc += "\n[skills.chosen]\nsource = 'builtin:handoff'\nscope = 'user'\n"
	if err := os.WriteFile(filepath.Join(root, "homonto.toml"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	var fingerprint string
	for round := 0; round < 2; round++ {
		e, err := Build(context.Background(), filepath.Join(root, "homonto.toml"), home, content)
		if err != nil {
			t.Fatal(err)
		}
		current := renderFingerprint(mustSubagentRenderContext(t, e))
		if round > 0 && fingerprint != current {
			t.Fatal("installed symlinks changed permission fingerprint")
		}
		fingerprint = current
		if err := e.Apply(context.Background(), mustPlan(t, e)); err != nil {
			t.Fatal(err)
		}
		for _, agent := range []string{"homonto", "onto-implementer", "onto-reviewer"} {
			permissions := projectedPermissions(t, filepath.Join(home, ".config", "opencode", "agent", agent+".md"))
			record := filepath.Join(root, "docs", "changes", "task", "tasks.md")
			if agent == "onto-reviewer" {
				if permissionAction(permissions["edit"], record) != "deny" || permissionAction(permissions["shell"], "go test") != "deny" {
					t.Fatal("read-only worker lost native tool denies")
				}
				continue
			}
			if agent == "onto-implementer" {
				if permissionAction(permissions["edit"], record) != "deny" || permissionAction(permissions["edit"], filepath.Join(root, "src", "app.go")) != "" {
					t.Fatal("native edits did not separate source and workflow records")
				}
				if permissionAction(permissions["edit"], filepath.Join(root, "record-store", "changes", "task", "tasks.md")) != "deny" {
					t.Fatal("native edits can reach records through their canonical path")
				}
				// V2 internal paths are location-relative, including non-Git
				// workspaces and both lexical/canonical record directory names.
				for _, file := range []string{record, filepath.Join(root, "record-store", "changes", "task", "tasks.md")} {
					request, err := filepath.Rel(root, file)
					if err != nil {
						t.Fatal(err)
					}
					if permissionAction(permissions["edit"], request) != "deny" {
						t.Errorf("native relative request %q allowed from %s", request, root)
					}
				}
			} else if permissionAction(permissions["edit"], record) == "deny" {
				t.Fatal("coordinator lost record editing")
			}
			for _, path := range []string{
				filepath.Join(home, ".config", "opencode", "skills", "onto", "references", "state-yaml.md"),
				filepath.Join(realHome, ".config", "opencode", "skills", "onto", "references", "state-yaml.md"),
				filepath.Join(e.CatalogRoot, "onto", "references", "state-yaml.md"),
				filepath.Join(e.CatalogRoot, "handoff", "SKILL.md"),
			} {
				if permissionAction(permissions["external_directory"], path) != "allow" {
					t.Errorf("%s cannot read installed skill %s", agent, path)
				}
			}
			for _, path := range []string{filepath.Join(home, ".ssh", "id_ed25519"), filepath.Join(realHome, ".config", "opencode", "skills", "unselected", "SKILL.md"), filepath.Join(canonicalContent, "skills", "other", "SKILL.md"), filepath.Join(root, "private", "secret")} {
				if permissionAction(permissions["external_directory"], path) != "deny" {
					t.Errorf("%s granted undeclared path %s", agent, path)
				}
			}
		}
	}
}

func TestApplyAliasAndBudgetChangesRerenderHostIdentity(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	for i, alias := range []string{"audit", "audit", "inspection"} {
		doc := fmt.Sprintf("[subagents.%s]\nsource = 'builtin:onto-reviewer'\n[subagents.%s.opencode]\nmodel = 'provider/model'\nvariant = '1'\nsteps = %d\n", alias, alias, 23+i)
		if err := os.WriteFile(filepath.Join(root, "homonto.toml"), []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
		e := buildEngine(t, home, root)
		if err := e.Apply(context.Background(), mustPlan(t, e)); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(root, ".opencode", "agent", alias+".md")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var header map[string]any
		if err := yaml.Unmarshal([]byte(strings.SplitN(string(data), "---\n", 3)[1]), &header); err != nil {
			t.Fatal(err)
		}
		if header["name"] != alias || header["model"] != "provider/model#1" || header["variant"] != nil || header["steps"] != 23+i {
			t.Fatalf("host shape = %#v", header)
		}
		if _, err := os.Lstat(filepath.Join(root, ".opencode", "agent", "onto-reviewer.md")); !os.IsNotExist(err) {
			t.Fatalf("catalog source was also installed: %v", err)
		}
		if alias != "audit" {
			if _, err := os.Lstat(filepath.Join(root, ".opencode", "agent", "audit.md")); !os.IsNotExist(err) {
				t.Fatalf("old alias remained installed: %v", err)
			}
		}
	}
}

func TestDirectBuiltinWorkerProtectsRecordsWithoutGrantingExternalAccess(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	doc := "[subagents.worker]\nsource = 'builtin:onto-implementer'\n[subagents.worker.opencode]\nmodel = 'provider/model'\n"
	if err := os.WriteFile(filepath.Join(root, "homonto.toml"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	e := buildEngine(t, home, root)
	if err := e.Apply(context.Background(), mustPlan(t, e)); err != nil {
		t.Fatal(err)
	}
	permissions := projectedPermissions(t, filepath.Join(root, ".opencode", "agent", "worker.md"))
	if permissionAction(permissions["edit"], filepath.Join(root, "docs", "changes", "task", "tasks.md")) != "deny" {
		t.Fatal("direct worker alias can edit coordinator records")
	}
	if permissionAction(permissions["shell"], "npm run verify:pr") != "allow" {
		t.Fatal("record edit protection removed trusted routine scripts")
	}
	if _, exists := permissions["external_directory"]; exists {
		t.Fatal("direct worker gained framework external grants")
	}
}

func TestRecordEditDeniesUseResolvedRootAndProjectionHost(t *testing.T) {
	for _, placement := range []string{"nested-config", "user-scope", "non-git-control", "repo-projected"} {
		t.Run(placement, func(t *testing.T) {
			parent, home := t.TempDir(), t.TempDir()
			control, source := filepath.Join(parent, "control"), filepath.Join(parent, "source")
			for _, dir := range []string{control, source} {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			gitRoot := parent
			if placement == "non-git-control" || placement == "repo-projected" {
				gitRoot = source
			} else {
				source = parent
			}
			if out, err := exec.Command("git", "init", "--quiet", gitRoot).CombinedOutput(); err != nil {
				t.Fatalf("git init: %v: %s", err, out)
			}
			doc := fmt.Sprintf("schema_version = 2\n[workflow]\nroot = ' docs '\ngit = 'existing'\n[repos]\napp = %q\n", source)
			projection, agent := control, "onto-implementer"
			if placement == "repo-projected" {
				doc += "[subagents.worker]\nsource = 'builtin:onto-implementer'\nscope = 'project'\nrepo = 'app'\n[subagents.worker.opencode]\nmodel = 'provider/model'\n"
				projection, agent = source, "worker"
			} else {
				framework := ontoFrameworkTOML
				if placement == "user-scope" {
					framework = strings.Replace(framework, `scope = "project"`, `scope = "user"`, 1)
				}
				doc += framework
			}
			if err := os.WriteFile(filepath.Join(control, "homonto.toml"), []byte(doc), 0o644); err != nil {
				t.Fatal(err)
			}
			e := buildEngine(t, home, control)
			records := filepath.Join(control, "docs")
			if e.Cfg.Workflow.Root != " docs " || e.WorkspaceLayout.WorkflowRoot != records {
				t.Fatalf("fixture must distinguish raw and resolved root: %q -> %q", e.Cfg.Workflow.Root, e.WorkspaceLayout.WorkflowRoot)
			}
			if err := e.Apply(context.Background(), mustPlan(t, e)); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(projection, ".opencode", "agent", agent+".md")
			if placement == "user-scope" {
				path = filepath.Join(home, ".config", "opencode", "agent", agent+".md")
			}
			permissions := projectedPermissions(t, path)
			request := func(file string) string {
				t.Helper()
				rel, err := filepath.Rel(projection, file)
				if err != nil {
					t.Fatal(err)
				}
				if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
					return file // V2 external edits use canonical absolute paths.
				}
				return rel
			}
			// Model the host's inherited rules followed by the agent's rules.
			// Source command cwd never changes V2's location-relative base.
			for _, defaultAction := range []string{"allow", "ask", "deny"} {
				inherited := ocpolicy.Rules{
					{Resource: "*", Effect: defaultAction},
					{Resource: "*src/ask/*", Effect: "ask"},
					{Resource: "*src/deny/*", Effect: "deny"},
				}
				rules := append(inherited, permissions["edit"]...)
				for _, tc := range []struct{ file, want string }{
					{filepath.Join(records, "changes", "task", "tasks.md"), "deny"},
					{filepath.Join(source, "docs", "api.md"), defaultAction},
					{filepath.Join(source, "src", "app.go"), defaultAction},
					// A nested launch must not inherit the old Git-relative
					// "control/docs" deny for this unrelated internal directory.
					{filepath.Join(projection, "control", "docs", "api.md"), defaultAction},
					{filepath.Join(source, "src", "ask", "app.go"), "ask"},
					{filepath.Join(source, "src", "deny", "secret.go"), "deny"},
				} {
					if got := permissionAction(rules, request(tc.file)); got != tc.want {
						t.Errorf("location=%s inherited=%s edit(%q) = %s, want %s", projection, defaultAction, request(tc.file), got, tc.want)
					}
				}
			}
			if permissionAction(permissions["edit"], filepath.Join(records, "tasks", "task", "notes.md")) != "deny" {
				t.Fatal("absolute resolved records path lost protection")
			}
			if placement != "repo-projected" {
				if permissionAction(permissions["external_directory"], filepath.Join(records, "tasks", "task", "notes.md")) != "deny" {
					t.Fatal("external resolved records path lost protection")
				}
				coordinator := projectedPermissions(t, strings.Replace(path, agent+".md", "homonto.md", 1))
				if permissionAction(coordinator["external_directory"], filepath.Join(records, "tasks", "task", "notes.md")) != "allow" {
					t.Fatal("coordinator lost resolved records access")
				}
				if _, exists := coordinator["edit"]; exists {
					t.Fatal("coordinator edit permissions must remain inherited")
				}
			}
		})
	}
}

func TestNativeFrameworkNameMismatchDoesNotPublish(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	fw := filepath.Join(root, "framework")
	if err := os.MkdirAll(filepath.Join(fw, "skills", "custom"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(fw, "framework.toml"), "name = 'custom'\nversion = '1.0.0'\n[skills]\ncustom = 'skills/custom'\n[subagents]\nnav = 'native.md'\n")
	write(filepath.Join(fw, "skills", "custom", "SKILL.md"), "original skill\n")
	write(filepath.Join(fw, "native.md"), "---\nname: nav\npermission:\n  edit: deny\n---\noriginal prompt\n")
	write(filepath.Join(root, "homonto.toml"), fmt.Sprintf("[engines.custom]\nsource = %q\nscope = 'project'\n[subagents.nav.opencode]\nmodel = 'provider/model'\n", "local:"+fw))
	e := buildEngine(t, home, root)
	if err := e.Apply(context.Background(), mustPlan(t, e)); err != nil {
		t.Fatal(err)
	}
	installed := filepath.Join(root, ".opencode", "agent", "nav.md")
	before, err := os.ReadFile(installed)
	if err != nil {
		t.Fatal(err)
	}
	bad := "---\r\nname: wrong-host-name\r\npermission:\r\n  edit: deny\r\n---\nauthor's edited prompt\n"
	write(filepath.Join(fw, "native.md"), bad)
	write(filepath.Join(fw, "skills", "custom", "SKILL.md"), "unpublished skill edit\n")
	e = buildEngine(t, home, root)
	if err := e.Apply(context.Background(), nil); err == nil || !strings.Contains(err.Error(), "frontmatter name") || !strings.Contains(err.Error(), "nav") {
		t.Fatalf("native name mismatch = %v", err)
	}
	if got, err := os.ReadFile(installed); err != nil || string(got) != string(before) {
		t.Fatalf("failed validation changed installed agent: %q, %v", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(e.CatalogRoot, "custom", "SKILL.md")); err != nil || string(got) != "original skill\n" {
		t.Fatalf("failed validation published skill: %q, %v", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(fw, "native.md")); err != nil || string(got) != bad {
		t.Fatalf("failed validation mutated author source: %q, %v", got, err)
	}
}

func TestGenericContextCarriesOverridesAndDirectoryScope(t *testing.T) {
	root := t.TempDir()
	cfg := writeClaudeConfig(t, root, "harnesses = [\"generic\"]\n[engines.to]\nsource = \"builtin:to\"\nscope = \"project\"\n[subagents.to-implementer.generic]\nmodel = \"x\"\nbash_allow_add = [\"make lint\"]\n")
	p, err := Build(context.Background(), cfg, t.TempDir(), "homonto")
	if err != nil {
		t.Fatal(err)
	}
	ctx := mustSubagentRenderContext(t, p)["generic"]
	if got := ctx.Overrides["to-implementer"]; got.Model != "x" || !slices.Contains(got.BashAllowAdd, "make lint") {
		t.Errorf("override = %+v", got)
	}
	if _, scoped := ctx.ExternalDirectoriesByAgent["to-implementer"]; !scoped {
		t.Error("implementer has no directory scope")
	}
	if !slices.Contains(ctx.ExternalDirectoryDeniesByAgent["to-implementer"], filepath.Join(root, "docs")) {
		t.Errorf("workflow records not protected: %v", ctx.ExternalDirectoryDeniesByAgent["to-implementer"])
	}
}

func TestGenericPresetRelocationFollowsInstalledSkills(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	var previous []string
	for _, tc := range []struct{ preset, commands, skills, mcp string }{
		{"kilo", ".kilo/commands", ".kilo/skills", ".kilo/mcp.json"},
		{"crush", ".crush/commands", ".crush/skills", "crush.json"},
		{"pi", ".pi/prompts", ".pi/skills", ".pi/mcp.json"},
		{"pi", ".pi/prompts", "custom/skills", ".pi/mcp.json"},
	} {
		settings := fmt.Sprintf("[settings.generic]\npreset = %q\n", tc.preset)
		if tc.skills == "custom/skills" {
			settings += `skills_dir = "custom/skills"` + "\n"
		}
		cfg := writeClaudeConfig(t, root, `harnesses = ["generic"]
`+settings+`
[engines.to]
source = "builtin:to"
scope = "project"
`)
		p, err := Build(t.Context(), cfg, home, "homonto")
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Apply(t.Context(), mustPlan(t, p)); err != nil {
			t.Fatal(err)
		}
		dir := "." + tc.preset
		current := []string{
			tc.skills + "/to", tc.commands + "/to.md", dir + "/agents/homonto.md",
			tc.mcp, dir + "/hooks.json", dir + "/AGENTS.md",
		}
		for _, path := range current {
			if _, err := os.Stat(filepath.Join(root, path)); err != nil {
				t.Fatal(err)
			}
		}
		for _, path := range previous {
			if !slices.Contains(current, path) {
				if _, err := os.Lstat(filepath.Join(root, path)); !os.IsNotExist(err) {
					t.Errorf("stale %s after moving to %s: %v", path, tc.preset, err)
				}
			}
		}
		data, err := os.ReadFile(filepath.Join(root, dir, "agents", "to-reviewer.md"))
		if err != nil {
			t.Fatal(err)
		}
		policy, ok, err := agentfm.GenericPolicyOf(data)
		if err != nil || !ok || !slices.Contains(policy.External, filepath.Join(root, tc.skills, "to")) ||
			slices.Contains(policy.External, filepath.Join(root, ".agents", "skills", "to")) {
			t.Fatalf("%s: wrong skill scope: %v (%v)", tc.preset, policy.External, err)
		}
		previous = current
	}
}

func TestGenericCopyFirstApplyAndLayoutChange(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	for _, agents := range []string{"custom/workers", ".pi/agents"} {
		cfg := writeClaudeConfig(t, root, fmt.Sprintf(`harnesses = ["generic"]
[settings.generic]
agents_dir = %q
[subagents.to-reviewer]
source = "builtin:to-reviewer"
mode = "copy"
`, agents))
		p, err := Build(t.Context(), cfg, home, "homonto")
		if err != nil {
			t.Fatal(err)
		}
		sets, err := p.Plan()
		if err != nil || len(p.Warnings) != 0 {
			t.Fatalf("plan failed: %v, %v", err, p.Warnings)
		}
		if err := p.Apply(t.Context(), sets); err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(root, agents, "to-reviewer.md")
		data, err := os.ReadFile(dst)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok, err := agentfm.GenericPolicyOf(data); err != nil || !ok {
			t.Fatalf("missing rendered policy: %v", err)
		}
		if entry, ok := p.State.Get("generic", "subagentcopy.to-reviewer"); !ok || entry.Desired != dst {
			t.Fatalf("copy not tracked at %s: %+v", dst, entry)
		}
	}
	if _, err := os.Lstat(filepath.Join(root, "custom/workers/to-reviewer.md")); !os.IsNotExist(err) {
		t.Fatalf("previous copy was not pruned: %v", err)
	}
}
