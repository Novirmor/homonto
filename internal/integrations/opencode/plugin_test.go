package opencode

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/config"
	"github.com/Novirmor/homonto/internal/jsonutil"
	"github.com/Novirmor/homonto/test/statetest"
	"github.com/tidwall/gjson"
)

func writeCfg(t *testing.T, home, body string) string {
	t.Helper()
	dir := filepath.Join(home, ".config", "opencode")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "opencode.jsonc")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func pluginArray(t *testing.T, path string) []string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := jsonutil.Standardize(raw)
	var out []string
	for _, v := range gjson.GetBytes(doc, "plugins").Array() {
		out = append(out, v.String())
	}
	return out
}

func disabled() config.Plugin {
	off := false
	return config.Plugin{Source: "@x/quota", Enabled: &off}
}

func TestManagedPluginMovesWithUserList(t *testing.T) {
	home := t.TempDir()
	path := writeCfg(t, home, `{"plugin":["first","quota","last"]}`)
	a := New(home, t.TempDir())
	st := statetest.Load(t, t.TempDir())
	st.Set("opencode", "plugin.quota", `"quota"`, "hash")
	c := &config.Config{Plugins: config.Plugins{OpenCode: map[string]config.Plugin{"quota": {Source: "quota"}}}}
	cs, err := a.Plan(c, st)
	if err != nil || findChange(cs, "update", "plugin.quota") == nil {
		t.Fatalf("expected visible migration: %+v, %v", cs, err)
	}
	if err := a.Apply(c, cs, noSecret(), st); err != nil {
		t.Fatal(err)
	}
	if got := pluginArray(t, path); strings.Join(got, ",") != "first,quota,last" {
		t.Fatalf("changed plugin order or membership: %v", got)
	}
	if cs, err = a.Plan(c, st); err != nil || findChange(cs, "noop", "plugin.quota") == nil {
		t.Fatalf("did not converge: %+v, %v", cs, err)
	}
}

func TestNativePluginsTakePrecedenceAndKeepOptions(t *testing.T) {
	home := t.TempDir()
	path := writeCfg(t, home, `{"plugin":["dormant"],"plugins":[{"package":"mine","options":{"n":3}}]}`)
	a := New(home, t.TempDir())
	st := statetest.Load(t, t.TempDir())
	c := &config.Config{Plugins: config.Plugins{OpenCode: map[string]config.Plugin{"quota": {Source: "quota"}}}}
	for _, step := range []struct {
		cfg  *config.Config
		want string
	}{
		{c, `{"plugin":["dormant"],"plugins":[{"package":"mine","options":{"n":3}},"quota"]}`},
		{&config.Config{}, `{"plugin":["dormant"],"plugins":[{"package":"mine","options":{"n":3}}]}`},
	} {
		cs, err := a.Plan(step.cfg, st)
		if err != nil {
			t.Fatal(err)
		}
		if err := a.Apply(step.cfg, cs, noSecret(), st); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if jsonutil.Canonical(string(data)) != jsonutil.Canonical(step.want) {
			t.Fatalf("unexpected plugin membership: %s", data)
		}
	}
}

func TestRejectAmbiguousPluginWrite(t *testing.T) {
	for original, want := range map[string]string{
		`{"plugin":[["other",{"enabled":true}]]}`:             "plugin[0]",
		`{"plugins":[{"package":"quota","options":{"n":1}}]}`: "plugins[0]",
		`{"plugins":{}}`: "not an array",
	} {
		home := t.TempDir()
		a := New(home, t.TempDir())
		st := statetest.Load(t, t.TempDir())
		c := &config.Config{Plugins: config.Plugins{OpenCode: map[string]config.Plugin{"quota": {Source: "quota"}}}}
		cs, err := a.Plan(c, st)
		if err != nil {
			t.Fatal(err)
		}
		path := writeCfg(t, home, original)
		if _, err := a.Plan(c, st); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("plan: %v", err)
		}
		if err := a.Apply(c, cs, noSecret(), st); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("apply: %v", err)
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != original {
			t.Fatalf("unexpected write: %s (%v)", data, err)
		}
	}
}

