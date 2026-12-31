package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/worktask"
)

func TestWorkspaceTaskCLI(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "source")
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	git := func(dir string, args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	for _, args := range [][]string{{"init", "-b", "main"}, {"config", "user.name", "Task Test"}, {"config", "user.email", "task@example.invalid"}, {"-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "base"}} {
		git(repo, args...)
	}
	path := filepath.Join(root, "homonto.toml")
	text := `schema_version=2
[repos]
app='source'
[worktrees]
dir='allocated'
[engines.no]
source='builtin:no'
scope='project'
[subagents.no-implementer.opencode]
model='test/model'
[subagents.no-reviewer.opencode]
model='test/model'
[integration.a-fail]
repos=['app']
repo='app'
cwd='.'
command=['sh','-c','echo failed; exit 3']
[integration.b-pass]
repos=['app']
repo='app'
cwd='.'
command=['sh','-c','test -f "$HOMONTO_INTEGRATION_CONTEXT" && echo passed']
`
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (string, string, error) {
		t.Helper()
		cmd := NewRootCmd()
		var stdout, stderr bytes.Buffer
		cmd.SetOut(&stdout)
		cmd.SetErr(&stderr)
		cmd.SetArgs(append([]string{"workspace", "task"}, append(args, "--config", path)...))
		err := cmd.Execute()
		return stdout.String(), stderr.String(), err
	}
	if _, _, err := run("create", "feature", "--engine", "no", "--repo", "app"); err == nil {
		t.Fatal("missing isolation accepted")
	}
	out, _, err := run("create", "feature", "--engine", "no", "--repo", "app", "--isolation", "existing")
	if err != nil {
		t.Fatal(err)
	}
	var task worktask.Task
	if err := json.Unmarshal([]byte(out), &task); err != nil || task.Engine != "no" || task.Checkouts["app"].Path != repo {
		t.Fatalf("create JSON = %s, %v", out, err)
	}
	assertPending := func(out string, want ...string) {
		t.Helper()
		var view struct {
			Pending []string `json:"pending_checks"`
		}
		if err := json.Unmarshal([]byte(out), &view); err != nil || view.Pending == nil || !slices.Equal(view.Pending, want) {
			t.Fatalf("pending checks = %v, want %v (err: %v)", view.Pending, want, err)
		}
	}
	assertPending(out, "a-fail", "b-pass")
	if _, _, err := run("check", "feature"); err == nil {
		t.Fatal("unchecked writer pause accepted")
	}
	_, stderr, err := run("check", "feature", "--writers-paused")
	if err == nil || !strings.Contains(stderr, "failed") || !strings.Contains(stderr, "passed") {
		t.Fatalf("checks must continue and retain failure: %s, %v", stderr, err)
	}
	out, _, err = run("inspect", "feature")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(out), &task); err != nil || task.Results["a-fail"].Status != "failed" || task.Results["b-pass"].Status != "passed" {
		t.Fatalf("inspect JSON = %s, %v", out, err)
	}
	assertPending(out, "a-fail")
	// An interrupted session resumes with one new check and one that no longer applies.
	updated := strings.Replace(text, "integration.a-fail", "integration.c-new", 1)
	inspect := func(config string) string {
		t.Helper()
		if err := os.WriteFile(path, []byte(config), 0o644); err != nil {
			t.Fatal(err)
		}
		out, _, err := run("inspect", "feature")
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	assertPending(inspect(updated), "c-new")
	assertPending(inspect(strings.Replace(updated, "echo passed", "echo changed", 1)), "b-pass", "c-new")
	assertPending(inspect(text[:strings.Index(text, "[integration.")]))
	assertPending(inspect(text), "a-fail")
	if _, _, err := run("check", "feature", "--writers-paused", "--check", "b-pass"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := run("check", "feature", "--writers-paused", "--check", "unknown"); err == nil {
		t.Fatal("unknown check accepted")
	}
	if _, _, err := run("cleanup", "feature", "--yes"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(repo); err != nil {
		t.Fatal("cleanup removed existing checkout")
	}

	main := git(repo, "rev-parse", "HEAD")
	git(repo, "switch", "-c", "unrelated")
	git(repo, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "unrelated commit")
	original := git(repo, "rev-parse", "HEAD")
	dirty := filepath.Join(repo, "dirty")
	if err := os.WriteFile(dirty, []byte("staged\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(repo, "add", "dirty")
	if err := os.WriteFile(dirty, []byte("unstaged\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	args := []string{"create", "isolated", "--engine", "no", "--repo", "app", "--isolation", "worktree"}
	out, _, err = run(append(args, "--base", "app=main")...)
	if err != nil {
		t.Fatal(err)
	}
	task = worktask.Task{}
	if err := json.Unmarshal([]byte(out), &task); err != nil {
		t.Fatal(err)
	}
	c := task.Checkouts["app"]
	if c.BaseBranch != "main" || c.Base != main || !c.Owned || c.Path == repo || git(c.Path, "rev-parse", "HEAD") != main {
		t.Fatalf("explicit base = %+v, want main at %s", c, main)
	}
	if git(repo, "branch", "--show-current") != "unrelated" || git(repo, "rev-parse", "HEAD") != original {
		t.Fatal("allocation changed the original HEAD")
	}
	data, err := os.ReadFile(dirty)
	if err != nil || string(data) != "unstaged\n" || git(repo, "show", ":dirty") != "staged" {
		t.Fatalf("allocation changed the original index or file: %q, %v", data, err)
	}
}
