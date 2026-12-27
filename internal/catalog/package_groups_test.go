package catalog

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	embedded "github.com/Novirmor/homonto/catalog"
)

func TestBuiltinPackageGroups(t *testing.T) {
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for name, kind := range map[string]string{"onto": "engine", "to": "engine", "no": "engine", "h": "workflow"} {
		p, ok := c.Framework(name)
		if !ok || p.Kind != kind {
			t.Fatalf("package %s: got %+v, want kind %s", name, p, kind)
		}
		prefix := kind + "s/" + name + "/"
		if len(p.Plugins) != 0 {
			t.Errorf("package %s: expected no harness-specific plugin declarations, got %v", name, p.Plugins)
		}
		for _, resources := range []map[string]string{p.Skills, p.Commands, p.Subagents} {
			for resource, source := range resources {
				if resource == "homonto" && (source == "core/skills/homonto" || source == "core/subagents/homonto.md") {
					continue
				}
				if !strings.HasPrefix(source, prefix) {
					t.Errorf("package %s: resource %s is outside its owner: %s", name, resource, source)
				}
			}
		}
	}
}

func TestSharedAndIntegrationResourceOwnership(t *testing.T) {
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"homonto-workflow":    "integrations/opencode/plugins/homonto-workflow",
		"permission-observer": "integrations/opencode/plugins/permission-observer",
	} {
		if got := c.plugins[name]; got != want {
			t.Errorf("plugin %s = %q, want %q", name, got, want)
		}
	}
	if c.skills["homonto"] != "core/skills/homonto" || c.subagents["homonto"] != "core/subagents/homonto.md" {
		t.Fatal("shared coordinator resources must belong to core")
	}
	for _, name := range []string{"grilling", "handoff"} {
		if c.skills[name] != "skills/"+name {
			t.Errorf("independent skill %s has unexpected owner: %q", name, c.skills[name])
		}
	}
}

func TestPackageGroupValidation(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files fstest.MapFS
		want  string
	}{
		{"wrong kind", fstest.MapFS{"engines/x/framework.toml": {Data: []byte("name = \"x\"\nkind = \"workflow\"\n")}}, "want \"engine\""},
		{"duplicate", fstest.MapFS{"frameworks/x/framework.toml": {Data: []byte("name = \"x\"\n")}, "engines/x/framework.toml": {Data: []byte("name = \"x\"\nkind = \"engine\"\n")}}, "multiple package directories"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.files["version.txt"] = &fstest.MapFile{Data: []byte("0.1.0")}
			if _, err := Load(tc.files); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %s", err, tc.want)
			}
		})
	}
}

func TestEnginesHaveNoWorkflowCallers(t *testing.T) {
	forbidden := regexp.MustCompile("(?i)(?:\\bh-[a-z]|`h`|workflows[./]h\\b|builtin:h\\b|homonto_github_)")
	err := fs.WalkDir(embedded.FS, "engines", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		body, err := embedded.FS.ReadFile(path)
		if err != nil {
			return err
		}
		for n, line := range strings.Split(string(body), "\n") {
			if forbidden.MatchString(line) {
				t.Errorf("%s:%d: workflow coupling: %s", path, n+1, line)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
