package catalog

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	embedded "github.com/Novirmor/homonto/catalog"
	"github.com/Novirmor/homonto/internal/agentfm"
)

func matFS() fstest.MapFS {
	return fstest.MapFS{
		"version.txt": {Data: []byte("0.1.0")},
		"frameworks/sp/framework.toml": {Data: []byte(`name = "sp"
version = "0.1.0"
[skills]
brainstorming = "skills/brainstorming"
[commands]
demo-cmd = "commands/demo-cmd.md"
`)},
		"skills/brainstorming/SKILL.md":            {Data: []byte("top")},
		"skills/brainstorming/references/notes.md": {Data: []byte("nested")},
		"commands/demo-cmd.md":                     {Data: []byte("command body")},
	}
}

func materializeCatalog(t *testing.T) *Catalog {
	t.Helper()
	c, err := Load(matFS())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestMaterializeWritesNestedContent(t *testing.T) {
	c := materializeCatalog(t)
	dst := t.TempDir()
	if err := c.Materialize(dst, []string{"brainstorming"}, "none", "none", "", nil); err != nil {
		t.Fatalf("materialize: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "brainstorming", "SKILL.md")); string(b) != "top" {
		t.Fatalf("SKILL.md = %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "brainstorming", "references", "notes.md")); string(b) != "nested" {
		t.Fatalf("nested references/notes.md = %q", b)
	}
}

func TestMaterializeRemovesStaleOnUpgrade(t *testing.T) {
	c := materializeCatalog(t)
	dst := t.TempDir()
	// Pre-seed a stale file that the new content does not include.
	if err := os.MkdirAll(filepath.Join(dst, "brainstorming"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "brainstorming", "STALE.md"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := c.Materialize(dst, []string{"brainstorming"}, "none", "none", "", nil); err != nil {
		t.Fatalf("materialize: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "brainstorming", "STALE.md")); !os.IsNotExist(err) {
		t.Fatal("stale file survived materialization")
	}
}

func TestMaterializeUnknownSkillErrors(t *testing.T) {
	c := materializeCatalog(t)
	if err := c.Materialize(t.TempDir(), []string{"nope"}, "none", "none", "", nil); err == nil {
		t.Fatal("expected error for unknown skill")
	}
}

func TestMaterializeCommandsWritesFile(t *testing.T) {
	c := materializeCatalog(t)
	dst := t.TempDir()
	if err := c.MaterializeCommands(dst, []string{"demo-cmd"}); err != nil {
		t.Fatalf("materialize commands: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "demo-cmd.md")); string(b) != "command body" {
		t.Fatalf("demo-cmd.md = %q", b)
	}
}

func TestMaterializeCommandsOverwrites(t *testing.T) {
	c := materializeCatalog(t)
	dst := t.TempDir()
	os.WriteFile(filepath.Join(dst, "demo-cmd.md"), []byte("STALE"), 0o644)
	if err := c.MaterializeCommands(dst, []string{"demo-cmd"}); err != nil {
		t.Fatalf("materialize commands: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "demo-cmd.md")); string(b) != "command body" {
		t.Fatalf("stale command not overwritten: %q", b)
	}
}

func TestMaterializeCommandsUnknownErrors(t *testing.T) {
	c := materializeCatalog(t)
	if err := c.MaterializeCommands(t.TempDir(), []string{"nope"}); err == nil {
		t.Fatal("expected error for unknown command")
	}
}

func TestMaterializeSubagentsWritesFileVerbatim(t *testing.T) {
	c, err := New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	dst := t.TempDir()
	if err := c.MaterializeSubagents(dst, []string{"onto-reviewer"}, nil); err != nil {
		t.Fatalf("materialize: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dst, "onto-reviewer.md"))
	if err != nil {
		t.Fatalf("read materialized: %v", err)
	}
	sp, _ := c.SubagentPath("onto-reviewer")
	want, err := fs.ReadFile(embedded.FS, sp)
	if err != nil {
		t.Fatalf("read source: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("materialized subagent is not byte-for-byte identical to catalog source")
	}
}

// onto-reviewer ships a neutral homonto: access block, so materialize must
// also emit the rendered OpenCode variant: ordered permissions spelling the
// block's denials, which cannot share the anchor file with the neutral source.
func TestMaterializeSubagentsWritesOpenCodeVariant(t *testing.T) {
	c, err := New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	dst := t.TempDir()
	if err := c.MaterializeSubagents(dst, []string{"onto-reviewer"}, nil); err != nil {
		t.Fatalf("materialize: %v", err)
	}
	oc, err := os.ReadFile(filepath.Join(dst, "onto-reviewer.opencode.md"))
	if err != nil {
		t.Fatalf("opencode variant not written: %v", err)
	}
	if !bytes.Contains(oc, []byte("permissions:")) || !bytes.Contains(oc, []byte(`action: edit, resource: "*", effect: deny`)) || bytes.Contains(oc, []byte("tools:")) {
		t.Errorf("opencode variant should carry an edit-deny permission block and no tools string:\n%s", oc)
	}
	// The neutral block must not leak into the rendered variant.
	if bytes.Contains(oc, []byte("homonto:")) {
		t.Error("homonto: block leaked into a rendered variant")
	}
}

func TestMaterializeSubagentsUnknownErrors(t *testing.T) {
	c, _ := New()
	if err := c.MaterializeSubagents(t.TempDir(), []string{"nope"}, nil); err == nil {
		t.Fatal("expected error for unknown subagent")
	}
}

func TestMaterializeSubagentsRejectsMalformedCapabilitiesBeforeWriting(t *testing.T) {
	m := matFS()
	m["frameworks/sp/framework.toml"] = &fstest.MapFile{Data: []byte(`name = "sp"
version = "0.1.0"
[subagents]
nav = "subagents/nav.md"
ready = "subagents/ready.md"
`)}
	m["subagents/nav.md"] = &fstest.MapFile{Data: []byte("---\nname: nav\nhomonto:\n  bash: [false]\n---\nbody\n")}
	m["subagents/ready.md"] = &fstest.MapFile{Data: []byte("---\nname: ready\n---\nbody\n")}
	c, err := Load(m)
	if err != nil {
		t.Fatal(err)
	}
	dst := t.TempDir()
	if err := c.MaterializeSubagents(dst, []string{"ready", "nav"}, nil); err == nil {
		t.Fatal("malformed capability block must be rejected")
	}
	if _, err := os.Stat(filepath.Join(dst, "nav.md")); !os.IsNotExist(err) {
		t.Errorf("malformed source was written as an unrendered anchor: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "ready.md")); !os.IsNotExist(err) {
		t.Errorf("valid earlier agent was published before later validation failed: %v", err)
	}
}

func TestNativeCatalogExportsValidateNamesBeforePublishing(t *testing.T) {
	for _, alias := range []string{"nav", "audit"} {
		t.Run(alias, func(t *testing.T) {
			m := matFS()
			m["frameworks/sp/framework.toml"] = &fstest.MapFile{Data: []byte("name = 'sp'\nversion = '0.1.0'\n[subagents]\nnav = 'subagents/nav.md'\nready = 'subagents/ready.md'\n")}
			original := []byte("---\r\nname: wrong-name\r\npermission:\r\n  edit: deny\r\n---\r\nauthor prompt\r\n")
			m["subagents/nav.md"] = &fstest.MapFile{Data: original}
			m["subagents/ready.md"] = &fstest.MapFile{Data: []byte("---\nname: ready\n---\nnew ready\n")}
			c, err := Load(m)
			if err != nil {
				t.Fatal(err)
			}
			var contexts map[string]agentfm.RenderContext
			if alias != "nav" {
				contexts = map[string]agentfm.RenderContext{"opencode": {Names: map[string]string{"nav": alias}}}
			}
			if _, err := c.SubagentFiles("nav", contexts); err == nil || !strings.Contains(err.Error(), "frontmatter name") {
				t.Fatalf("native export validation = %v", err)
			}
			dst := t.TempDir()
			if err := os.WriteFile(filepath.Join(dst, "ready.md"), []byte("old ready\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := c.MaterializeSubagents(dst, []string{"ready", "nav"}, contexts); err == nil || !strings.Contains(err.Error(), alias) {
				t.Fatalf("native publication validation = %v", err)
			}
			if got, err := os.ReadFile(filepath.Join(dst, "ready.md")); err != nil || string(got) != "old ready\n" {
				t.Fatalf("earlier export changed before validation: %q, %v", got, err)
			}
			if _, err := os.Stat(filepath.Join(dst, "nav.md")); !os.IsNotExist(err) {
				t.Fatalf("bad native export published: %v", err)
			}
			if !bytes.Equal(m["subagents/nav.md"].Data, original) {
				t.Fatal("validation mutated native source")
			}
			m["subagents/nav.md"].Data = []byte(strings.Replace(string(original), "wrong-name", alias, 1))
			if err := c.MaterializeSubagents(dst, []string{"nav"}, contexts); err != nil {
				t.Fatal(err)
			}
			if got, err := os.ReadFile(filepath.Join(dst, "nav.md")); err != nil || !bytes.Equal(got, m["subagents/nav.md"].Data) {
				t.Fatalf("matching native name must remain verbatim: %q, %v", got, err)
			}
		})
	}
}

// A catalog upgrade can turn a rendered agent verbatim (homonto: block
// removed). Materialize used to remove a stale variant only in the render
// path — a verbatim transition removed nothing and left the old
// <name>.<tool>.md behind, and OpenCode PREFERS the variant when it exists,
// so the stale render silently won forever, invisible to the gate and doctor.
func TestMaterializeSubagentsRemovesStaleVariantsOnVerbatimTransition(t *testing.T) {
	// Every shipped subagent carries a homonto: block, so the verbatim path is
	// pinned with a fixture framework whose agent has none.
	m := matFS()
	m["frameworks/sp/framework.toml"] = &fstest.MapFile{Data: []byte(`name = "sp"
version = "0.1.0"
[subagents]
nav = "subagents/nav.md"
`)}
	m["subagents/nav.md"] = &fstest.MapFile{Data: []byte("---\ndescription: verbatim agent\n---\nbody\n")}
	c, err := Load(m)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	dst := t.TempDir()
	// Simulate the previous version's render output for an agent whose new
	// content is verbatim (no homonto: block).
	if err := os.WriteFile(filepath.Join(dst, "nav.opencode.md"), []byte("stale render"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.MaterializeSubagents(dst, []string{"nav"}, nil); err != nil {
		t.Fatalf("materialize: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "nav.opencode.md")); !os.IsNotExist(err) {
		t.Errorf("stale variant survived a verbatim transition: nav.opencode.md")
	}
	if _, err := os.Stat(filepath.Join(dst, "nav.md")); err != nil {
		t.Errorf("the verbatim anchor must be written: %v", err)
	}
}

// TestSubagentFilesMatchesWhatMaterializeWrites keeps the engine's version gate
// honest: it skips materializing when every file SubagentFiles names is already
// present, so any drift between the two would either re-materialize forever or
// (worse) leave a variant the gate never checks unrepaired.
func TestSubagentFilesMatchesWhatMaterializeWrites(t *testing.T) {
	c, err := New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	for _, name := range []string{"onto-reviewer", "homonto"} {
		dst := t.TempDir()
		if err := c.MaterializeSubagents(dst, []string{name}, nil); err != nil {
			t.Fatalf("materialize %s: %v", name, err)
		}
		want, err := c.SubagentFiles(name, nil)
		if err != nil {
			t.Fatalf("SubagentFiles %s: %v", name, err)
		}
		entries, err := os.ReadDir(dst)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, 0, len(entries))
		for _, e := range entries {
			got = append(got, e.Name())
		}
		sort.Strings(got)
		sorted := append([]string(nil), want...)
		sort.Strings(sorted)
		if !slices.Equal(got, sorted) {
			t.Errorf("%s: SubagentFiles = %v, materialize actually wrote %v", name, sorted, got)
		}
	}
}

func TestContentFingerprintInvariantAcrossPackageSourceMoves(t *testing.T) {
	flat := fstest.MapFS{
		"version.txt": {Data: []byte("0.1.0")},
		"frameworks/x/framework.toml": {Data: []byte(`name = "x"
version = "0.1.0"
[skills]
s = "skills/s"
[commands]
c = "commands/c.md"
[subagents]
a = "subagents/a.md"
`)},
		"skills/s/SKILL.md":  {Data: []byte("skill body")},
		"commands/c.md":      {Data: []byte("cmd body")},
		"subagents/a.md":     {Data: []byte("agent body")},
		"plugins/p/index.ts": {Data: []byte("plugin body")},
	}
	grouped := fstest.MapFS{
		"version.txt": {Data: []byte("0.1.0")},
		"engines/x/framework.toml": {Data: []byte(`name = "x"
kind = "engine"
version = "0.1.0"
[skills]
s = "engines/x/skills/s"
[commands]
c = "engines/x/commands/c.md"
[subagents]
a = "engines/x/subagents/a.md"
`)},
		"engines/x/skills/s/SKILL.md":              {Data: []byte("skill body")},
		"engines/x/commands/c.md":                  {Data: []byte("cmd body")},
		"engines/x/subagents/a.md":                 {Data: []byte("agent body")},
		"integrations/opencode/plugins/p/index.ts": {Data: []byte("plugin body")},
	}
	c1, err := Load(flat)
	if err != nil {
		t.Fatal(err)
	}
	c2, err := Load(grouped)
	if err != nil {
		t.Fatal(err)
	}
	fp1, err := c1.ContentFingerprint([]string{"s"}, []string{"c"}, []string{"a"}, []string{"p"})
	if err != nil {
		t.Fatal(err)
	}
	fp2, err := c2.ContentFingerprint([]string{"s"}, []string{"c"}, []string{"a"}, []string{"p"})
	if err != nil {
		t.Fatal(err)
	}
	if fp1 != fp2 {
		t.Fatalf("ContentFingerprint changed across package source move: %s vs %s", fp1, fp2)
	}
}
