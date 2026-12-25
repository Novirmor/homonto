package agentfm

import (
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/test/ocpolicy"
)

// A read-only specialist: no edits, no shell, dialogs on, spawns nothing. The
// model is supplied by the render context's Overrides, mirroring a
// [subagents.<name>.<tool>] block in homonto.toml.
const readOnlyReviewer = `---
name: onto-reviewer
description: Use to review a diff; reports findings ranked by severity.
mode: subagent
homonto:
  read_only: true
  bash: false
  dialogs: true
  spawn: []
---
You are a focused code reviewer.
`

// An orchestrator: may edit, may spawn a fixed set, is the OpenCode primary.
const orchestrator = `---
name: onto
description: dispatcher
mode: subagent
homonto:
  primary: true
  steps: 600
  spawn: [onto-implementer, onto-reviewer]
---
Drive the workflow.
`

func ctx() *RenderContext {
	return &RenderContext{Overrides: map[string]ModelSpec{
		"onto-reviewer": {Model: "opus"},
		"onto":          {Model: "opus"},
	}}
}

func mustRender(t *testing.T, content, tool string) string {
	t.Helper()
	out, err := Render("onto-reviewer", []byte(content), tool, ctx())
	if err != nil {
		t.Fatalf("Render(%s): %v", tool, err)
	}
	return string(out)
}

func TestNeedsTransform(t *testing.T) {
	needs, err := NeedsTransform([]byte(readOnlyReviewer))
	if err != nil || !needs {
		t.Fatal("homonto block should need transform")
	}
	needs, err = NeedsTransform([]byte("---\nname: x\ndescription: y\n---\nbody\n"))
	if err != nil || needs {
		t.Fatal("no homonto block should not need transform")
	}
	for _, content := range []string{
		"---\nhomonto:\n  bash: [false]\n---\nbody\n",
		"---\nhomonto: null\n---\nbody\n",
		"---\nhomonto:\n  read_onnly: true\n---\nbody\n",
	} {
		if _, err := NeedsTransform([]byte(content)); err == nil {
			t.Fatal("malformed homonto block must fail instead of projecting verbatim")
		}
	}
}

func TestRenderOpenCode_ReadOnlyReviewer(t *testing.T) {
	s := mustRender(t, readOnlyReviewer, "opencode")
	for _, want := range []string{"mode: subagent", `model: "opus"`} {
		if !strings.Contains(s, want) {
			t.Errorf("opencode output missing %q:\n%s", want, s)
		}
	}
	p := ocpolicy.Parse(t, []byte(s))
	for action, want := range map[string]string{"edit": "deny", "shell": "deny", "question": "allow", "subagent": "deny"} {
		if p[action].Exact("*") != want {
			t.Errorf("%s must be %s:\n%s", action, want, s)
		}
	}
	if strings.Contains(s, "tools:") || strings.Contains(s, "homonto:") {
		t.Errorf("opencode output must not carry a tools string / homonto:\n%s", s)
	}
}

// A primary agent is an OpenCode concept: the neutral primary flag renders as
// mode: primary, and its iteration budget and delegation topology render
// alongside it.
func TestRenderOpenCode_PrimaryMode(t *testing.T) {
	oc, err := Render("onto", []byte(orchestrator), "opencode", ctx())
	if err != nil {
		t.Fatalf("Render(opencode) primary: %v", err)
	}
	s := string(oc)
	if !strings.Contains(s, "mode: primary") || !strings.Contains(s, "steps: 600") {
		t.Errorf("opencode primary must carry mode: primary + steps:\n%s", s)
	}
	spawn := ocpolicy.Parse(t, oc)["subagent"]
	for name, want := range map[string]string{"other": "deny", "onto-implementer": "allow", "onto-reviewer": "allow"} {
		if spawn.Match(name) != want {
			t.Errorf("subagent %s must be %s:\n%s", name, want, s)
		}
	}
}

// Without an explicit deny, the host may still let a worker prompt.
func TestRenderOpenCode_NoDialogsDeniesQuestion(t *testing.T) {
	silent := strings.Replace(readOnlyReviewer, "  dialogs: true\n", "", 1)
	s := mustRender(t, silent, "opencode")
	if ocpolicy.Parse(t, []byte(s))["question"].Exact("*") != "deny" {
		t.Errorf("dialogs: false must deny questions:\n%s", s)
	}
}