// An enabled plugin's source is appended to the array without duplicating
// existing entries.
func TestOpenCodeEnabledPluginAppendedNoDup(t *testing.T) {
	home := t.TempDir()
	p := writeCfg(t, home, `{"plugin":["existing"]}`)
	a := New(home, t.TempDir())
	st := statetest.Load(t, t.TempDir())
	c := &config.Config{Plugins: config.Plugins{OpenCode: map[string]config.Plugin{"quota": {Source: "@x/quota"}}}}

	cs, err := a.Plan(c, st)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if err := a.Apply(c, cs, noSecret(), st); err != nil {
		t.Fatal(err)
	}
	got := pluginArray(t, p)
	if len(got) != 2 || got[0] != "existing" || got[1] != "@x/quota" {
		t.Fatalf("plugin array = %v; want [existing @x/quota]", got)
	}
	// Idempotent: a second apply must not duplicate.
	cs2, _ := a.Plan(c, st)
	if err := a.Apply(c, cs2, noSecret(), st); err != nil {
		t.Fatal(err)
	}
	if got := pluginArray(t, p); len(got) != 2 {
		t.Fatalf("plugin array after re-apply = %v; want no duplicate", got)
	}
}

// A plugin that was managed+present and is now declared disabled is removed
// from the array; unmanaged siblings survive.
func TestOpenCodeDisabledManagedPluginRemoved(t *testing.T) {
	home := t.TempDir()
	p := writeCfg(t, home, `{"plugin":["existing"]}`)
	a := New(home, t.TempDir())
	st := statetest.Load(t, t.TempDir())

	// First, adopt the plugin as enabled (managed, present).
	on := &config.Config{Plugins: config.Plugins{OpenCode: map[string]config.Plugin{"quota": {Source: "@x/quota"}}}}
	cs, err := a.Plan(on, st)
	if err != nil {
		t.Fatalf("plan enabled: %v", err)
	}
	if err := a.Apply(on, cs, noSecret(), st); err != nil {
		t.Fatal(err)
	}
	if _, ok := st.Get("opencode", "plugin.@x/quota"); !ok {
		t.Fatal("precondition: plugin not recorded in state after enable")
	}

	// Now declare it disabled: plan must remove it.
	off := &config.Config{Plugins: config.Plugins{OpenCode: map[string]config.Plugin{"quota": disabled()}}}
	cs2, err := a.Plan(off, st)
	if err != nil {
		t.Fatalf("plan disabled: %v", err)
	}
	if findChange(cs2, "delete", "plugin.@x/quota") == nil {
		t.Fatalf("disabled managed plugin: expected delete, got %+v", cs2.Changes)
	}
	if err := a.Apply(off, cs2, noSecret(), st); err != nil {
		t.Fatal(err)
	}
	got := pluginArray(t, p)
	if len(got) != 1 || got[0] != "existing" {
		t.Fatalf("plugin array after disable = %v; want [existing]", got)
	}
	if _, ok := st.Get("opencode", "plugin.@x/quota"); ok {
		t.Fatal("state still records the disabled plugin")
	}
}

// A disabled plugin whose source is not on disk is a noop: no create, no delete.
func TestOpenCodeDisabledPluginAbsentIsNoop(t *testing.T) {
	home := t.TempDir()
	writeCfg(t, home, `{"plugin":["existing"]}`)
	a := New(home, t.TempDir())
	st := statetest.Load(t, t.TempDir())
	c := &config.Config{Plugins: config.Plugins{OpenCode: map[string]config.Plugin{"quota": disabled()}}}

	cs, err := a.Plan(c, st)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if findChange(cs, "create", "plugin.@x/quota") != nil {
		t.Fatalf("disabled absent plugin must not be created: %+v", cs.Changes)
	}
	if findChange(cs, "delete", "plugin.@x/quota") != nil {
		t.Fatalf("disabled absent plugin must not be deleted: %+v", cs.Changes)
	}
}

// A disabled plugin whose source is present on disk but UNMANAGED (not in
// state) must never be removed.
func TestOpenCodeDisabledUnmanagedEntryPreserved(t *testing.T) {
	home := t.TempDir()
	p := writeCfg(t, home, `{"plugins":["@x/quota","other"]}`)
	a := New(home, t.TempDir())
	st := statetest.Load(t, t.TempDir()) // empty state → @x/quota is unmanaged
	c := &config.Config{Plugins: config.Plugins{OpenCode: map[string]config.Plugin{"quota": disabled()}}}

	cs, err := a.Plan(c, st)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if findChange(cs, "delete", "plugin.@x/quota") != nil {
		t.Fatalf("unmanaged entry must not be deleted: %+v", cs.Changes)
	}
	if err := a.Apply(c, cs, noSecret(), st); err != nil {
		t.Fatal(err)
	}
	got := pluginArray(t, p)
	if len(got) != 2 || got[0] != "@x/quota" || got[1] != "other" {
		t.Fatalf("plugin array = %v; unmanaged entries must survive", got)
	}
}
