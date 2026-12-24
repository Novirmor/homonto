package catalog_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// This runs shipped CLI processes against temporary repositories, not prompt
// strings or hand-written workflow state. It proves the sequences, not agent
// compliance with the prompts or live GitHub publication.
func TestWorkflowPromptCLISequences(t *testing.T) {
	for key, value := range map[string]string{
		"GIT_AUTHOR_NAME": "Sequence Test", "GIT_AUTHOR_EMAIL": "sequence@example.test",
		"GIT_COMMITTER_NAME": "Sequence Test", "GIT_COMMITTER_EMAIL": "sequence@example.test",
		"GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": os.DevNull,
	} {
		t.Setenv(key, value)
	}
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	bins := t.TempDir()
	run := func(t *testing.T, cwd, binary string, args ...string) string {
		t.Helper()
		cmd := exec.Command(binary, args...)
		cmd.Dir = cwd
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v in %s: %v\n%s", binary, args, cwd, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(t *testing.T, name, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, pkg := range map[string]string{"homonto": ".", "onto": "./cmd/onto", "to": "./cmd/to"} {
		run(t, repo, "go", "build", "-o", filepath.Join(bins, name), pkg)
	}
	for _, workflow := range []string{"onto", "to"} {
		for _, early := range []bool{false, true} {
			t.Run(fmt.Sprintf("combined/%s/early=%t", workflow, early), func(t *testing.T) {
				root := filepath.Join(t.TempDir(), "combined")
				write(t, filepath.Join(root, "homonto.toml"), fmt.Sprintf("schema_version=2\n[engines.%s]\nsource='builtin:%s'\nscope='project'\n[workflow]\nroot='docs'\ngit='existing'\n[repos]\napp='.'\n[worktrees]\ndir='../execution'\n", workflow, workflow))
				write(t, filepath.Join(root, ".gitignore"), ".homonto/\n")
				write(t, filepath.Join(root, "source.txt"), "baseline\n")
				// Fixture only: materialized-directory presence is the CLI install gate.
				if err := os.MkdirAll(filepath.Join(root, ".homonto/catalog/skills", workflow), 0o755); err != nil {
					t.Fatal(err)
				}
				run(t, root, "git", "init", "-b", "main")
				run(t, root, "git", "add", "homonto.toml", ".gitignore", "source.txt")
				run(t, root, "git", "commit", "-m", "baseline")
				base := run(t, root, "git", "rev-parse", "HEAD")
				args := []string{"new", "sequence", "--repo", "app", "--base", "app=main", "--dir", root}
				run(t, root, filepath.Join(bins, workflow), args...)
				commitRecords := func() {
					run(t, root, "git", "add", "docs")
					run(t, root, "git", "commit", "-m", "record setup")
				}
				if !early {
					commitRecords()
				}
				cmd := exec.Command(filepath.Join(bins, "homonto"), "worktree", "create", "sequence", "--workflow", workflow, "--repo", "app", "--base", "refs/heads/main", "--branch", "change/sequence", "--json")
				cmd.Dir = root
				out, err := cmd.CombinedOutput()
				if !early {
					if err == nil || !strings.Contains(string(out), "base") {
						t.Fatalf("late allocation must reproduce frozen-base refusal: %v\n%s", err, out)
					}
					return
				}
				if err != nil {
					t.Fatalf("early allocation: %v\n%s", err, out)
				}
				var binding struct{ Path string }
				if err := json.Unmarshal(out, &binding); err != nil || binding.Path == "" {
					t.Fatalf("binding: %v\n%s", err, out)
				}
				if got := run(t, binding.Path, "git", "rev-parse", "HEAD"); got != base {
					t.Fatalf("binding HEAD=%s, want frozen %s", got, base)
				}
				commitRecords()
				run(t, root, filepath.Join(bins, "homonto"), "worktree", "list", "--json")
				if got := run(t, binding.Path, "git", "rev-parse", "HEAD"); got != base {
					t.Fatal("records commit advanced source execution binding")
				}
				receiverArgs := []string{"worktree", "receiver", "sequence", "--workflow", workflow, "--repo", "app", "--json"}
				cmd = exec.Command(filepath.Join(bins, "homonto"), receiverArgs...)
				cmd.Dir = root
				out, err = cmd.CombinedOutput()
				if err == nil || !strings.Contains(string(out), "already checked out") {
					t.Fatalf("receiver must refuse occupied target: %v\n%s", err, out)
				}
				// Explicit fixture-owned release, never an automatic dirty cleanup.
				run(t, root, "git", "checkout", "-b", "fixture/control")
				out = []byte(run(t, root, filepath.Join(bins, "homonto"), receiverArgs...))
				var receiver struct{ Path, Role, Branch string }
				if err := json.Unmarshal(out, &receiver); err != nil || receiver.Role != "receiver" || receiver.Branch != "main" || receiver.Path == binding.Path {
					t.Fatalf("receiver binding: %+v %v\n%s", receiver, err, out)
				}
				run(t, root, filepath.Join(bins, "homonto"), "worktree", "list", "--json")
				if workflow == "to" {
					to := filepath.Join(bins, "to")
					plan := filepath.Join(root, "docs/tasks/sequence/plan.md")
					planText := "# Plan\nVerify the isolated continuation fixture.\n- [ ] Update fixture\n  - Owner: coordinator\n  - Repo: app\n  - Cwd: " + binding.Path + "\n  - Files: source.txt\n  - Change: update fixture\n  - Verify: git show HEAD:source.txt returns verified continuation fixture\nFinal Verify: git show HEAD:source.txt\n"
					write(t, plan, planText)
					run(t, root, to, "phase", "sequence", "--dir", root)
					write(t, filepath.Join(binding.Path, "source.txt"), "verified continuation fixture\n")
					run(t, binding.Path, "git", "add", "source.txt")
					run(t, binding.Path, "git", "commit", "-m", "fixture continuation")
					candidate := run(t, binding.Path, "git", "rev-parse", "HEAD")
					write(t, plan, strings.Replace(planText, "- [ ]", "- [x]", 1)+"\n## Verification\nCandidate: "+candidate+"\nTarget: main\nPR fixture identity (not a real GitHub attestation): https://example.test/fixture/source/pull/1\n")
					if got := run(t, binding.Path, "git", "show", "HEAD:source.txt"); got != "verified continuation fixture" {
						t.Fatalf("source verification: %s", got)
					}
					run(t, root, to, "done", "sequence", "--verified", "--evidence", "git show HEAD:source.txt returned verified continuation fixture", "--dir", root)
					// The dispatcher must inspect archives even when active status is
					// empty: this verified candidate still has not reached its target.
					var active []json.RawMessage
					status := run(t, root, to, "status", "--json", "--dir", root)
					if err := json.Unmarshal([]byte(status), &active); err != nil || len(active) != 0 {
						t.Fatalf("archived task must disappear from active inventory: %v %s", err, status)
					}
					probe := exec.Command("git", "merge-base", "--is-ancestor", candidate, "main")
					probe.Dir = root
					if err := probe.Run(); err == nil {
						t.Fatal("fixture unexpectedly integrated before archive recovery")
					} else if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 {
						t.Fatalf("ancestry probe: %v", err)
					}
					archives, err := filepath.Glob(filepath.Join(root, "docs/tasks/archive/*-sequence/plan.md"))
					if err != nil || len(archives) != 1 {
						t.Fatalf("archive discovery before local integration: %v %v", archives, err)
					}
					data, err := os.ReadFile(archives[0])
					if err != nil || !strings.Contains(string(data), "Candidate: "+candidate) || !strings.Contains(string(data), "https://example.test/fixture/source/pull/1") {
						t.Fatalf("archived recovery evidence: %v %s", err, data)
					}
					// Reuse the same identity-bound receiver after terminal archival.
					got := run(t, root, filepath.Join(bins, "homonto"), receiverArgs...)
					var resumed struct{ Path string }
					if err := json.Unmarshal([]byte(got), &resumed); err != nil || resumed.Path != receiver.Path {
						t.Fatalf("to archived receiver changed: %v %s", err, got)
					}
					run(t, resumed.Path, "git", "merge", "--no-ff", candidate, "-m", "recover archived continuation")
					if got := run(t, resumed.Path, "git", "show", "HEAD:source.txt"); got != "verified continuation fixture" {
						t.Fatalf("integration verification: %s", got)
					}
					remote := filepath.Join(t.TempDir(), "remote.git")
					run(t, root, "git", "init", "--bare", remote)
					delivery := run(t, resumed.Path, "git", "rev-parse", "HEAD")
					run(t, resumed.Path, "git", "push", remote, delivery+":refs/heads/main")
					if got := run(t, root, "git", "--git-dir", remote, "rev-parse", "refs/heads/main"); got != delivery {
						t.Fatalf("recovered delivery = %s, want %s", got, delivery)
					}
					after, err := os.ReadFile(archives[0])
					if err != nil || string(after) != string(data) {
						t.Fatalf("delivery recovery rewrote immutable archive: %v", err)
					}
				}
			})
		}
	}
	for _, mode := range []string{"merge", "pr"} {
		t.Run("integration/"+mode, func(t *testing.T) {
			root := t.TempDir()
			write(t, filepath.Join(root, "homonto.toml"), "schema_version=2\n[engines.onto]\nsource='builtin:onto'\nscope='project'\n[workflow]\nroot='records'\ngit='existing'\n[repos]\napp='app'\nuntouched='untouched'\n[worktrees]\ndir='execution'\n")
			if err := os.MkdirAll(filepath.Join(root, ".homonto/catalog/skills/onto"), 0o755); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"app", "untouched", "records"} {
				dir := filepath.Join(root, name)
				write(t, filepath.Join(dir, "baseline"), "baseline\n")
				run(t, dir, "git", "init", "-b", "main")
				run(t, dir, "git", "add", "baseline")
				run(t, dir, "git", "commit", "-m", "baseline")
			}
			onto, homonto := filepath.Join(bins, "onto"), filepath.Join(bins, "homonto")
			call := func(args ...string) string {
				t.Helper()
				return run(t, root, onto, append(args, "--dir", root)...)
			}
			reject := func(want string, args ...string) {
				t.Helper()
				cmd := exec.Command(onto, append(args, "--dir", root)...)
				cmd.Dir = root
				out, err := cmd.CombinedOutput()
				if err == nil || !strings.Contains(string(out), want) {
					t.Fatalf("expected %q for %v: %v\n%s", want, args, err, out)
				}
			}
			call("new", "deliver", "--repo", "app", "--repo", "untouched")
			out := run(t, root, homonto, "worktree", "create", "deliver", "--workflow", "onto", "--repo", "app", "--base", "refs/heads/main", "--branch", "work/deliver", "--json")
			var binding struct{ Path string }
			if err := json.Unmarshal([]byte(out), &binding); err != nil {
				t.Fatal(err)
			}
			receiverArgs := []string{"worktree", "receiver", "deliver", "--workflow", "onto", "--repo", "app", "--json"}
			run(t, filepath.Join(root, "app"), "git", "checkout", "-b", "fixture/control")
			var receiver struct{ Path string }
			if mode == "merge" { // Preferred preallocation, subsequently reused.
				out = run(t, root, homonto, receiverArgs...)
				if err := json.Unmarshal([]byte(out), &receiver); err != nil {
					t.Fatal(err)
				}
			}
			change := filepath.Join(root, "records/changes/deliver")
			write(t, filepath.Join(change, "proposal.md"), "# Proposal\nVerify a fixture source commit; untouched needs no delivery.\n")
			write(t, filepath.Join(change, "tasks.md"), "- [ ] 1.1 Write and verify fixture [trace #1]\n")
			call("set", "isolation", "deliver", "worktree")
			call("set", "proposal-approved", "deliver", "reviewed")
			call("advance", "deliver")
			write(t, filepath.Join(change, "design.md"), "Status: Confirmed\n")
			write(t, filepath.Join(change, "plan.md"), "## Task 1.1 Write and verify fixture\n")
			call("set", "approach-confirmed", "deliver", "confirmed")
			call("advance", "deliver")
			write(t, filepath.Join(binding.Path, "feature"), "verified fixture\n")
			run(t, binding.Path, "git", "add", "feature")
			run(t, binding.Path, "git", "commit", "-m", "write fixture")
			candidate := run(t, binding.Path, "git", "rev-parse", "HEAD")
			if got := run(t, binding.Path, "git", "show", "HEAD:feature"); got != "verified fixture" {
				t.Fatalf("fixture verification: %s", got)
			}
			write(t, filepath.Join(change, "tasks.md"), "- [x] 1.1 Write and verify fixture [trace #1]\n")
			call("advance", "deliver")
			write(t, filepath.Join(change, "verification.md"), "# Verification\nResult: pass\ngit show HEAD:feature returned verified fixture; exit 0.\n")
			call("set", "verify-result", "deliver", "pass")
			call("advance", "deliver")
			call("set", "guides", "deliver", "updated")
			call("set", "integration", "deliver", mode)
			call("set", "close-confirmed", "deliver", "reviewed fixture source and no-op target")
			call("merge-deltas", "deliver")
			run(t, filepath.Join(root, "records"), "git", "add", "changes")
			run(t, filepath.Join(root, "records"), "git", "commit", "-m", "record verified fixture")
			call("close", "deliver")
			out = run(t, root, homonto, receiverArgs...)
			var resumed struct{ Path, Role string }
			if err := json.Unmarshal([]byte(out), &resumed); err != nil || resumed.Role != "receiver" || (receiver.Path != "" && receiver.Path != resumed.Path) {
				t.Fatalf("terminal receiver: %v %s", err, out)
			}
			base := run(t, resumed.Path, "git", "rev-parse", "HEAD")
			reject("neither already integrated nor tree-identical", "complete-integration", "deliver", "--repo", "app", "--receipt", "unchanged:"+base)
			untouched := run(t, filepath.Join(root, "untouched"), "git", "rev-parse", "HEAD")
			reject("only valid for a PR receipt", "complete-integration", "deliver", "--repo", "untouched", "--receipt", "unchanged:"+untouched, "--head", untouched)
			call("complete-integration", "deliver", "--repo", "untouched", "--receipt", "unchanged:"+untouched)
			if mode == "pr" {
				// Negative CLI validation only. Do not record a fictional successful
				// external publication claim without an observed GitHub head.
				reject("requires --head", "complete-integration", "deliver", "--repo", "app", "--receipt", "pr:https://example.test/pull/1")
				reject("canonical commit id", "complete-integration", "deliver", "--repo", "app", "--receipt", "pr:https://example.test/pull/1", "--head", "not-an-oid")
				reject("PR head", "complete-integration", "deliver", "--repo", "app", "--receipt", "pr:https://example.test/pull/1", "--head", base)
			} else {
				run(t, resumed.Path, "git", "merge", "--no-ff", candidate, "-m", "integrate verified fixture")
				if got := run(t, resumed.Path, "git", "show", "HEAD:feature"); got != "verified fixture" {
					t.Fatalf("receiver verification: %s", got)
				}
				merge := run(t, resumed.Path, "git", "rev-parse", "HEAD")
				reject("neither already integrated nor tree-identical", "complete-integration", "deliver", "--repo", "app", "--receipt", "unchanged:"+merge)
				reject("only valid for a PR receipt", "complete-integration", "deliver", "--repo", "app", "--receipt", "merge:"+merge, "--head", candidate)
				call("complete-integration", "deliver", "--repo", "app", "--receipt", "merge:"+merge)
			}
			var state struct {
				Derived     string `json:"derived_phase"`
				Integration struct {
					Repositories []struct{ Alias, Receipt, PublicationHead string }
				} `json:"integration_record"`
			}
			out = call("state", "deliver", "--json")
			if err := json.Unmarshal([]byte(out), &state); err != nil || len(state.Integration.Repositories) != 2 {
				t.Fatalf("integration state: %v %s", err, out)
			}
			if (state.Derived == "done") != (mode == "merge") {
				t.Fatalf("unexpected completion: %s", out)
			}
			for _, entry := range state.Integration.Repositories {
				if entry.Alias == "untouched" && entry.Receipt != "unchanged:"+untouched {
					t.Fatalf("no-op receipt lost: %s", out)
				}
				if mode == "pr" && entry.Alias == "app" && (entry.Receipt != "" || entry.PublicationHead != "") {
					t.Fatalf("failed validation fabricated publication: %s", out)
				}
			}
			if mode == "pr" {
				// A syntactically valid external claim completes native integration
				// without contacting a host. This deliberately fictional PR proves
				// why the coordinator must separately observe remote readiness.
				call("complete-integration", "deliver", "--repo", "app", "--receipt", "pr:https://example.test/pull/1", "--head", candidate)
				out = call("state", "deliver", "--json")
				if err := json.Unmarshal([]byte(out), &state); err != nil || state.Derived != "done" {
					t.Fatalf("valid PR claim should complete native integration only: %v %s", err, out)
				}
			}
		})
	}
	for _, missing := range []string{"", "Owner", "Repo", "Cwd"} {
		t.Run("converted-contract/missing="+missing, func(t *testing.T) {
			root := t.TempDir()
			write(t, filepath.Join(root, "homonto.toml"), "[engines.onto]\nsource='builtin:onto'\nscope='project'\n[engines.to]\nsource='builtin:to'\nscope='project'\n")
			write(t, filepath.Join(root, ".gitignore"), ".homonto/\n")
			for _, workflow := range []string{"onto", "to"} {
				if err := os.MkdirAll(filepath.Join(root, ".homonto/catalog/skills", workflow), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			run(t, root, "git", "init", "-b", "main")
			run(t, root, "git", "add", "homonto.toml", ".gitignore")
			run(t, root, "git", "commit", "-m", "baseline")
			run(t, root, filepath.Join(bins, "onto"), "new", "carry", "--dir", root)
			change := filepath.Join(root, "docs/changes/carry")
			write(t, filepath.Join(change, "proposal.md"), "# Proposal\nCarry a concrete task into to.\n")
			write(t, filepath.Join(change, "tasks.md"), "- [ ] 1.1 Inspect baseline [trace #1]\n")
			plan := "# Plan\n\n## Task 1.1 Inspect baseline\n"
			for _, field := range [][2]string{{"Owner", "coordinator"}, {"Repo", "config"}, {"Cwd", root}, {"Files", "homonto.toml"}, {"Do", "preserve the configuration"}, {"Verify", "git diff --check"}} {
				if field[0] != missing {
					plan += "- " + field[0] + ": " + field[1] + "\n"
				}
			}
			write(t, filepath.Join(change, "plan.md"), plan+"\nFinal Verify: git diff --check\n")
			run(t, root, filepath.Join(bins, "onto"), "set", "isolation", "carry", "branch", "--dir", root)
			run(t, root, filepath.Join(bins, "onto"), "set", "proposal-approved", "carry", "reviewed", "--dir", root)
			run(t, root, filepath.Join(bins, "onto"), "advance", "carry", "--dir", root)
			write(t, filepath.Join(change, "design.md"), "Status: Confirmed\n")
			run(t, root, filepath.Join(bins, "onto"), "set", "approach-confirmed", "carry", "reviewed", "--dir", root)
			run(t, root, filepath.Join(bins, "onto"), "advance", "carry", "--dir", root)
			run(t, root, "git", "add", "docs")
			run(t, root, "git", "commit", "-m", "record conversion input")
			run(t, root, filepath.Join(bins, "onto"), "demote", "carry", "--yes", "--dir", root)
			out := run(t, root, filepath.Join(bins, "to"), "status", "--json", "--dir", root)
			var entries []struct{ Change, Phase, Error string }
			want := "plan"
			if missing == "" {
				want = "do"
			}
			if err := json.Unmarshal([]byte(out), &entries); err != nil || len(entries) != 1 || entries[0].Change != "carry" || entries[0].Phase != want || entries[0].Error != "" {
				t.Fatalf("converted contract routing: %v %s", err, out)
			}
			if missing == "" {
				data, err := os.ReadFile(filepath.Join(root, "docs/tasks/carry/plan.md"))
				if err != nil {
					t.Fatal(err)
				}
				for _, field := range []string{"Owner: coordinator", "Repo: config", "Cwd: " + root} {
					if !strings.Contains(string(data), field) {
						t.Errorf("conversion lost %q: %s", field, data)
					}
				}
			}
		})
	}
	for _, populated := range []bool{false, true} {
		t.Run(fmt.Sprintf("managed-init/populated=%t", populated), func(t *testing.T) {
			root := t.TempDir()
			write(t, filepath.Join(root, "homonto.toml"), "schema_version=2\n[workflow]\nroot='records'\ngit='managed'\n")
			run(t, root, filepath.Join(bins, "homonto"), "workspace", "inspect", "--json")
			if populated {
				write(t, filepath.Join(root, "records/changes/README.md"), "premature bootstrap\n")
			}
			cmd := exec.Command(filepath.Join(bins, "homonto"), "workspace", "init", "--yes")
			cmd.Dir = root
			out, err := cmd.CombinedOutput()
			if populated && err == nil {
				t.Fatalf("must reject README-poisoned unowned records: %s", out)
			}
			if !populated && err != nil {
				t.Fatalf("initialize empty managed root: %v\n%s", err, out)
			}
			if _, err := os.Stat(filepath.Join(root, ".git")); !os.IsNotExist(err) {
				t.Fatalf("config root poisoned with Git: %v", err)
			}
			if !populated {
				if _, err := os.Stat(filepath.Join(root, "records/.git")); err != nil {
					t.Fatalf("managed records not initialized: %v", err)
				}
			}
		})
	}
}
