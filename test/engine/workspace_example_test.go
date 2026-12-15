package engine

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// frameworks declares h and all three engines with a model for every agent.
const frameworks = `
[workflows.h]
source = "builtin:h"
scope = "project"
[engines.onto]
source = "builtin:onto"
scope = "project"
[engines.to]
source = "builtin:to"
scope = "project"
[engines.no]
source = "builtin:no"
scope = "project"
[subagents.homonto.opencode]
model = "a/b"
[subagents.h-spike.opencode]
model = "a/b"
[subagents.h-review.opencode]
model = "a/b"
[subagents.onto-explorer.opencode]
model = "a/b"
[subagents.onto-reviewer.opencode]
model = "a/b"
[subagents.onto-implementer.opencode]
model = "a/b"
[subagents.onto-skeptic.opencode]
model = "a/b"
[subagents.to-explorer.opencode]
model = "a/b"
[subagents.to-reviewer.opencode]
model = "a/b"
[subagents.to-implementer.opencode]
model = "a/b"
[subagents.to-skeptic.opencode]
model = "a/b"
[subagents.no-implementer.opencode]
model = "a/b"
[subagents.no-reviewer.opencode]
model = "a/b"
`

// source is everything about a source checkout that the workflow must leave
// alone: HEAD, branch, index bytes, staged, unstaged and untracked dirt.
type source struct {
	head, branch, status, diff, staged string
	index, app, untracked              []byte
}

func snapshot(w *workspace) source {
	w.t.Helper()
	read := func(rel string) []byte {
		data, err := os.ReadFile(filepath.Join(w.root, rel))
		if err != nil {
			w.t.Fatal(err)
		}
		return data
	}
	return source{
		head: w.git("rev-parse", "HEAD"), branch: w.git("symbolic-ref", "HEAD"),
		status: w.git("status", "--porcelain=v1", "-z", "--untracked-files=all"),
		diff:   w.git("diff", "--binary"), staged: w.git("diff", "--cached", "--binary"),
		index: read(".git/index"), app: read("app.sh"), untracked: read("untracked note"),
	}
}

func (s source) equal(o source) bool {
	return s.head == o.head && s.branch == o.branch && s.status == o.status && s.diff == o.diff && s.staged == o.staged &&
		bytes.Equal(s.index, o.index) && bytes.Equal(s.app, o.app) && bytes.Equal(s.untracked, o.untracked)
}

func (w *workspace) exists(rel string) bool {
	_, err := os.Stat(filepath.Join(w.root, rel))
	return err == nil
}

func (w *workspace) jsonOf(engine string, args ...string) map[string]any {
	w.t.Helper()
	out := w.ok(engine, args...)
	var v map[string]any
	if err := json.Unmarshal([]byte(out[strings.Index(out, "{"):]), &v); err != nil {
		w.t.Fatalf("%s %v: %v\n%s", engine, args, err, out)
	}
	return v
}