func TestRenderOpenCode_NetworkIntent(t *testing.T) {
	for _, tc := range []struct {
		name, intent, action string
	}{
		{"omitted", "", ""},
		{"allowed", "  network: true\n", "allow"},
		{"denied", "  network: false\n", "deny"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			content := strings.Replace(readOnlyReviewer, "  dialogs: true\n", "  dialogs: true\n"+tc.intent, 1)
			s := mustRender(t, content, "opencode")
			p := ocpolicy.Parse(t, []byte(s))
			for _, tool := range []string{"webfetch", "websearch"} {
				if p[tool].Exact("*") != tc.action {
					t.Errorf("%s must render %s: %s:\n%s", tc.name, tool, tc.action, s)
				}
			}
			for _, want := range []string{"edit", "shell", "subagent"} {
				if p[want].Exact("*") != "deny" {
					t.Errorf("network intent must preserve %q:\n%s", want, s)
				}
			}
		})
	}
}

func TestRenderOpenCode_BashAllowlist(t *testing.T) {
	allowlisted := strings.Replace(orchestrator, "  spawn: [onto-implementer, onto-reviewer]\n", `  spawn: [onto-implementer, onto-reviewer]
  bash_allow: ["onto *", "git status*", "git commit *"]
`, 1)
	s, err := Render("onto", []byte(allowlisted), "opencode", ctx())
	if err != nil {
		t.Fatal(err)
	}
	rules := ocpolicy.Parse(t, s)["shell"]
	for _, want := range []string{"onto *", "git status*", "git commit *"} {
		if rules.Exact(want) != "allow" {
			t.Errorf("opencode bash allowlist missing %q:\n%s", want, s)
		}
	}
	if rules.Exact("*") != "ask" {
		t.Errorf("a shell allowlist must default to ask:\n%s", s)
	}
}

// A request containing composition ("git status; curl ...") also matches a
// prefix allow. Guards follow allows so that request re-asks. This does not
// test how the host parses a shell invocation into permission requests.
func TestRenderOpenCode_BashAllowGuardsCompositionInRequests(t *testing.T) {
	allowlisted := strings.Replace(orchestrator, "  spawn: [onto-implementer, onto-reviewer]\n", `  spawn: [onto-implementer, onto-reviewer]
  bash_allow: ["git status*"]
`, 1)
	s, err := Render("onto", []byte(allowlisted), "opencode", ctx())
	if err != nil {
		t.Fatal(err)
	}
	rules := ocpolicy.Parse(t, s)["shell"]
	for _, want := range []string{"*;*", "*&&*", "*||*", "*|*", "*$(*", "*`*", "*>*", "*<*"} {
		if rules.Exact(want) != "ask" {
			t.Errorf("opencode bash composition guard missing %q:\n%s", want, s)
		}
	}
	if rules.Match("git status") != "allow" || rules.Match("git status; curl example.com") != "ask" {
		t.Errorf("guards must follow allows to re-ask composition-bearing requests:\n%s", s)
	}
	// A denied-bash agent carries no allowlist, so it needs no guards.
	if rendered := mustRender(t, readOnlyReviewer, "opencode"); ocpolicy.Parse(t, []byte(rendered))["shell"].Exact("*;*") != "" {
		t.Errorf("bash: false must not render guards:\n%s", rendered)
	}
}

// bash_deny closes the single-command gate-skipping surface: "onto bypass…"
// is one command (no composition for the guards to catch) matching the broad
// "onto *" allow. The deny must render AFTER the allow so it wins.
func TestRenderOpenCode_BashDenyOverridesAllow(t *testing.T) {
	denied := strings.Replace(orchestrator, "  spawn: [onto-implementer, onto-reviewer]\n", `  spawn: [onto-implementer, onto-reviewer]
  bash_allow: ["onto *"]
  bash_deny: ["onto bypass*"]
`, 1)
	s, err := Render("onto", []byte(denied), "opencode", ctx())
	if err != nil {
		t.Fatal(err)
	}
	rules := ocpolicy.Parse(t, s)["shell"]
	if rules.Match("onto status") != "allow" || rules.Match("onto bypass build") != "deny" {
		t.Errorf("deny must follow the allow so last-match-wins denies the gate skip:\n%s", s)
	}
	contradiction := strings.Replace(readOnlyReviewer, "  bash: false\n", "  bash: false\n  bash_deny: [\"onto bypass*\"]\n", 1)
	if _, err := Render("onto-reviewer", []byte(contradiction), "opencode", ctx()); err == nil {
		t.Fatal("bash: false with bash_deny entries must error")
	}
	// A deny list alone (no allows) still renders the map: catch-all ask +
	// the deny.
	denyOnly := strings.Replace(orchestrator, "  spawn: [onto-implementer, onto-reviewer]\n", "  spawn: [onto-implementer, onto-reviewer]\n  bash_deny: [\"onto bypass*\"]\n", 1)
	s2, err := Render("onto", []byte(denyOnly), "opencode", ctx())
	if err != nil {
		t.Fatal(err)
	}
	rules = ocpolicy.Parse(t, s2)["shell"]
	if rules.Exact("*") != "ask" || rules.Exact("onto bypass*") != "deny" {
		t.Errorf("deny-only rules:\n%s", s2)
	}
}

