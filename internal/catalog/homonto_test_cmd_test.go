package catalog

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestHomontoTestIsStandaloneOptIn(t *testing.T) {
	t.Parallel()
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := c.CommandPath("homonto-test"); !ok || got != "commands/homonto-test.md" {
		t.Fatalf("CommandPath(homonto-test) = %q, %v; want commands/homonto-test.md, true", got, ok)
	}
	if got, ok := c.SkillPath("homonto-test"); !ok || got != "skills/homonto-test" {
		t.Fatalf("SkillPath(homonto-test) = %q, %v; want skills/homonto-test, true", got, ok)
	}
	for _, pkg := range []string{"onto", "to", "no", "h"} {
		fw, ok := c.Framework(pkg)
		if !ok {
			t.Fatalf("missing builtin package %s", pkg)
		}
		if _, exists := fw.Commands["homonto-test"]; exists {
			t.Errorf("package %s must not bundle command homonto-test", pkg)
		}
		if _, exists := fw.Skills["homonto-test"]; exists {
			t.Errorf("package %s must not bundle skill homonto-test", pkg)
		}
	}
}

func TestHomontoTestMaterializesStandaloneWithReferences(t *testing.T) {
	t.Parallel()
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	dst := t.TempDir()
	if err := c.Materialize(dst, []string{"homonto-test"}, "none", "none", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst, "homonto")); !os.IsNotExist(err) {
		t.Fatalf("standalone homonto-test must not require core homonto skill, got %v", err)
	}

	skillPath := filepath.Join(dst, "homonto-test", "SKILL.md")
	skillData, err := os.ReadFile(skillPath)
	if err != nil || len(skillData) == 0 {
		t.Fatalf("materialized homonto-test/SKILL.md missing or empty: %v", err)
	}
	for _, ref := range []string{"integration.md", "release.md", "evals.md", "report-schema.md"} {
		refPath := filepath.Join(dst, "homonto-test", "references", ref)
		data, err := os.ReadFile(refPath)
		if err != nil || len(data) == 0 {
			t.Fatalf("materialized reference %s missing or empty: %v", ref, err)
		}
	}

	refLinkRe := regexp.MustCompile(`\]\((references/[^)#]+\.md)(?:#[^)]*)?\)`)
	for _, match := range refLinkRe.FindAllSubmatch(skillData, -1) {
		target := filepath.Join(dst, "homonto-test", filepath.FromSlash(string(match[1])))
		if _, err := os.Stat(target); err != nil {
			t.Errorf("homonto-test/SKILL.md has broken reference link %s: %v", match[1], err)
		}
	}
	if !strings.Contains(string(skillData), "Standalone fallback") {
		t.Error("homonto-test/SKILL.md missing standalone fallback section")
	}
}