// TestSchema2WorkspaceExample walks a schema-2 workspace: a control
// directory, records in their own managed Git history, two source
// repositories on different base branches and registered execution
// worktrees. Only the execution branches and the records may change.
func TestSchema2WorkspaceExample(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	home := filepath.Join(base, "home")
	control := &workspace{t: t, root: filepath.Join(base, "control"), home: home}
	records := &workspace{t: t, root: filepath.Join(control.root, "records"), home: home}
	execution := filepath.Join(base, "execution")
	repos := map[string]*workspace{}
	bases := map[string]string{"api": "main", "web": "develop"}
	for name, branch := range bases {
		r := &workspace{t: t, root: filepath.Join(base, name), home: home}
		r.write("app.sh", "#!/bin/sh\nprintf '%s\\n' '"+name+" baseline'\n")
		r.git("init", "-q", "-b", branch)
		r.commit("initial " + name)
		repos[name] = r
	}
	control.write("homonto.toml", `schema_version = 2
[workflow]
root = "records"
git = "managed"
[worktrees]
dir = "../execution"
[repos]
api = "../api"
web = "../web"
[integration.api-web]
repos = ["api", "web"]
repo = "api"
cwd = "."
command = ["sh", "-c", 'test -f "$HOMONTO_INTEGRATION_CONTEXT" && grep -F "$PWD" "$HOMONTO_INTEGRATION_CONTEXT" && grep -F "$(git rev-parse HEAD)" "$HOMONTO_INTEGRATION_CONTEXT"']
`+frameworks)

	// Apply installs everything without initializing the records history.
	control.ok("homonto", "apply", "--yes")
	if v := mustJSON(control.jsonOf("homonto", "workspace", "inspect", "--json")); !strings.Contains(v, `"initialized":false`) {
		t.Fatalf("apply must not initialize the records: %s", v)
	}
	if control.exists("records") || control.exists(".git") {
		t.Fatal("apply created records or a control repository")
	}

	// no uses the shared task bookkeeping and needs no lifecycle records.
	// The integration check spans api and web, so a task on api gets both.
	control.ok("homonto", "workspace", "task", "create", "no-task", "--engine", "no", "--repo", "api", "--isolation", "worktree")
	for name := range bases {
		if _, err := os.Stat(filepath.Join(execution, name, "workspace-no-task", ".git")); err != nil {
			t.Fatalf("no did not allocate the %s checkout: %v", name, err)
		}
	}
	control.refuses("homonto", "workspace", "task", "create", "no-task", "--engine", "to", "--repo", "api", "--isolation", "worktree")
	control.ok("homonto", "workspace", "task", "check", "no-task", "--writers-paused")
	if v := mustJSON(control.jsonOf("homonto", "workspace", "task", "inspect", "no-task")); !strings.Contains(v, `"stale":false`) || !strings.Contains(v, `"status":"passed"`) {
		t.Fatalf("the integration check must pass and stay fresh: %s", v)
	}
	if control.exists("records") || control.exists(".homonto/worktrees.json") {
		t.Fatal("a no task wrote lifecycle records or registered worktrees")
	}
	control.ok("homonto", "workspace", "task", "cleanup", "no-task", "--yes")
	for name := range bases {
		if _, err := os.Stat(filepath.Join(execution, name, "workspace-no-task")); !os.IsNotExist(err) {
			t.Fatalf("cleanup left the %s checkout", name)
		}
	}

	// Initializing the records makes one commit; scaffolding adds none.
	control.ok("homonto", "workspace", "init", "--yes")
	if records.git("rev-list", "--count", "HEAD") != "1" {
		t.Fatal("workspace init must make exactly the initial records commit")
	}
	history := records.git("rev-parse", "HEAD")
	control.ok("onto", "init")
	control.ok("to", "init")
	for _, d := range []string{"changes", "specs", "adr", "guides", "tasks", "tasks/archive"} {
		if !records.exists(d) {
			t.Fatalf("init did not create records/%s", d)
		}
	}
	if records.git("rev-parse", "HEAD") != history || control.exists("docs") {
		t.Fatal("scaffolding committed or wrote outside the records")
	}
	checkpoint := func(subject string) {
		t.Helper()
		if records.git("log", "-1", "--format=%s") != subject || records.git("rev-parse", "HEAD^") != history ||
			records.git("status", "--porcelain") != "" {
			t.Fatalf("%s must make exactly one clean checkpoint", subject)
		}
		history = records.git("rev-parse", "HEAD")
	}

	// A change scoped to both sources; each gets a clean execution worktree
	// at its own base, whatever dirt the source checkout carries.
	control.ok("to", "new", "cross", "--repo", "api", "--repo", "web")
	checkpoint("to new")
	state := "tasks/cross/to-state.yaml"
	records.has(state, "repo_mode: explicit")
	before := map[string]source{}
	for name, branch := range bases {
		r := repos[name]
		records.has(state, "git_common_dir: "+filepath.Join(r.root, ".git"))
		r.write("app.sh", "#!/bin/sh\nprintf '%s\\n' '"+name+" staged original'\n")
		r.git("add", "app.sh")
		f, _ := os.OpenFile(filepath.Join(r.root, "app.sh"), os.O_APPEND|os.O_WRONLY, 0)
		f.WriteString("# unstaged original\n")
		f.Close()
		r.write("untracked note", name+"\x00untracked\n")
		before[name] = snapshot(r)
		binding := control.jsonOf("homonto", "worktree", "create", "cross", "--workflow", "to", "--repo", name,
			"--base", branch, "--branch", "work/cross", "--json")
		path := filepath.Join(execution, name, "to-cross")
		if binding["path"] != path || binding["baseRef"] != branch || binding["baseCommit"] != before[name].head {
			t.Fatalf("%s binding: %v", name, binding)
		}
		x := &workspace{t: t, root: path, home: home}
		if x.git("rev-parse", "HEAD") != before[name].head {
			t.Fatalf("%s execution did not start at %s", name, branch)
		}
		if data, _ := os.ReadFile(filepath.Join(path, "app.sh")); !strings.Contains(string(data), name+" baseline") {
			t.Fatalf("the source's dirt leaked into the %s execution", name)
		}
	}

	// Reading commands resolve every path and commit nothing, even with a
	// manual edit pending in the records.
	plan := filepath.Join(records.root, "tasks", "cross", "plan.md")
	original, _ := os.ReadFile(plan)
	records.write("tasks/cross/plan.md", "# manual plan edit, not a checkpoint\n")
	dirt := records.git("status", "--porcelain", "-z")
	index, _ := os.ReadFile(filepath.Join(records.root, ".git", "index"))
	inspect := control.jsonOf("homonto", "workspace", "inspect", "--json")
	if !strings.Contains(mustJSON(inspect), `"initialized":true`) || !strings.Contains(mustJSON(inspect), `"pending":false`) {
		t.Fatalf("inspect after init: %v", inspect)
	}
	for key, want := range map[string]string{"config_root": control.root, "workflow_root": records.root, "worktrees_dir": execution} {
		if !strings.Contains(mustJSON(inspect), `"`+key+`":"`+want+`"`) {
			t.Fatalf("inspect lost %s=%s: %v", key, want, inspect)
		}
	}
	list := control.ok("homonto", "worktree", "list", "--json")
	handoff := control.ok("to", "handoff", "cross", "--json")
	control.ok("to", "status", "--json")
	control.ok("onto", "status")
	for name := range bases {
		path := filepath.Join(execution, name, "to-cross")
		if !strings.Contains(list, path) || !strings.Contains(handoff, path) {
			t.Fatalf("list or handoff lost the %s execution", name)
		}
	}
	indexAfter, _ := os.ReadFile(filepath.Join(records.root, ".git", "index"))
	if records.git("rev-parse", "HEAD") != history || records.git("status", "--porcelain", "-z") != dirt || !bytes.Equal(index, indexAfter) {
		t.Fatal("a reading command changed the records' history, dirt or index")
	}
	if err := os.WriteFile(plan, original, 0o644); err != nil {
		t.Fatal(err)
	}
	control.ok("to", "phase", "cross")
	checkpoint("to phase")
	stateBefore, _ := os.ReadFile(filepath.Join(records.root, state))

	// A corrupt registry refuses instead of falling back to the sources.
	registry := filepath.Join(control.root, ".homonto", "worktrees.json")
	saved, _ := os.ReadFile(registry)
	control.write(".homonto/worktrees.json", "{bad registry\n")
	control.refuses("homonto", "worktree", "list", "--json")
	control.refuses("to", "done", "cross", "--verified", "--evidence", "must not archive")
	if now, _ := os.ReadFile(filepath.Join(records.root, state)); !bytes.Equal(now, stateBefore) || records.git("rev-parse", "HEAD") != history {
		t.Fatal("a refusal on a corrupt registry changed the state or history")
	}
	if err := os.WriteFile(registry, saved, 0o644); err != nil {
		t.Fatal(err)
	}

	// Uncommitted execution work blocks done; committed work archives.
	for name := range bases {
		(&workspace{t: t, root: filepath.Join(execution, name, "to-cross"), home: home}).write("app.sh", "#!/bin/sh\nprintf '%s\\n' '"+name+" cross'\n")
	}
	control.refuses("to", "done", "cross", "--verified", "--evidence", "must not archive")
	if now, _ := os.ReadFile(filepath.Join(records.root, state)); !bytes.Equal(now, stateBefore) || records.git("rev-parse", "HEAD") != history {
		t.Fatal("a refusal on dirty execution changed the state or history")
	}
	for name := range bases {
		x := &workspace{t: t, root: filepath.Join(execution, name, "to-cross"), home: home}
		x.git("add", "app.sh")
		x.git("commit", "-q", "-m", "implement cross in "+name)
		if x.git("rev-parse", "HEAD^") != before[name].head {
			t.Fatalf("the %s implementation commit has the wrong parent", name)
		}
	}
	evidence := "app.sh prints api cross / web cross"
	records.write("tasks/cross/plan.md", checkedToPlan)
	control.ok("homonto", "workspace", "checkpoint", "--path", "tasks/cross/plan.md", "--message", "verified cross")
	checkpoint("verified cross")
	control.ok("to", "done", "cross", "--verified", "--evidence", evidence)
	checkpoint("to done")
	archived := records.archivedIn("tasks", "cross")
	records.has(archived+"/to-state.yaml", "phase: done")
	records.has(archived+"/to-state.yaml", evidence)
	committed := records.git("show", "HEAD:"+archived+"/to-state.yaml")
	if now, _ := os.ReadFile(filepath.Join(records.root, archived, "to-state.yaml")); strings.TrimSpace(string(now)) != committed {
		t.Fatal("the archive was not committed with the done checkpoint")
	}

	// Only the execution branches and the records moved.
	for name := range bases {
		if !snapshot(repos[name]).equal(before[name]) {
			t.Fatalf("the %s source checkout changed", name)
		}
		for _, dir := range []string{filepath.Join(base, name, "docs"), filepath.Join(base, name, "records"), filepath.Join(execution, name, "to-cross", "records")} {
			if _, err := os.Stat(dir); !os.IsNotExist(err) {
				t.Fatalf("records leaked into %s", dir)
			}
		}
	}
	if control.exists(".git") || control.exists("docs") {
		t.Fatal("the control directory became a repository or got records")
	}
}