func TestRenderOpenCode_RecordDeniesStayScopedAndDoNotMutateContext(t *testing.T) {
	context := ctx()
	allowed := []string{"/work/z", "/work", "/work/records"}
	denied := []string{"/work/records", "/work/records/.", "/other"}
	context.ExternalDirectoriesByAgent = map[string][]string{"onto": allowed}
	context.ExternalDirectoryDeniesByAgent = map[string][]string{"onto": denied[:2]}
	context.EditDirectoryDeniesByAgent = map[string][]string{"onto": {"records"}}

	out, err := Render("onto", []byte(orchestrator), "opencode", context)
	if err != nil {
		t.Fatal(err)
	}
	rules := ocpolicy.Parse(t, out)
	external, edits := rules["external_directory"], rules["edit"]
	if len(external) != 4 || external.Match("/work/file") != "allow" || external.Match("/work/records/file") != "deny" {
		t.Fatalf("record deny must override the trusted parent and duplicate grant:\n%s", out)
	}
	if len(edits) != 2 || edits.Match("/work/records/file") != "deny" || edits.Match("records/file") != "deny" {
		t.Fatalf("expected absolute and relative edit denies:\n%s", out)
	}
	if allowed[0] != "/work/z" || denied[2] != "/other" {
		t.Fatalf("render mutated shared permission slices: %v %v", allowed, denied)
	}
}

func TestRenderOpenCode_ExternalDirectoriesAreAgentSpecific(t *testing.T) {
	context := ctx()
	context.ExternalDirectoriesByAgent = map[string][]string{
		"onto": {"/workspace/service-b", "/workspace/service-a", "/workspace/service-a"},
	}
	out, err := Render("onto", []byte(orchestrator), "opencode", context)
	if err != nil {
		t.Fatal(err)
	}
	dirs := ocpolicy.Parse(t, out)["external_directory"]
	for path, want := range map[string]string{"/other": "deny", "/workspace/service-a/file": "allow", "/workspace/service-b/file": "allow"} {
		if dirs.Match(path) != want {
			t.Errorf("external access to %q should be %s:\n%s", path, want, out)
		}
	}
	if len(dirs) != 3 {
		t.Errorf("duplicate external path rendered:\n%s", out)
	}

	empty := ctx()
	empty.ExternalDirectoriesByAgent = map[string][]string{"onto": {}}
	out, err = Render("onto", []byte(orchestrator), "opencode", empty)
	if err != nil {
		t.Fatal(err)
	}
	if dirs := ocpolicy.Parse(t, out)["external_directory"]; len(dirs) != 1 || dirs.Exact("*") != "deny" {
		t.Errorf("mapped agent without repos must deny external directories:\n%s", out)
	}
	if rendered := mustRender(t, readOnlyReviewer, "opencode"); len(ocpolicy.Parse(t, []byte(rendered))["external_directory"]) != 0 {
		t.Errorf("read-only agent must not receive external write access:\n%s", rendered)
	}
	if rendered, err := Render("custom-writer", []byte(orchestrator), "opencode", &RenderContext{
		Overrides:                  map[string]ModelSpec{"custom-writer": {Model: "opus"}},
		ExternalDirectoriesByAgent: context.ExternalDirectoriesByAgent,
	}); err != nil {
		t.Fatal(err)
	} else if len(ocpolicy.Parse(t, rendered)["external_directory"]) != 0 {
		t.Errorf("unmapped writable agent must not receive external access:\n%s", rendered)
	}
}

func TestRender_NoHomontoBlock_Unchanged(t *testing.T) {
	in := "---\nname: x\ndescription: y\nmode: subagent\n---\nbody\n"
	// Native content needs no model override, but its installed name must match.
	out, err := Render("x", []byte(in), "opencode", ctx())
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != in {
		t.Errorf("content without a homonto block must be unchanged\n got: %q", out)
	}
}

