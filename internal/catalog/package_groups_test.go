package catalog

import (
	"strings"
	"testing"
	"testing/fstest"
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
		for _, resources := range []map[string]string{p.Skills, p.Commands, p.Subagents} {
			for resource, source := range resources {
				if resource == "homonto" && (source == "skills/homonto" || source == "subagents/homonto.md") {
					continue
				}
				if !strings.HasPrefix(source, prefix) {
					t.Errorf("package %s: resource %s is outside its owner: %s", name, resource, source)
				}
			}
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
