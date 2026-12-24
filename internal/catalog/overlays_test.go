package catalog

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

func baseFS() fstest.MapFS {
	return fstest.MapFS{
		"version.txt":                               {Data: []byte("0.1.0")},
		"frameworks/base/framework.toml":            {Data: []byte("name = \"base\"\nversion = \"0.1.0\"\n[skills]\nbaseskill = \"frameworks/base/skills/baseskill\"\n")},
		"frameworks/base/skills/baseskill/SKILL.md": {Data: []byte("base")},
	}
}

func TestLoadOverlays_LooseCommandsKeepFirstOwner(t *testing.T) {
	base := baseFS()
	base["frameworks/base/framework.toml"].Data = append(base["frameworks/base/framework.toml"].Data,
		[]byte("[commands]\nrun = \"frameworks/base/run.md\"\n")...)
	base["frameworks/base/run.md"] = &fstest.MapFile{Data: []byte("framework")}
	base["commands/run.md"] = &fstest.MapFile{Data: []byte("loose")}
	base["commands/help.md"] = &fstest.MapFile{Data: []byte("base")}
	overlay := fstest.MapFS{
		"commands/help.md":  {Data: []byte("replacement")},
		"commands/extra.md": {Data: []byte("overlay")},
	}
	c, err := LoadOverlays(base, overlay)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"run": "framework", "help": "base", "extra": "overlay"} {
		path, ok := c.CommandPath(name)
		if !ok {
			t.Fatalf("missing command %q", name)
		}
		got, err := fs.ReadFile(c.commandFS[name], path)
		if err != nil || string(got) != want {
			t.Errorf("%s: got %q, %v; want %q", name, got, err, want)
		}
	}
}

func TestLoadOverlays_OverlayAddsFramework(t *testing.T) {
	overlay := fstest.MapFS{
		"frameworks/ext/framework.toml":           {Data: []byte("name = \"ext\"\nversion = \"0.1.0\"\n[skills]\nextskill = \"frameworks/ext/skills/extskill\"\n")},
		"frameworks/ext/skills/extskill/SKILL.md": {Data: []byte("ext")},
	}
	c, err := LoadOverlays(baseFS(), overlay)
	if err != nil {
		t.Fatalf("LoadOverlays: %v", err)
	}
	if _, ok := c.Framework("base"); !ok {
		t.Error("base framework missing")
	}
	if _, ok := c.Framework("ext"); !ok {
		t.Error("overlay framework ext missing")
	}
	// The overlay skill is expandable.
	sk, err := c.Expand([]string{"ext"})
	if err != nil || len(sk) != 1 || sk[0].Name != "extskill" {
		t.Errorf("Expand(ext) = %v, %v; want extskill", sk, err)
	}
}

func TestLoadOverlays_ShadowConflictErrors(t *testing.T) {
	// Overlay redefines "baseskill" to a DIFFERENT path -> strict conflict.
	overlay := fstest.MapFS{
		"frameworks/ext/framework.toml":            {Data: []byte("name = \"ext\"\nversion = \"0.1.0\"\n[skills]\nbaseskill = \"frameworks/ext/skills/baseskill\"\n")},
		"frameworks/ext/skills/baseskill/SKILL.md": {Data: []byte("shadow")},
	}
	_, err := LoadOverlays(baseFS(), overlay)
	if err == nil || !strings.Contains(err.Error(), "baseskill") {
		t.Fatalf("overlay shadowing a base skill should conflict, got %v", err)
	}
}

func TestLoadOverlays_NoOverlayIdenticalToLoad(t *testing.T) {
	b := baseFS()
	c, err := LoadOverlays(b)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Framework("base"); !ok {
		t.Error("base framework should load with no overlays")
	}
}

func TestLoadOverlays_RejectsLooseSubagentShadowingFrameworkContent(t *testing.T) {
	base := baseFS()
	base["frameworks/base/framework.toml"] = &fstest.MapFile{Data: []byte("name = \"base\"\nversion = \"0.1.0\"\n[subagents]\nagent = \"subagents/agent.md\"\n")}
	base["subagents/agent.md"] = &fstest.MapFile{Data: []byte("base agent")}
	overlay := fstest.MapFS{
		"subagents/agent.md":            {Data: []byte("overlay agent")},
		"frameworks/ext/framework.toml": {Data: []byte("name = \"ext\"\nversion = \"0.1.0\"\n")},
	}
	_, err := LoadOverlays(base, overlay)
	if err == nil || !strings.Contains(err.Error(), "different content") {
		t.Fatalf("loose subagent shadow = %v, want content conflict", err)
	}
}

func TestLoadOverlays_RejectsDuplicatePackageAcrossSources(t *testing.T) {
	base := fstest.MapFS{
		"version.txt":              {Data: []byte("0.1.0")},
		"engines/x/framework.toml": {Data: []byte("name = \"x\"\nkind = \"engine\"\n")},
	}
	overlay := fstest.MapFS{
		"frameworks/x/framework.toml": {Data: []byte("name = \"x\"\n")},
	}
	_, err := LoadOverlays(base, overlay)
	if err == nil || !strings.Contains(err.Error(), "multiple package directories") {
		t.Fatalf("cross-overlay duplicate package = %v, want duplicate error", err)
	}
}

func TestLoadOverlays_RejectsLooseSkillShadowing(t *testing.T) {
	base := fstest.MapFS{
		"version.txt":            {Data: []byte("0.1.0")},
		"skills/shared/SKILL.md": {Data: []byte("base skill")},
	}
	sameRootDifferentContent := fstest.MapFS{
		"skills/shared/SKILL.md": {Data: []byte("overlay skill")},
	}
	if _, err := LoadOverlays(base, sameRootDifferentContent); err == nil || !strings.Contains(err.Error(), "different content") {
		t.Fatalf("loose skill content shadow = %v, want content conflict", err)
	}
	crossRoot := fstest.MapFS{
		"version.txt":                 {Data: []byte("0.1.0")},
		"skills/shared/SKILL.md":      {Data: []byte("a")},
		"core/skills/shared/SKILL.md": {Data: []byte("b")},
	}
	if _, err := Load(crossRoot); err == nil || !strings.Contains(err.Error(), "mapped to both") {
		t.Fatalf("cross-root loose skill shadow = %v, want path conflict", err)
	}
}

func TestLoadOverlays_RejectsLoosePluginShadowing(t *testing.T) {
	base := fstest.MapFS{
		"version.txt": {Data: []byte("0.1.0")},
		"integrations/opencode/plugins/shared/index.ts": {Data: []byte("export default {}")},
	}
	differentContent := fstest.MapFS{
		"integrations/opencode/plugins/shared/index.ts": {Data: []byte("export default { v: 2 }")},
	}
	if _, err := LoadOverlays(base, differentContent); err == nil || !strings.Contains(err.Error(), "different content") {
		t.Fatalf("loose plugin content shadow = %v, want content conflict", err)
	}
	crossRoot := fstest.MapFS{
		"version.txt":             {Data: []byte("0.1.0")},
		"plugins/shared/index.ts": {Data: []byte("a")},
		"integrations/opencode/plugins/shared/index.ts": {Data: []byte("b")},
	}
	if _, err := Load(crossRoot); err == nil || !strings.Contains(err.Error(), "mapped to both") {
		t.Fatalf("cross-root loose plugin shadow = %v, want path conflict", err)
	}
}