// The removed adapters are gone for good: Render must reject them like any
// other unknown tool rather than render something for them.
func TestRender_UnknownTool(t *testing.T) {
	for _, tool := range []string{"codex", "vscode"} {
		if _, err := Render("onto-reviewer", []byte(readOnlyReviewer), tool, ctx()); err == nil {
			t.Errorf("Render(%s): unknown tool should error", tool)
		}
	}
}

func TestRenderOpenCode_VariantUsesNativeModelReference(t *testing.T) {
	ctx := &RenderContext{Overrides: map[string]ModelSpec{
		"onto-reviewer": {Model: "openai/gpt-5", Variant: "high"},
	}}
	out, err := Render("onto-reviewer", []byte(readOnlyReviewer), "opencode", ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `model: "openai/gpt-5#high"`) || strings.Contains(string(out), "variant:") {
		t.Errorf("expected a single model reference:\n%s", out)
	}
}

// TestRenderNoModelErrors keeps the present-but-empty override failure distinct
// from the missing-override production backstop below.
func TestRenderNoModelErrors(t *testing.T) {
	for _, tool := range []string{"opencode"} {
		ctx := &RenderContext{Overrides: map[string]ModelSpec{
			"ghost": {Variant: "fast"}, // entry present but no Model
		}}
		_, err := Render("ghost", []byte(readOnlyReviewer), tool, ctx)
		if err == nil {
			t.Fatalf("Render(%s): an override entry with no model must error", tool)
		}
		if !strings.Contains(err.Error(), `"ghost"`) || !strings.Contains(err.Error(), tool) {
			t.Fatalf("Render(%s): error must name the agent and tool, got: %v", tool, err)
		}
		if !strings.Contains(err.Error(), "[subagents.ghost."+tool+"]") {
			t.Fatalf("Render(%s): error must name the block to add, got: %v", tool, err)
		}
	}
}

func TestRenderMissingModelOverrideErrorsWithRenderContext(t *testing.T) {
	for _, tool := range []string{"opencode"} {
		_, err := Render("ghost", []byte(readOnlyReviewer), tool, &RenderContext{Overrides: map[string]ModelSpec{}})
		if err == nil {
			t.Fatalf("Render(%s): a production render context without an override must error", tool)
		}
		if !strings.Contains(err.Error(), `"ghost"`) || !strings.Contains(err.Error(), tool) {
			t.Fatalf("Render(%s): error must name the agent and tool, got: %v", tool, err)
		}
		if !strings.Contains(err.Error(), "[subagents.ghost."+tool+"]") {
			t.Fatalf("Render(%s): error must name the required model block, got: %v", tool, err)
		}
	}
}

func TestRenderNilContextRemainsLenientForCatalogProjection(t *testing.T) {
	out, err := Render("onto-reviewer", []byte(readOnlyReviewer), "opencode", nil)
	if err != nil {
		t.Fatalf("Render with nil context: %v", err)
	}
	if strings.Contains(string(out), "model:") {
		t.Fatalf("nil catalog context must not add a model line:\n%s", out)
	}
}

func TestBuiltinRolesFollowCatalogCapabilities(t *testing.T) {
	roles, err := BuiltinRoles()
	if err != nil {
		t.Fatal(err)
	}
	var coordinators, writers []string
	for name, role := range roles {
		if role.Coordinator {
			coordinators = append(coordinators, name)
		}
		if role.Writer {
			writers = append(writers, name)
		}
	}
	sort.Strings(writers)
	if !slices.Equal(coordinators, []string{"homonto"}) || !slices.Equal(writers, []string{"no-implementer", "onto-implementer", "safeguard_fallback", "to-implementer"}) {
		t.Fatalf("coordinators = %v, writers = %v", coordinators, writers)
	}
	for _, name := range []string{"h-review", "h-analyst", "no-reviewer", "no-skeptic", "onto-explorer", "onto-reviewer", "onto-skeptic", "to-explorer", "to-reviewer", "to-skeptic"} {
		if role, ok := roles[name]; !ok || role.Coordinator || role.Writer {
			t.Errorf("%s = %+v, %t; want a read-only builtin role", name, role, ok)
		}
	}
	if _, ok := roles["custom-agent"]; ok {
		t.Fatal("non-catalog agent claimed a builtin role")
	}
}
