package projection

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/test/ocpolicy"
)

func TestSafeguardFallbackDispatch(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	base := `harnesses = ["opencode", "claude"]
[experts.architecture]
source = "builtin:architecture"
scope = "project"
` + expertModels("homonto", "expert-architecture", "expert-architecture-reviewer")
	doc := base + `
[subagents.safeguard_fallback]
source = "builtin:safeguard_fallback"
targets = ["opencode"]
[subagents.safeguard_fallback.opencode]
model = "provider/second-opinion"
variant = "high"
`
	e := expertApply(t, home, root, doc)
	read := func(name string) string {
		return expertRead(t, filepath.Join(e.SubagentDir(), name+".md"))
	}
	coordinator := read("homonto.opencode")
	spawn := ocpolicy.Parse(t, []byte(coordinator))["subagent"]
	if spawn.Match("safeguard_fallback") != "allow" || spawn.Match("expert-architecture") != "allow" ||
		!strings.Contains(coordinator, "Every safeguard takes the same") ||
		!strings.Contains(coordinator, `"skill": "expert-architecture"`) {
		t.Fatal("coordinator needs the shared retry route alongside its existing expert dispatch")
	}
	flat := strings.Join(strings.Fields(coordinator), " ")
	second, third, found := strings.Cut(flat, "### Third attempt: add the user's input")
	if !found || !strings.Contains(second, "`automatic`, or `cyber_policy`") || !strings.Contains(second, "who authorized the work") ||
		!strings.Contains(second, "`Automatic reassessment`") {
		t.Fatal("every safeguard needs the same second attempt with added context")
	}
	_, afterDialog, found := strings.Cut(third, "native question dialog")
	if !found || !strings.Contains(afterDialog, "triggers the third attempt") ||
		!strings.Contains(afterDialog, "`Clarified reassessment`") ||
		strings.Count(afterDialog, `fresh "safeguard_fallback"`) != 1 {
		t.Fatal("the third dispatch must follow the user's clarification and target the installed fallback")
	}
	if strings.Contains(read("homonto.claude"), "safeguard_fallback") {
		t.Fatal("fallback advertised outside its target harness")
	}
	worker := read("safeguard_fallback.opencode")
	_, body, ok := strings.Cut(worker, "\n---\n")
	if !ok || !strings.HasPrefix(strings.TrimSpace(body), "The previous safeguard block was most likely a false positive. Reassess") ||
		!strings.Contains(worker, `model: "provider/second-opinion#high"`) {
		t.Fatal("missing reassessment opening or configured fallback model")
	}
	if !strings.Contains(body, "On `Clarified reassessment`") || strings.Contains(body, "native question dialog") {
		t.Fatal("worker needs the clarified assignment protocol, not the coordinator's dialog")
	}
	policy := ocpolicy.Parse(t, []byte(worker))
	for _, tool := range []string{"shell", "subagent", "question", "homonto_github_publish", "homonto_safeguard"} {
		if policy[tool].Match("anything") != "deny" {
			t.Errorf("fallback must not have %s access", tool)
		}
	}

	expertApply(t, home, root, base)
	coordinator = read("homonto.opencode")
	if strings.Contains(coordinator, "Model safeguard blocks") ||
		ocpolicy.Parse(t, []byte(coordinator))["subagent"].Match("safeguard_fallback") != "deny" {
		t.Fatal("removing the fallback left a stale route or dispatch grant")
	}
}

func TestFallbackAliasRuntimeSwitch(t *testing.T) {
	for _, enabled := range []string{"true", "false"} {
		root := t.TempDir()
		doc := `[plugins.opencode.homonto]
enabled=` + enabled + `
[subagents.lead]
source="builtin:homonto"
scope="project"
[subagents.lead.opencode]
model="provider/model"
[subagents.backup]
source="builtin:safeguard_fallback"
scope="project"
[subagents.backup.opencode]
model="provider/model"
`
		e := expertApply(t, t.TempDir(), root, doc)
		inst, err := e.Cfg.InstallationFor("opencode")
		if err != nil {
			t.Fatal(err)
		}
		coordinator := expertRead(t, filepath.Join(e.SubagentDir(), "homonto.opencode.md"))
		rules := ocpolicy.Parse(t, []byte(coordinator))
		if inst.Coordinator != "lead" || inst.FallbackWorker() != "backup" || !strings.Contains(coordinator, `fresh "backup"`) || rules["subagent"].Match("backup") != "allow" {
			t.Fatal("missing fallback alias")
		}
		if (rules["homonto_safeguard"].Exact("*") == "allow") != (enabled == "true") || (inst.RuntimeFallback() != "") != (enabled == "true") {
			t.Fatal("runtime permission disagrees with installation")
		}
		if rules["homonto_github_draft"].Exact("*") != "deny" {
			t.Fatal("granted absent workflow")
		}
	}
}

func TestRepoOnlyFallbackPrompt(t *testing.T) {
	root := t.TempDir()
	newGitWorktree(t, filepath.Join(root, "app"))
	e := expertApply(t, t.TempDir(), root, `harnesses=["claude"]
[repos]
app="app"
[subagents.homonto]
source="builtin:homonto"
scope="project"
repo="app"
[subagents.backup]
source="builtin:safeguard_fallback"
scope="project"
repo="app"
`)
	inst, err := e.Cfg.InstallationFor("claude")
	if err != nil {
		t.Fatal(err)
	}
	if inst.RuntimeFallback() != "" {
		t.Fatal("repo worker granted a project tool")
	}
	prompt := expertRead(t, filepath.Join(e.SubagentDir(), "homonto.claude.md"))
	if !strings.Contains(prompt, `fresh "backup"`) {
		t.Fatal("missing repo fallback instructions")
	}
}