// TestSchema2ExistingGitExample: a repository that is both config and source
// (repos.app = ".") keeps its own history; both engines scope to it.
func TestSchema2ExistingGitExample(t *testing.T) {
	t.Parallel()
	w := &workspace{t: t, root: t.TempDir(), home: t.TempDir()}
	w.write("source.txt", "combined baseline\n")
	w.git("init", "-q", "-b", "main")
	w.commit("combined baseline")
	head := w.git("rev-parse", "HEAD")
	w.write("homonto.toml", "schema_version = 2\n[workflow]\nroot = \"docs\"\ngit = \"existing\"\n[repos]\napp = \".\"\n"+frameworks)
	w.ok("homonto", "apply", "--yes")
	w.ok("homonto", "workspace", "init", "--yes")
	w.ok("onto", "init")
	w.ok("to", "init")
	w.ok("onto", "new", "scoped-onto", "--repo", "app")
	w.ok("to", "new", "scoped-to", "--repo", "app")
	for _, state := range []string{"docs/changes/scoped-onto/onto-state.yaml", "docs/tasks/scoped-to/to-state.yaml"} {
		w.has(state, "repo_mode: explicit")
		w.has(state, "- app")
		w.has(state, "git_common_dir: "+filepath.Join(w.root, ".git"))
	}
	w.has("docs/changes/scoped-onto/onto-state.yaml", "base_branch: main")
	inspect := mustJSON(w.jsonOf("homonto", "workspace", "inspect", "--json"))
	for _, want := range []string{`"git_mode":"existing"`, `"workflow_root":"` + filepath.Join(w.root, "docs") + `"`, `"app":"` + w.root + `"`} {
		if !strings.Contains(inspect, want) {
			t.Fatalf("inspect lacks %s: %s", want, inspect)
		}
	}
	if w.git("rev-parse", "HEAD") != head || w.exists("docs/.git") || w.exists("docs/.homonto-workflow.json") {
		t.Fatal("existing mode must not commit to or take over the source repository")
	}
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// archivedIn is archived for a workspace whose root is the records root.
func (w *workspace) archivedIn(tree, name string) string {
	w.t.Helper()
	dirs, _ := filepath.Glob(filepath.Join(w.root, tree, "archive", "*-"+name))
	if len(dirs) != 1 {
		w.t.Fatalf("want one archive of %s, found %v", name, dirs)
	}
	rel, _ := filepath.Rel(w.root, dirs[0])
	return rel
}
