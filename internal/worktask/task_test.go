package worktask

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Novirmor/homonto/internal/config"
	"github.com/Novirmor/homonto/internal/schema"
	"github.com/Novirmor/homonto/internal/workflowroot"
	"github.com/Novirmor/homonto/internal/workspace"
)

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := git(context.Background(), dir, args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func fixture(t *testing.T) *Store {
	t.Helper()
	return fixtureWithCheckRepos(t, "['api','web']")
}

// fixtureWithCheckRepos sets the pair check's repos list, as TOML.
func fixtureWithCheckRepos(t *testing.T, repos string) *Store {
	t.Helper()
	root := t.TempDir()
	for _, alias := range []string{"api", "web"} {
		dir := filepath.Join(root, alias)
		put(t, filepath.Join(dir, "tracked"), "original\n")
		runGit(t, dir, "init", "-b", "main")
		runGit(t, dir, "config", "user.name", "Test")
		runGit(t, dir, "config", "user.email", "test@example.invalid")
		runGit(t, dir, "config", "commit.gpgsign", "false")
		put(t, filepath.Join(dir, "check.sh"), "set -eu\ntest -f tracked\ncat \"$HOMONTO_INTEGRATION_CONTEXT\"\npwd\n")
		runGit(t, dir, "add", ".")
		runGit(t, dir, "commit", "-m", "base")
	}
	text := "schema_version=2\n[repos]\napi='../api'\nweb='../web'\n[workflow]\nroot='../records'\n[worktrees]\ndir='../allocated'\n[integration.pair]\nrepos=" + repos + "\nrepo='api'\ncwd='.'\ncommand=['sh','check.sh']\n"
	for _, engine := range []string{"onto", "to", "no"} {
		text += fmt.Sprintf("[engines.%s]\nsource='builtin:%s'\nscope='project'\n", engine, engine)
	}
	for _, agent := range []string{"homonto", "onto-explorer", "onto-implementer", "onto-reviewer", "onto-skeptic", "to-explorer", "to-implementer", "to-reviewer", "to-skeptic", "no-implementer", "no-reviewer"} {
		text += fmt.Sprintf("[subagents.%s.opencode]\nmodel='test/model'\n", agent)
	}
	path := filepath.Join(root, "control", "homonto.toml")
	put(t, path, text)
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func createNo(t *testing.T, s *Store, mode string) *Task {
	t.Helper()
	task, err := s.Create(context.Background(), "feature", "no", "", mode, []string{"api"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return task
}

func TestCheckUsesAllocatedCandidatesAndInvalidatesEvidence(t *testing.T) {
	s := fixture(t)
	task := createNo(t, s, "worktree")
	ctx := context.Background()
	r, err := s.RunCheck(ctx, task, "pair", nil)
	if err != nil || r.Status != "passed" || r.ExitCode != 0 {
		t.Fatalf("run = %+v, %v", r, err)
	}
	var got CheckContext
	if err := readJSON(r.Context, &got); err != nil {
		t.Fatal(err)
	}
	for alias, input := range got.Repos {
		if input.Path != task.Checkouts[alias].Path || input.Path == s.Layout.Repos[alias] || input.Revision != runGit(t, input.Path, "rev-parse", "HEAD") {
			t.Fatalf("wrong input: %+v", input)
		}
	}
	out, err := os.ReadFile(r.Output)
	if err != nil || !strings.Contains(string(out), task.Checkouts["api"].Path) {
		t.Fatalf("output = %s, %v", out, err)
	}
	s.RefreshResults(ctx, task)
	if task.Results["pair"].Stale {
		t.Fatal("fresh evidence marked stale")
	}
	api := task.Checkouts["api"].Path
	put(t, filepath.Join(api, "tracked"), "candidate\n")
	s.RefreshResults(ctx, task)
	if !task.Results["pair"].Stale {
		t.Fatal("dirty candidate retained passing evidence")
	}
	runGit(t, api, "add", "tracked")
	runGit(t, api, "commit", "-m", "candidate")
	s.RefreshResults(ctx, task)
	if !task.Results["pair"].Stale {
		t.Fatal("new commit retained passing evidence")
	}
	if _, err := s.RunCheck(ctx, task, "pair", nil); err != nil {
		t.Fatal(err)
	}
	check := s.Config.Integration["pair"]
	check.Command = []string{"sh", "-c", "echo failure; exit 7"}
	s.Config.Integration["pair"] = check
	s.RefreshResults(ctx, task)
	if !task.Results["pair"].Stale {
		t.Fatal("changed command retained evidence")
	}
	r, err = s.RunCheck(ctx, task, "pair", nil)
	if err == nil || r.Status != "failed" || r.ExitCode != 7 {
		t.Fatalf("failure = %+v, %v", r, err)
	}
	loaded, err := s.Load(context.Background(), task.Name)
	if err != nil || loaded.Results["pair"].Status != "failed" {
		t.Fatalf("failure not persisted: %+v, %v", loaded, err)
	}
	if task.NeedsFallback {
		t.Fatal("configured failure allowed fallback")
	}
}

func TestWildcardCheckPinsEveryDeclaredRepo(t *testing.T) {
	s := fixtureWithCheckRepos(t, "['*']")
	task := createNo(t, s, "worktree")
	if _, ok := task.Checkouts["web"]; !ok {
		t.Fatalf("wildcard check did not add the unchanged repo: %+v", task.Checkouts)
	}
	r, err := s.RunCheck(context.Background(), task, "pair", nil)
	if err != nil || r.Status != "passed" {
		t.Fatalf("run = %+v, %v", r, err)
	}
	var got CheckContext
	if err := readJSON(r.Context, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Repos) != 2 || got.Repos["api"].Path != task.Checkouts["api"].Path || got.Repos["web"].Path != task.Checkouts["web"].Path {
		t.Fatalf("check context repos = %+v", got.Repos)
	}
}

func TestResumeEngineIsolationAndCleanup(t *testing.T) {
	s := fixture(t)
	task := createNo(t, s, "worktree")
	ctx := context.Background()
	resumed, err := s.Create(ctx, task.Name, "no", "", "worktree", []string{"api"}, nil)
	if err != nil || resumed.Checkouts["api"] != task.Checkouts["api"] {
		t.Fatalf("resume = %+v, %v", resumed, err)
	}
	for _, engine := range []string{"onto", "to"} {
		if _, err := s.Create(ctx, task.Name, engine, "", "worktree", []string{"api"}, nil); err == nil {
			t.Fatal("changed selected engine")
		}
	}
	if _, err := s.Create(ctx, task.Name, "no", "", "existing", []string{"api"}, nil); err == nil {
		t.Fatal("changed isolation")
	}
	api := task.Checkouts["api"].Path
	put(t, filepath.Join(api, "tracked"), "candidate\n")
	if _, err := s.Cleanup(ctx, task.Name, true); err == nil {
		t.Fatal("removed dirty candidate")
	}
	runGit(t, api, "add", ".")
	runGit(t, api, "commit", "-m", "candidate")
	runGit(t, s.Layout.Repos["api"], "merge", "--ff-only", task.Checkouts["api"].Branch)
	if _, err := s.Cleanup(ctx, task.Name, false); err == nil {
		t.Fatal("cleanup without confirmation")
	}
	if _, err := s.Cleanup(ctx, task.Name, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(context.Background(), task.Name); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(api); !os.IsNotExist(err) {
		t.Fatalf("owned checkout remains: %v", err)
	}
	if out := runGit(t, s.Layout.Repos["api"], "branch", "--list", task.Checkouts["api"].Branch); out != "" {
		t.Fatalf("integrated task branch survived cleanup: %q", out)
	}
	for _, path := range []string{s.Layout.WorkflowRoot, filepath.Join(s.Layout.ConfigRoot, ".git")} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("no created lifecycle/config Git state: %s", path)
		}
	}
}

// TestCleanupRemovesUnmergedCheckoutKeepingBranch covers ADR 0086: a task
// delivered through a PR that is not merged yet is cleaned at once; its owned
// branch keeps the commits instead of being released.
func TestCleanupRemovesUnmergedCheckoutKeepingBranch(t *testing.T) {
	s := fixture(t)
	task := createNo(t, s, "worktree")
	ctx := context.Background()
	api := task.Checkouts["api"].Path
	branch := task.Checkouts["api"].Branch
	put(t, filepath.Join(api, "tracked"), "candidate\n")
	runGit(t, api, "add", ".")
	runGit(t, api, "commit", "-m", "candidate")
	tip := runGit(t, api, "rev-parse", "HEAD")
	if _, err := s.Cleanup(ctx, task.Name, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(api); !os.IsNotExist(err) {
		t.Fatalf("owned checkout remains: %v", err)
	}
	if got := runGit(t, s.Layout.Repos["api"], "rev-parse", "refs/heads/"+branch); got != tip {
		t.Fatalf("unmerged task branch = %q, want retained tip %s", got, tip)
	}
}

func TestDirtyVerificationInputNeedsExplicitDisposition(t *testing.T) {
	s := fixture(t)
	web := s.Layout.Repos["web"]
	put(t, filepath.Join(web, "tracked"), "user work\n")
	ctx := context.Background()
	if _, err := s.Create(ctx, "feature", "no", "", "worktree", []string{"api"}, nil); err == nil || !strings.Contains(err.Error(), "disposition") {
		t.Fatalf("dirty verification input: %v", err)
	}
	task, err := s.Create(ctx, "feature", "no", "", "worktree", []string{"api"}, map[string]string{"web": "worktree"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RunCheck(ctx, task, "pair", nil); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(web, "tracked"))
	if err != nil || string(data) != "user work\n" {
		t.Fatal("original dirt was modified")
	}
}

func TestCleanupPreservesMovedVerificationCheckout(t *testing.T) {
	s := fixture(t)
	ctx := context.Background()
	task, err := s.Create(ctx, "feature", "no", "", "existing", []string{"api"}, map[string]string{"web": "worktree"})
	if err != nil {
		t.Fatal(err)
	}
	web := task.Checkouts["web"].Path
	// Verification inputs are detached. A new clean commit has no branch keeping
	// it reachable once its worktree is removed.
	runGit(t, web, "commit", "--allow-empty", "-m", "work to preserve")
	head := runGit(t, web, "rev-parse", "HEAD")
	if _, err := s.RunCheck(ctx, task, "pair", nil); err == nil {
		t.Fatal("moved verification input accepted")
	}
	if _, err := s.Cleanup(ctx, task.Name, true); err == nil || !strings.Contains(err.Error(), "pinned") {
		t.Fatalf("cleanup of moved verification input = %v, want pinned-revision refusal", err)
	}
	if got := runGit(t, web, "rev-parse", "HEAD"); got != head {
		t.Fatalf("verification checkout changed: got %s, want %s", got, head)
	}
	resumed, err := s.Load(context.Background(), task.Name)
	if err != nil || resumed.Checkouts["web"].Removed {
		t.Fatalf("refused cleanup lost checkout metadata: %+v, %v", resumed, err)
	}
}

func TestPinnedInputsMutationAndCwdEscape(t *testing.T) {
	s := fixture(t)
	task := createNo(t, s, "existing")
	ctx := context.Background()
	web := s.Layout.Repos["web"]
	runGit(t, web, "commit", "--allow-empty", "-m", "moved")
	if _, err := s.RunCheck(ctx, task, "pair", nil); err == nil || !strings.Contains(err.Error(), "pinned") {
		t.Fatalf("moved pinned input: %v", err)
	}
	// A fresh task pins the new committed input.
	task, err := s.Create(ctx, "new", "no", "", "existing", []string{"api"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	check := s.Config.Integration["pair"]
	check.Command = []string{"sh", "-c", "echo edited > tracked"}
	s.Config.Integration["pair"] = check
	r, err := s.RunCheck(ctx, task, "pair", nil)
	if err == nil || r.Status != "failed" || !r.Stale {
		t.Fatalf("mutating check = %+v, %v", r, err)
	}
	api := s.Layout.Repos["api"]
	runGit(t, api, "add", ".")
	runGit(t, api, "commit", "-m", "edited")
	if err := os.Symlink(t.TempDir(), filepath.Join(api, "escape")); err != nil {
		t.Fatal(err)
	}
	runGit(t, api, "add", ".")
	runGit(t, api, "commit", "-m", "symlink")
	check.Cwd = "escape"
	s.Config.Integration["pair"] = check
	if _, err := s.RunCheck(ctx, task, "pair", nil); err == nil || !strings.Contains(err.Error(), "escapes") {
		t.Fatalf("cwd escape: %v", err)
	}
}

func TestNativeEnginesReuseRecordedBasesAndBindings(t *testing.T) {
	for _, engine := range []string{"onto", "to"} {
		t.Run(engine, func(t *testing.T) {
			s := fixture(t)
			api := s.Layout.Repos["api"]
			base := runGit(t, api, "rev-parse", "HEAD")
			common := runGit(t, api, "rev-parse", "--absolute-git-dir")
			// The original may be on another branch than the frozen target.
			runGit(t, api, "checkout", "-b", "unrelated")
			runGit(t, api, "commit", "--allow-empty", "-m", "unrelated")
			// The integration target moved on after the change recorded its base.
			runGit(t, api, "branch", "-f", "main", "unrelated")
			if err := workflowroot.WriteLayoutMarker(workflowroot.LayoutMarker{SchemaVersion: 2, ConfigPath: s.Layout.ConfigPath, WorkflowRoot: s.Layout.WorkflowRoot, GitMode: s.Layout.GitMode}); err != nil {
				t.Fatal(err)
			}
			kind, phase := "changes", "build"
			if engine == "to" {
				kind, phase = "tasks", "do"
			}
			statePath := filepath.Join(s.Layout.WorkflowRoot, kind, "native", engine+"-state.yaml")
			state := fmt.Sprintf("change: native\nid: generation-one\nphase: %s\nrepo_mode: explicit\nrepos: [api]\nrepo_bases:\n  api:\n    base_ref: %s\n    base_branch: main\n    git_common_dir: %s\n", phase, base, common)
			if engine == "onto" {
				state = fmt.Sprintf("schema_version: %d\n", schema.OntoStateVersion) + state
			}
			put(t, statePath, state)
			task, err := s.Create(context.Background(), "feature", engine, "native", "worktree", []string{"api"}, map[string]string{"web": "worktree"})
			if err != nil {
				t.Fatal(err)
			}
			c := task.Checkouts["api"]
			if c.Owned || c.Base != base || c.BaseBranch != "main" || c.Path == api || runGit(t, c.Path, "rev-parse", "HEAD") != base {
				t.Fatalf("wrong native binding: %+v", c)
			}
			bindings, err := workspace.ListWorktrees(s.Layout)
			if err != nil || len(bindings) != 1 || bindings[0].Path != c.Path {
				t.Fatalf("native binding missing: %+v, %v", bindings, err)
			}
			if _, err := s.Load(context.Background(), task.Name); err != nil {
				t.Fatal(err)
			}
			if _, err := s.RunCheck(context.Background(), task, "pair", nil); err != nil {
				t.Fatal(err)
			}
			// Releasing the native binding through the workspace commands must
			// not strand the task's own verification worktree.
			terminal := state + "abandoned: true\n"
			if engine == "to" {
				terminal = strings.Replace(state, "phase: do", "phase: abandoned", 1)
			}
			put(t, statePath, terminal)
			if _, err := workspace.RemoveWorktree(s.Layout, engine, "native", "api", true); err != nil {
				t.Fatal(err)
			}
			released, err := s.Load(context.Background(), task.Name)
			if err != nil || !released.Checkouts["api"].Removed {
				t.Fatalf("released binding = %+v, %v", released, err)
			}
			if _, err := s.RunCheck(context.Background(), released, "pair", nil); err == nil {
				t.Fatal("check ran without its native checkout")
			}
			web := task.Checkouts["web"].Path
			if _, err := s.Cleanup(context.Background(), task.Name, true); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(web); !os.IsNotExist(err) {
				t.Fatalf("task-owned verification worktree remains: %v", err)
			}
			put(t, statePath, strings.Replace(state, "generation-one", "generation-two", 1))
			if _, err := s.Load(context.Background(), task.Name); err == nil {
				t.Fatal("resumed another lifecycle generation")
			}
		})
	}
}

func TestFallbackAndMetadataIntegrity(t *testing.T) {
	s := fixture(t)
	s.Config.Integration = map[string]config.IntegrationCheck{}
	task := createNo(t, s, "existing")
	if !task.NeedsFallback {
		t.Fatal("missing fallback signal")
	}
	if _, err := s.RunCheck(context.Background(), task, "missing", nil); err == nil {
		t.Fatal("unconfigured check accepted")
	}
	c := task.Checkouts["api"]
	c.Path = s.Layout.Repos["web"]
	task.Checkouts["api"] = c
	if err := s.save(task); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(context.Background(), task.Name); err == nil {
		t.Fatal("rebound checkout accepted")
	}
}

func TestAllocationFailureRetainsExactIntent(t *testing.T) {
	s := fixture(t)
	api := s.Layout.Repos["api"]
	runGit(t, api, "branch", "work-feature/api")
	before := runGit(t, api, "rev-parse", "HEAD")
	task, err := s.Create(context.Background(), "feature", "no", "", "worktree", []string{"api"}, nil)
	if err == nil || task == nil {
		t.Fatalf("branch collision = %+v, %v", task, err)
	}
	dir, err := s.dir("feature")
	if err != nil {
		t.Fatal(err)
	}
	var recorded Task
	if err := readJSON(filepath.Join(dir, "task.json"), &recorded); err != nil {
		t.Fatal(err)
	}
	c := recorded.Checkouts["api"]
	if c.Ready || !c.Owned || c.Path != filepath.Join(s.Layout.WorktreesDir, "api", "workspace-feature") {
		t.Fatalf("lost pending allocation destination: %+v", c)
	}
	loaded, err := s.Load(context.Background(), "feature")
	if err != nil {
		t.Fatalf("partial allocation must stay inspectable: %v", err)
	}
	if _, err := s.RunCheck(context.Background(), loaded, "pair", nil); err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatalf("check on partial allocation: %v", err)
	}
	if before != runGit(t, api, "rev-parse", "HEAD") || runGit(t, api, "status", "--porcelain") != "" {
		t.Fatal("failed allocation changed original")
	}
	// Once the user resolves the collision, repeating create resumes it.
	runGit(t, api, "branch", "-D", "work-feature/api")
	task, err = s.Create(context.Background(), "feature", "no", "", "worktree", []string{"api"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if c := task.Checkouts["api"]; !c.Ready || c.Branch != "work-feature/api" {
		t.Fatalf("resumed allocation = %+v", c)
	}
	if _, err := s.RunCheck(context.Background(), task, "pair", nil); err != nil {
		t.Fatal(err)
	}
}

func TestExplicitTaskBaseStaysFrozenOnRetry(t *testing.T) {
	s := fixture(t)
	api := s.Layout.Repos["api"]
	ctx := t.Context()
	base := runGit(t, api, "rev-parse", "HEAD")
	runGit(t, api, "branch", "release/main")
	runGit(t, api, "branch", "work-feature/api")
	runGit(t, api, "switch", "--detach")
	runGit(t, api, "commit", "--allow-empty", "-m", "new tip")

	repos := []string{"api"}
	overrides := map[string]string{"api": "worktree"}
	if _, err := s.Create(ctx, "feature", "no", "", "existing", repos, overrides, "api=release/main"); err == nil {
		t.Fatal("expected a branch collision to interrupt allocation")
	}
	runGit(t, api, "branch", "-f", "release/main", "HEAD")
	runGit(t, api, "branch", "-D", "work-feature/api")
	if _, err := s.Create(ctx, "feature", "no", "", "existing", repos, overrides, "api=main"); err == nil || !strings.Contains(err.Error(), "task base differs") {
		t.Fatalf("retry with a different branch: %v", err)
	}
	dest := filepath.Join(s.Layout.WorktreesDir, "api", "workspace-feature")
	runGit(t, api, "worktree", "add", "-b", "work-feature/api", dest, "release/main")
	if _, err := s.Create(ctx, "feature", "no", "", "existing", repos, overrides, "api=release/main"); err == nil || !strings.Contains(err.Error(), "not this task's allocation") {
		t.Fatalf("retry adopted a checkout at the moved branch tip: %v", err)
	}
	runGit(t, api, "worktree", "remove", dest)
	runGit(t, api, "branch", "-d", "work-feature/api")
	task, err := s.Create(ctx, "feature", "no", "", "existing", repos, overrides, "api=refs/heads/release/main")
	if err != nil {
		t.Fatal(err)
	}
	c := task.Checkouts["api"]
	if c.BaseBranch != "release/main" || c.Base != base || runGit(t, c.Path, "rev-parse", "HEAD") != base {
		t.Fatalf("retry did not use the frozen base: %+v, want release/main at %s", c, base)
	}
	if _, err := s.Create(ctx, "feature", "no", "", "existing", repos, overrides); err != nil {
		t.Fatalf("resume using recorded base: %v", err)
	}
}

func TestCreateRejectsInvalidTaskBases(t *testing.T) {
	s := fixture(t)
	api := s.Layout.Repos["api"]
	runGit(t, api, "tag", "tag-only")
	runGit(t, api, "update-ref", "refs/remotes/origin/main", "HEAD")
	for _, tc := range []struct {
		name, engine, isolation, want string
		bases                         []string
	}{
		{"missing-equals", "no", "worktree", "must be alias=branch", []string{"api"}},
		{"duplicate", "no", "worktree", "duplicate --base", []string{"api=main", "api=another"}},
		{"input-only", "no", "worktree", "not selected by --repo", []string{"web=main"}},
		{"existing", "no", "existing", "requires worktree isolation", []string{"api=main"}},
		{"native", "to", "worktree", "only supported for no", []string{"api=main"}},
		{"remote", "no", "worktree", "known local branch", []string{"api=origin/main"}},
		{"tag", "no", "worktree", "known local branch", []string{"api=tag-only"}},
		{"expression", "no", "worktree", "known local branch", []string{"api=main~0"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := s.Create(t.Context(), tc.name, tc.engine, "", tc.isolation, []string{"api"}, nil, tc.bases...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("create = %v, want %q", err, tc.want)
			}
			dir, err := s.dir(tc.name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(dir, "task.json")); !os.IsNotExist(err) {
				t.Fatalf("invalid base wrote task metadata: %v", err)
			}
		})
	}
}

func TestResumeAdoptsAllocationGitFinished(t *testing.T) {
	s := fixture(t)
	api := s.Layout.Repos["api"]
	runGit(t, api, "branch", "work-feature/api")
	if _, err := s.Create(context.Background(), "feature", "no", "", "worktree", []string{"api"}, nil); err == nil {
		t.Fatal("branch collision accepted")
	}
	// Simulate a command killed after Git created the worktree but before the
	// task recorded it.
	runGit(t, api, "branch", "-D", "work-feature/api")
	dest := filepath.Join(s.Layout.WorktreesDir, "api", "workspace-feature")
	runGit(t, api, "worktree", "add", "-b", "work-feature/api", dest, "HEAD")
	task, err := s.Create(context.Background(), "feature", "no", "", "worktree", []string{"api"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if c := task.Checkouts["api"]; !c.Ready || c.Path != dest {
		t.Fatalf("adopted allocation = %+v", c)
	}
}

func TestResumeRefusesForeignDestination(t *testing.T) {
	s := fixture(t)
	api := s.Layout.Repos["api"]
	runGit(t, api, "branch", "work-feature/api")
	if _, err := s.Create(context.Background(), "feature", "no", "", "worktree", []string{"api"}, nil); err == nil {
		t.Fatal("branch collision accepted")
	}
	dest := filepath.Join(s.Layout.WorktreesDir, "api", "workspace-feature")
	runGit(t, api, "worktree", "add", "-b", "someone-else", dest, "HEAD")
	if _, err := s.Create(context.Background(), "feature", "no", "", "worktree", []string{"api"}, nil); err == nil || !strings.Contains(err.Error(), "not this task's allocation") {
		t.Fatalf("foreign destination adopted: %v", err)
	}
	if _, err := s.Cleanup(context.Background(), "feature", true); err == nil {
		t.Fatal("cleanup removed a foreign destination")
	}
	if _, err := os.Stat(dest); err != nil {
		t.Fatalf("foreign destination touched: %v", err)
	}
}

func TestCleanupAbandonsUnallocatedCheckout(t *testing.T) {
	s := fixture(t)
	api := s.Layout.Repos["api"]
	runGit(t, api, "branch", "work-feature/api")
	if _, err := s.Create(context.Background(), "feature", "no", "", "worktree", []string{"api"}, nil); err == nil {
		t.Fatal("branch collision accepted")
	}
	task, err := s.Cleanup(context.Background(), "feature", true)
	if err != nil {
		t.Fatal(err)
	}
	if !task.Checkouts["api"].Removed {
		t.Fatalf("pending allocation not released: %+v", task.Checkouts["api"])
	}
	if _, err := s.Load(context.Background(), "feature"); err != nil {
		t.Fatal(err)
	}
	// The colliding branch belongs to the user; cleanup never deletes branches.
	runGit(t, api, "rev-parse", "--verify", "refs/heads/work-feature/api")
}

func TestConcurrentChecksKeepEachOthersResults(t *testing.T) {
	s := fixture(t)
	createNo(t, s, "existing")
	pair := s.Config.Integration["pair"]
	pair.Command = []string{"sh", "-c", "sleep 0.3"}
	s.Config.Integration["pair"] = pair
	s.Config.Integration["other"] = pair
	ctx := context.Background()
	errs := make(chan error, 2)
	for _, name := range []string{"pair", "other"} {
		task, err := s.Load(ctx, "feature")
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			_, err := s.RunCheck(ctx, task, name, nil)
			errs <- err
		}()
	}
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	task, err := s.Load(ctx, "feature")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"pair", "other"} {
		if task.Results[name].Status != "passed" {
			t.Fatalf("lost concurrent result %s: %+v", name, task.Results)
		}
	}
}

func TestTaskBranchesAreDistinctPerNameAndAlias(t *testing.T) {
	// Names and aliases may both contain "-", so joining them with "-" collides.
	if taskBranch("a-b", "c") == taskBranch("a", "b-c") {
		t.Fatalf("distinct tasks share branch %s", taskBranch("a", "b-c"))
	}
}

type checkStartedWriter struct {
	once  sync.Once
	start func()
}

func (w *checkStartedWriter) Write(p []byte) (int, error) {
	w.once.Do(w.start)
	return len(p), nil
}

func TestFinishedCheckWaitsForBusyTaskToRecord(t *testing.T) {
	oldWait, oldResultWait := lockWait, resultLockWait
	lockWait, resultLockWait = 100*time.Millisecond, 10*time.Second
	t.Cleanup(func() { lockWait, resultLockWait = oldWait, oldResultWait })
	s := fixture(t)
	task := createNo(t, s, "existing")
	pair := s.Config.Integration["pair"]
	pair.Command = []string{"sh", "-c", "printf ready; sleep 0.2"}
	s.Config.Integration["pair"] = pair
	// Another command (allocation or cleanup) holds the lock across Git work
	// for longer than an ordinary update waits, from the check's start to after
	// it finished.
	held := make(chan func(), 1)
	output := &checkStartedWriter{start: func() {
		unlock, err := s.lock(task.Name)
		if err != nil {
			t.Error(err)
			unlock = func() {}
		}
		held <- unlock
	}}
	go func() {
		unlock := <-held
		time.Sleep(time.Second)
		unlock()
	}()
	if r, err := s.RunCheck(context.Background(), task, "pair", output); err != nil || r.Status != "passed" {
		t.Fatalf("check = %+v, %v", r, err)
	}
	loaded, err := s.Load(context.Background(), task.Name)
	if err != nil {
		t.Fatal(err)
	}
	if r := loaded.Results["pair"]; r.Status != "passed" {
		t.Fatalf("finished result lost while the task was busy: %+v", r)
	}
}

func TestDeclaredDottedAliasCanAllocate(t *testing.T) {
	s := fixture(t)
	data, err := os.ReadFile(s.Layout.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(data), "'api'", "'api.v2'")
	text = strings.ReplaceAll(text, "api='../api'", "\"api.v2\"='../api'")
	put(t, s.Layout.ConfigPath, text)
	s, err = Open(s.Layout.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.Create(context.Background(), "feature", "no", "", "worktree", []string{"api.v2"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(context.Background(), task.Name); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RunCheck(context.Background(), task, "pair", nil); err != nil {
		t.Fatal(err)
	}
}

func TestCleanupRefusesHiddenIndexChanges(t *testing.T) {
	s := fixture(t)
	ctx := context.Background()
	task, err := s.Create(ctx, "feature", "no", "", "existing", []string{"api"}, map[string]string{"web": "worktree"})
	if err != nil {
		t.Fatal(err)
	}
	web := task.Checkouts["web"].Path
	// skip-worktree hides this edit from git status; removal would discard it.
	runGit(t, web, "update-index", "--skip-worktree", "tracked")
	put(t, filepath.Join(web, "tracked"), "hidden work\n")
	if _, err := s.Cleanup(ctx, task.Name, true); err == nil || !strings.Contains(err.Error(), "index flags") {
		t.Fatalf("cleanup with hidden change = %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(web, "tracked")); err != nil || string(data) != "hidden work\n" {
		t.Fatalf("hidden work lost: %q, %v", data, err)
	}
}
