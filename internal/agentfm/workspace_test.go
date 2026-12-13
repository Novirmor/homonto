package agentfm

import (
	"strings"
	"testing"

	"github.com/Novirmor/homonto/test/ocpolicy"
)

func TestSourceOnlyWorkerDeniesNestedWorkflowRecords(t *testing.T) {
	context := ctx()
	context.ExternalDirectoriesByAgent = map[string][]string{"onto": {"/source", "/source/records", "/worktrees/a"}}
	context.ExternalDirectoryDeniesByAgent = map[string][]string{"onto": {"/source/records", "/source/records"}}
	out, err := Render("onto", []byte(orchestrator), "opencode", context)
	if err != nil {
		t.Fatal(err)
	}
	p := ocpolicy.Parse(t, out)
	dirs := p["external_directory"]
	if dirs.Match("/source/file") != "allow" || dirs.Match("/source/records/file") != "deny" || strings.Count(string(out), `"/source/records/**"`) != 2 {
		t.Fatalf("workflow denial must follow source allow, without duplicate YAML keys:\n%s", out)
	}
	edit := p["edit"]
	if edit.Exact("*") != "" || edit.Exact("/source/records/**") != "deny" {
		t.Fatalf("native edits must deny records inside the host workspace: %#v", edit)
	}
	if dirs.Match("/worktrees/a/file") != "allow" || dirs.Match("/worktrees/b/file") != "deny" {
		t.Fatalf("worktree access must remain per alias:\n%s", out)
	}
	readOnly := "---\nhomonto:\n  read_only: true\n  bash: false\n---\nbody\n"
	out, err = Render("onto", []byte(readOnly), "opencode", context)
	if err != nil {
		t.Fatal(err)
	}
	p = ocpolicy.Parse(t, out)
	for _, want := range []string{"edit", "shell"} {
		if p[want].Exact("*") != "deny" {
			t.Errorf("missing %s:\n%s", want, out)
		}
	}
	if p["external_directory"].Exact("/source/**") != "allow" || p["external_directory"].Exact("/source/records/**") != "deny" {
		t.Fatalf("read-only worker lost declared source access or record denial:\n%s", out)
	}
}
