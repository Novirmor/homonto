package claude

import (
	"strings"
	"testing"
)

func TestHookCommandQuotesPaths(t *testing.T) {
	b := Binding{ConfigPath: "/w s/it's/homonto.toml", AgentDirs: []string{"/w s/.claude/agents", ""}, Runtime: true, Coordinator: "homonto"}
	got := b.HookCommand()
	want := `homonto runtime hook --config '/w s/it'"'"'s/homonto.toml' --agents-dir '/w s/.claude/agents' --coordinator 'homonto'`
	if got != want {
		t.Fatalf("hook command\n got: %s\nwant: %s", got, want)
	}
}

func TestPolicyHookAloneOwnsOnlyPreToolUse(t *testing.T) {
	keys := Binding{ConfigPath: "/ws/homonto.toml", PolicyHook: true}.projectSettings()
	if len(keys) != 1 || keys["projsetting.hooks.PreToolUse"] == "" {
		t.Fatalf("a policy-only binding (the no engine) owns exactly the PreToolUse hook: %v", keys)
	}
	if mcp := (Binding{PolicyHook: true}).projectMCP(); len(mcp) != 0 {
		t.Fatalf("no runtime, no MCP server: %v", mcp)
	}
	full := Binding{ConfigPath: "/ws/homonto.toml", Runtime: true, Coordinator: "homonto"}.projectSettings()
	if full["projsetting.agent"] != `"homonto"` || !strings.Contains(full["projsetting.permissions.deny"], "homonto runtime") {
		t.Fatalf("runtime binding: %v", full)
	}
	if _, ok := full["projsetting.permissions.ask"]; ok {
		t.Fatal("without a hosting workflow there is nothing to publish, so nothing asks")
	}
}

func TestStatusLineIsOptIn(t *testing.T) {
	base := Binding{ConfigPath: "/ws/homonto.toml", Runtime: true, Coordinator: "homonto"}
	if _, ok := base.projectSettings()["projsetting.statusLine"]; ok {
		t.Fatal("the status line must not replace the user's own by default")
	}
	base.StatusLine = true
	if got := base.projectSettings()["projsetting.statusLine"]; !strings.Contains(got, "homonto runtime statusline --config '/ws/homonto.toml'") {
		t.Fatalf("status line: %s", got)
	}
}
