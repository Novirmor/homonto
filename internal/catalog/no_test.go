package catalog

import (
	"strings"
	"testing"
)

func TestNoEngineHasMinimalCatalogSurface(t *testing.T) {
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	no, ok := c.Framework("no")
	if !ok {
		t.Fatal("missing no engine manifest")
	}
	if no.Kind != "engine" {
		t.Fatalf("no kind = %q, want engine", no.Kind)
	}
	if len(no.Skills) != 2 || no.Skills["no"] != "engines/no/skills/no" || no.Skills["homonto"] != "core/skills/homonto" {
		t.Fatalf("no skills = %#v, want no and shared homonto policy", no.Skills)
	}
	if len(no.Commands) != 1 || no.Commands["no"] != "engines/no/commands/no.md" {
		t.Fatalf("no commands = %#v, want only no", no.Commands)
	}
	if len(no.Subagents) != 4 || no.Subagents["no-explorer"] == "" || no.Subagents["no-implementer"] == "" || no.Subagents["no-reviewer"] == "" || no.Subagents["no-skeptic"] == "" {
		t.Fatalf("no subagents = %#v, want explorer, implementer, reviewer and skeptic", no.Subagents)
	}

	entries, err := c.Expand([]string{"no"})
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Framework != "no" {
			t.Fatalf("no expansion includes %q from %q", entry.Name, entry.Framework)
		}
	}

	skill := hPromptText(t, "skills/no/SKILL.md")
	for _, want := range []string{"`no` provides four subagents", "`no-explorer`", "`no-implementer`", "`no-reviewer`", "`no-skeptic`"} {
		if !strings.Contains(skill, want) {
			t.Errorf("no skill missing %q", want)
		}
	}
}

func TestBuiltinPackageKinds(t *testing.T) {
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"h": "workflow", "onto": "engine", "to": "engine", "no": "engine"} {
		pkg, ok := c.Framework(name)
		if !ok || pkg.Kind != want {
			t.Errorf("%s kind = %q, want %q", name, pkg.Kind, want)
		}
	}
}
