package claude

import (
	"encoding/json"
	"testing"

	"github.com/Novirmor/homonto/internal/secret"
	"github.com/Novirmor/homonto/internal/state"
)

func TestSettingsCodecMergesHomontosEntriesWithYours(t *testing.T) {
	t.Parallel()
	c := projectSettingsCodec(&state.State{Managed: map[string]map[string]state.Entry{}})
	record := func(path, value string) {
		c.State.Set(Tool, "projsetting."+path, value, secret.Hash(c.Canonical(value)))
	}
	mine := `{"permissions":{"allow":["Bash(make)"],"deny":["Read(.env)"]},` +
		`"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"my-guard"}]}]},"agent":"mine"}`
	hook := `[{"hooks":[{"type":"command","command":"homonto runtime hook --config 'a'"}]}]`
	moved := `[{"hooks":[{"type":"command","command":"homonto runtime hook --config 'b'"}]}]`

	for _, tc := range []struct {
		name       string
		path, want string
		check      func(doc map[string]any) bool
	}{
		{"allow joins yours", "permissions.allow", `["mcp__homonto__homonto_status"]`, func(d map[string]any) bool {
			return len(d["permissions"].(map[string]any)["allow"].([]any)) == 2
		}},
		{"hooks join yours", "hooks.PreToolUse", hook, func(d map[string]any) bool {
			return len(d["hooks"].(map[string]any)["PreToolUse"].([]any)) == 2
		}},
	} {
		doc, err := c.Set([]byte(mine), tc.path, tc.want)
		if err != nil {
			t.Fatal(err)
		}
		record(tc.path, tc.want)
		var v map[string]any
		if err := json.Unmarshal(doc, &v); err != nil || !tc.check(v) {
			t.Errorf("%s: %s", tc.name, doc)
		}
		if got, ok, _ := c.Get(doc, tc.path); !ok || got != c.Canonical(tc.want) {
			t.Errorf("%s: Get = %s, %t; want only homonto's %s", tc.name, got, ok, tc.want)
		}
	}

	// A changed hook replaces homonto's old one and keeps yours; deleting
	// takes out only homonto's, and an emptied list goes.
	doc, err := c.Set([]byte(mine), "hooks.PreToolUse", hook)
	if err != nil {
		t.Fatal(err)
	}
	doc, err = c.Set(doc, "hooks.PreToolUse", moved)
	if err != nil {
		t.Fatal(err)
	}
	record("hooks.PreToolUse", moved)
	if got, _, _ := c.Get(doc, "hooks.PreToolUse"); got != c.Canonical(moved) {
		t.Fatalf("homonto's old hook stayed: %s", doc)
	}
	doc, _ = c.Delete(doc, "hooks.PreToolUse")
	if got, ok, _ := c.Get(doc, "hooks.PreToolUse"); ok {
		t.Fatalf("homonto's hook survived its delete: %s", got)
	}
	var v map[string]any
	_ = json.Unmarshal(doc, &v)
	if len(v["hooks"].(map[string]any)["PreToolUse"].([]any)) != 1 {
		t.Fatalf("your hook did not survive: %s", doc)
	}
	only, _ := c.Set([]byte(`{}`), "permissions.deny", `["Bash(homonto runtime:*)"]`)
	record("permissions.deny", `["Bash(homonto runtime:*)"]`)
	only, _ = c.Delete(only, "permissions.deny")
	if _, ok, _ := c.Get(only, "permissions.deny"); ok {
		t.Fatalf("an emptied list stayed: %s", only)
	}
}

func TestSettingsRefuseForeignScalarsAndMalformedLists(t *testing.T) {
	t.Parallel()
	c := projectSettingsCodec(&state.State{Managed: map[string]map[string]state.Entry{}})
	for _, tc := range []struct{ doc, path, want string }{
		{`{"agent":"mine"}`, "agent", `"homonto"`},
		{`{"statusLine":{"command":"my-status"}}`, "statusLine", `{"command":"ours"}`},
		{`{"permissions":{"deny":"bad"}}`, "permissions.deny", `["ours"]`},
		{`{"hooks":false}`, "hooks.PreToolUse", `[{}]`},
	} {
		if err := c.ExcludeUserSettings([]byte(tc.doc), map[string]string{"projsetting." + tc.path: tc.want}); err == nil {
			t.Errorf("plan accepted %s", tc.doc)
		}
		if _, err := c.Set([]byte(tc.doc), tc.path, tc.want); err == nil {
			t.Errorf("apply replaced %s", tc.doc)
		}
	}
	c.State.Set(Tool, "projsetting.agent", `"homonto"`, secret.Hash(`"homonto"`))
	const changed = `{"agent":"mine"}`
	if got, err := c.Delete([]byte(changed), "agent"); err != nil || string(got) != changed {
		t.Fatalf("removed edited agent: %s (%v)", got, err)
	}
}
