package projection

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/adapter"
	"github.com/Novirmor/homonto/internal/config"
	"github.com/Novirmor/homonto/internal/jsonutil"
	"github.com/Novirmor/homonto/internal/secret"
	"github.com/Novirmor/homonto/internal/snapshot"
	"github.com/Novirmor/homonto/internal/state"
)

type snapshotRepoAdapter struct{ name string }

func (a snapshotRepoAdapter) Name() string { return a.name }
func (snapshotRepoAdapter) Plan(*config.Config, *state.State) (adapter.ChangeSet, error) {
	return adapter.ChangeSet{}, nil
}

func (snapshotRepoAdapter) Apply(*config.Config, adapter.ChangeSet, *secret.Resolver, *state.State) error {
	return nil
}

func (snapshotRepoAdapter) ObserveHashes(*state.State) (map[string]string, error) {
	return map[string]string{}, nil
}

// partitionOf loads a state file and returns its managed entries.
func partitionOf(t *testing.T, path string) map[string]map[string]state.Entry {
	t.Helper()
	st, err := state.Load(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	return snapshot.PartitionState(st)
}

func equalPartitions(a, b map[string]map[string]state.Entry) bool {
	return snapshot.EqualEntries(a, b)
}

func TestSnapshotRepoPartitionUsesBaseAdapterStateKey(t *testing.T) {
	dir := t.TempDir()
	repoState, err := state.LoadNamed(dir, "svc")
	if err != nil {
		t.Fatal(err)
	}
	repoState.Set("opencode", "skill.demo", "/managed/link -> ../../catalog/demo", "")
	e := &Projector{RepoTargets: []RepoTarget{{
		Name: "svc", Adapter: snapshotRepoAdapter{name: "opencode@svc"}, State: repoState,
	}}}
	got, ok := recordedLinkDst(e, "opencode@svc", "skill.demo")
	if !ok || got != "/managed/link" {
		t.Fatalf("repo recorded link = %q, %v; want /managed/link, true", got, ok)
	}
}

func TestLoadSnapshotPartitionReadsNamedState(t *testing.T) {
	dir := t.TempDir()
	main, err := state.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	main.Set("opencode", "skill.main", "main", "")
	if err := main.Save(dir); err != nil {
		t.Fatal(err)
	}
	repo, err := state.LoadNamed(dir, "svc")
	if err != nil {
		t.Fatal(err)
	}
	repo.Set("opencode", "skill.svc", "svc", "")
	if err := repo.SaveNamed(dir, "svc"); err != nil {
		t.Fatal(err)
	}
	e := &Projector{StateDir: dir, RepoTargets: []RepoTarget{{Name: "svc"}}}
	got, err := loadSnapshotPartition(e, stateFileName(dir, "svc"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got.Get("opencode", "skill.svc"); !ok {
		t.Fatal("named partition did not load the repository state")
	}
	if _, ok := got.Get("opencode", "skill.main"); ok {
		t.Fatal("named partition loaded the main state")
	}
}

const snapCfg = `
[settings.opencode]
theme = "opencode-dark"
share = "manual"
`

func snapSetup(t *testing.T) (home, cfg string, e *Projector) {
	t.Helper()
	home = t.TempDir()
	repo := t.TempDir()
	cfg = filepath.Join(repo, "homonto.toml")
	if err := os.WriteFile(cfg, []byte(snapCfg), 0o644); err != nil {
		t.Fatal(err)
	}
	e, err := Build(context.Background(), cfg, home, "homonto")
	if err != nil {
		t.Fatal(err)
	}
	e.Resolver = &secret.Resolver{Getenv: func(string) string { return "" }, Pass: func(string) (string, error) { return "", nil }}
	return home, cfg, e
}

func TestSnapshotRefusesNonFileBeforeApply(t *testing.T) {
	home, _, e := snapSetup(t)
	dst := filepath.Join(home, "agent.md")
	if err := os.Mkdir(dst, 0o700); err != nil {
		t.Fatal(err)
	}
	sets := []adapter.ChangeSet{{Tool: "opencode", Changes: []adapter.Change{
		{Key: "subagentcopy.demo", Action: "update", New: dst},
	}}}
	if id, err := e.ApplySnapshot(t.Context(), sets); err == nil || id != "" {
		t.Fatalf("non-file checkpoint accepted: %q, %v", id, err)
	}
	if info, err := os.Stat(dst); err != nil || !info.IsDir() {
		t.Fatalf("existing directory was not preserved: %v", err)
	}
}

func TestSnapshotGenericFirstInstall(t *testing.T) {
	for _, tc := range []struct{ name, declaration string }{
		{"link", "[engines.to]\nsource = \"builtin:to\"\nscope = \"project\"\n"},
		{"copy", "[subagents.to-reviewer]\nsource = \"builtin:to-reviewer\"\nmode = \"copy\"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			cfg := writeClaudeConfig(t, root, "harnesses = [\"generic\"]\n"+tc.declaration)
			e, err := Build(t.Context(), cfg, t.TempDir(), "homonto")
			if err != nil {
				t.Fatal(err)
			}
			id, err := e.ApplySnapshot(t.Context(), mustPlan(t, e))
			if err != nil {
				t.Fatal(err)
			}
			dst := filepath.Join(root, ".agents", "agents", "to-reviewer.md")
			data, err := os.ReadFile(dst)
			if err != nil || !strings.Contains(string(data), "homonto_policy:") {
				t.Fatalf("expected a rendered generic agent: %v", err)
			}
			if err := e.UndoSnapshot(id); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Lstat(dst); !os.IsNotExist(err) {
				t.Fatalf("undo left an installed agent: %v", err)
			}
		})
	}
}

func TestLegacyUndoProtectsRemovedGenericFile(t *testing.T) {
	root := t.TempDir()
	e, err := Build(t.Context(), writeClaudeConfig(t, root, `harnesses=["claude"]`), t.TempDir(), "homonto")
	if err != nil {
		t.Fatal(err)
	}
	if e.adapterFor("generic") != nil {
		t.Fatal("expected generic to be inactive")
	}
	path := filepath.Join(root, "mcp.json")
	before := map[string]map[string]state.Entry{"generic": {"genfile.mcp": {Desired: path}}}
	j := snapshot.Journal{
		SchemaVersion: snapshot.SchemaVersion, ApplyID: "removed", Status: snapshot.StatusCommitted,
		Partitions: []snapshot.Partition{{Path: stateFileName(e.StateDir, ""), Before: before, After: snapshot.PartitionState(e.State)}}, Disk: []snapshot.DiskOp{{Kind: snapshot.MutCopy, Path: path}},
	}
	if err := j.Save(e.StateDir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.UndoSnapshot(j.ApplyID); err == nil || !strings.Contains(err.Error(), "user edit") {
		t.Fatalf("unexpected result: %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "mine" {
		t.Fatal("user file changed")
	}
}

func TestGenericOldWholeFileUndoRefusesNewServer(t *testing.T) {
	root := t.TempDir()
	cfg := writeClaudeConfig(t, root, `harnesses = ["generic"]`)
	e, err := Build(t.Context(), cfg, t.TempDir(), "homonto")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "mcp.json")
	e.State.Set("generic", "genfile.mcp", path, secret.Hash("{\n  \"mcpServers\": {\n    \"homonto\": {}\n  }\n}\n"))
	if err := e.State.Save(e.StateDir); err != nil {
		t.Fatal(err)
	}
	j := snapshot.Journal{
		SchemaVersion: snapshot.SchemaVersion, ApplyID: "legacy", Status: snapshot.StatusCommitted,
		Partitions: []snapshot.Partition{{Path: stateFileName(e.StateDir, ""), After: snapshot.PartitionState(e.State)}},
		Disk:       []snapshot.DiskOp{{Kind: snapshot.MutCopy, Path: path}},
	}
	if err := j.Save(e.StateDir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"mcpServers":{"homonto":{},"new":{}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.UndoSnapshot(j.ApplyID); err == nil || !strings.Contains(err.Error(), "whole-file") {
		t.Fatalf("legacy undo should refuse to delete the new server: %v", err)
	}
}

func TestGenericMCPUndoPreservesOtherServers(t *testing.T) {
	root := t.TempDir()
	cfg := writeClaudeConfig(t, root, `harnesses = ["generic"]
[settings.generic]
preset = "crush"
[engines.to]
source = "builtin:to"
scope = "project"
`)
	path := filepath.Join(root, "crush.json")
	if err := os.WriteFile(path, []byte(`{
		// keep my settings
		"mcp":{"existing":{"token":"private-test-value"}},
		"number":9007199254740993
	}`), 0o600); err != nil {
		t.Fatal(err)
	}
	e, err := Build(t.Context(), cfg, t.TempDir(), "homonto")
	if err != nil {
		t.Fatal(err)
	}
	id, err := e.ApplySnapshot(t.Context(), mustPlan(t, e))
	if err != nil {
		t.Fatal(err)
	}
	err = filepath.WalkDir(e.StateDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if strings.Contains(string(data), "private-test-value") {
			t.Errorf("unmanaged data copied into %s", path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		MCP map[string]struct{ Type, Command string }
	}
	edited := strings.Replace(string(data), "private-test-value", "changed-by-user", 1)
	standard, err := jsonutil.Standardize(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(standard, &doc); err != nil || doc.MCP["homonto"].Type != "stdio" || doc.MCP["homonto"].Command != "homonto" {
		t.Fatalf("wrong stdio registration: %s (%v)", data, err)
	}
	if err := os.WriteFile(path, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.UndoSnapshot(id); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(got), "// keep my settings") || !strings.Contains(string(got), "changed-by-user") ||
		!strings.Contains(string(got), "9007199254740993") || strings.Contains(string(got), "homonto") {
		t.Fatalf("undo did not preserve unrelated edits: %s (%v)", got, err)
	}
}

func TestSnapshotUndoGenericLayoutChange(t *testing.T) {
	root := t.TempDir()
	cfg := writeClaudeConfig(t, root, `harnesses = ["generic"]
[engines.to]
source = "builtin:to"
scope = "project"
`)
	e, err := Build(t.Context(), cfg, t.TempDir(), "homonto")
	if err != nil {
		t.Fatal(err)
	}
	sets, err := e.Plan()
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Apply(t.Context(), sets); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(root, ".agents", "hooks.json")
	before, err := os.ReadFile(old)
	if err != nil {
		t.Fatal(err)
	}
	e.Cfg.Settings.Generic = map[string]any{"preset": "pi"}
	sets, err = e.Plan()
	if err != nil || len(e.Warnings) != 0 {
		t.Fatalf("plan failed: %v, %v", err, e.Warnings)
	}
	id, err := e.ApplySnapshot(t.Context(), sets)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, []byte("user file"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := e.UndoSnapshot(id); err == nil {
		t.Fatal("undo accepted a reoccupied hooks path")
	}
	if err := os.Remove(old); err != nil {
		t.Fatal(err)
	}
	oldMCP := filepath.Join(root, ".agents", "mcp.json")
	if err := os.WriteFile(oldMCP, []byte(`{"mcpServers":{"homonto":{"command":"user"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.UndoSnapshot(id); err == nil {
		t.Fatal("undo accepted a reoccupied server key")
	}
	if err := os.WriteFile(oldMCP, []byte(`{"mcpServers":{"another":{"command":"user"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.UndoSnapshot(id); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(oldMCP); err != nil || !strings.Contains(string(data), `"another"`) || !strings.Contains(string(data), `"homonto"`) {
		t.Fatalf("undo did not merge into the old MCP path: %s (%v)", data, err)
	}
	if got, err := os.ReadFile(old); err != nil || string(got) != string(before) {
		t.Fatalf("original hooks not restored: %v", err)
	}
	for _, name := range []string{"hooks.json", "mcp.json", "AGENTS.md"} {
		if _, err := os.Lstat(filepath.Join(root, ".pi", name)); !os.IsNotExist(err) {
			t.Errorf("undo left .pi/%s: %v", name, err)
		}
	}
}

func TestRecoverSnapshotAcrossPartitionReplacement(t *testing.T) {
	for _, beforeWrite := range []bool{true, false} {
		_, _, e := snapSetup(t)
		path := stateFileName(e.StateDir, "")
		j := snapshot.Journal{
			SchemaVersion: snapshot.SchemaVersion, ApplyID: "interrupted", Status: snapshot.StatusPrepared,
			Partitions: []snapshot.Partition{{Path: path, Before: snapshot.PartitionState(e.State)}},
		}
		e.State.Set("opencode", "setting.theme", "first", "hash")
		if err := saveTrackedPartition(e.StateDir, "", e.State, &j); err != nil {
			t.Fatal(err)
		}
		e.State.Set("opencode", "setting.theme", "second", "hash")
		if err := saveTrackedPartition(e.StateDir, "", e.State, &j); err != nil {
			t.Fatal(err)
		}
		// The committed journal update has not happened yet. Either version
		// of the state file may be on disk at process exit.
		if beforeWrite {
			e.State.Set("opencode", "setting.theme", "first", "hash")
			if err := e.State.Save(e.StateDir); err != nil {
				t.Fatal(err)
			}
		}
		if err := e.RecoverSnapshot(j.ApplyID); err != nil {
			t.Fatalf("before write = %t: %v", beforeWrite, err)
		}
		if got := partitionOf(t, path); len(got) != 0 {
			t.Fatalf("before write = %t: not restored: %+v", beforeWrite, got)
		}
	}
}

func TestRecoverSnapshotRefusesUnexpectedPartitionBeforeDiskWrites(t *testing.T) {
	for _, scenario := range []string{"changed on disk", "unknown repository", "missing after-image"} {
		t.Run(scenario, func(t *testing.T) {
			home, _, e := snapSetup(t)
			file := filepath.Join(home, "managed")
			if err := os.WriteFile(file, []byte("keep"), 0o600); err != nil {
				t.Fatal(err)
			}
			p := snapshot.Partition{Path: stateFileName(e.StateDir, ""), Before: snapshot.PartitionState(e.State)}
			switch scenario {
			case "changed on disk":
				st, err := state.Load(e.StateDir)
				if err != nil {
					t.Fatal(err)
				}
				st.Set("opencode", "setting.theme", "edited", "hash")
				if err := st.Save(e.StateDir); err != nil {
					t.Fatal(err)
				}
			case "unknown repository":
				p.Path = stateFileName(e.StateDir, "missing")
			case "missing after-image":
				e.State.Set("opencode", "setting.theme", "before", "hash")
				p.Before = snapshot.PartitionState(e.State)
				snapshot.ApplyPartition(e.State, nil)
			}
			j := snapshot.Journal{
				SchemaVersion: snapshot.SchemaVersion, ApplyID: "interrupted", Status: snapshot.StatusPrepared,
				Partitions: []snapshot.Partition{p}, Disk: []snapshot.DiskOp{{Kind: snapshot.MutCopy, Path: file}},
			}
			if err := j.Save(e.StateDir); err != nil {
				t.Fatal(err)
			}
			if err := e.RecoverSnapshot(j.ApplyID); err == nil {
				t.Error("recovered over unverified state")
			}
			if data, err := os.ReadFile(file); err != nil || string(data) != "keep" {
				t.Fatalf("disk changed before validation: %q, %v", data, err)
			}
		})
	}
}

func TestRecoverSnapshotRetriesPartialDiskRestore(t *testing.T) {
	home, _, e := snapSetup(t)
	j := snapshot.Journal{SchemaVersion: snapshot.SchemaVersion, ApplyID: "interrupted", Status: snapshot.StatusPrepared}
	blobs := snapshot.NewBlobStore(snapshot.BlobDir(e.StateDir, j.ApplyID))
	id, err := blobs.Put([]byte("original"))
	if err != nil {
		t.Fatal(err)
	}
	copyPath, lock := filepath.Join(home, "copy"), filepath.Join(home, "lock")
	link := filepath.Join(home, "link")
	j.Disk = []snapshot.DiskOp{
		{Kind: snapshot.MutCopy, Path: copyPath},
		{Kind: snapshot.MutLink, Path: link, LinkAfter: "new"},
		{Kind: snapshot.MutRemoteLock, Path: lock},
		{Kind: snapshot.MutCopy, Path: filepath.Join(home, "restored"), Blob: id},
		{Kind: snapshot.MutLink, Path: filepath.Join(home, "restored-link"), Fact: "../original"},
		{Kind: snapshot.MutRemoteLock, Path: filepath.Join(home, "restored-lock"), Blob: id},
	}
	if err := j.Save(e.StateDir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(copyPath, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("new", link); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(lock, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lock, "blocker"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.RecoverSnapshot(j.ApplyID); err == nil {
		t.Fatal("recovery reported success despite the blocked lock removal")
	}
	if err := os.RemoveAll(lock); err != nil {
		t.Fatal(err)
	}
	if err := e.RecoverSnapshot(j.ApplyID); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"restored", "restored-lock"} {
		if got, err := os.ReadFile(filepath.Join(home, name)); err != nil || string(got) != "original" {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
	if got, err := os.Readlink(filepath.Join(home, "restored-link")); err != nil || got != "../original" {
		t.Fatalf("link: %q, %v", got, err)
	}
	if err := e.RecoverSnapshot(j.ApplyID); err == nil || !strings.Contains(err.Error(), "nothing to recover") {
		t.Fatalf("expected a finished journal, got %v", err)
	}
}

// TestSnapshotApplyUndoRestores (S4/S6): a --snapshot apply commits a
// journal; undo restores the pre-apply managed state and disk, and the
// journal is marked rolled-back.
func TestSnapshotApplyUndoRestores(t *testing.T) {
	home, cfg, e := snapSetup(t)
	first, err := e.ApplySnapshot(t.Context(), mustPlan(t, e))
	if err != nil {
		t.Fatalf("baseline apply: %v", err)
	}
	stateFile := filepath.Join(filepath.Dir(cfg), ".homonto", "state.json")
	before, _ := os.ReadFile(stateFile)
	beforeEntries := partitionOf(t, stateFile)

	// A second apply that changes something: edit the config first.
	os.WriteFile(cfg, []byte(`[settings.opencode]
theme = "new-theme"
share = "manual"
`), 0o644)
	e2, err := Build(context.Background(), cfg, home, "homonto")
	if err != nil {
		t.Fatal(err)
	}
	e2.Resolver = &secret.Resolver{Getenv: func(string) string { return "" }, Pass: func(string) (string, error) { return "", nil }}
	sets := mustPlan(t, e2)
	if !hasRealChanges(sets) {
		t.Fatal("expected a change to snapshot")
	}
	id, err := e2.ApplySnapshot(context.Background(), sets)
	if err != nil {
		t.Fatalf("snapshot apply: %v", err)
	}
	j, ok, err := snapshot.Load(e2.StateDir, id)
	if err != nil || !ok {
		t.Fatalf("journal missing: %v %v", ok, err)
	}
	if j.Status != snapshot.StatusCommitted {
		t.Fatalf("journal not committed: %s", j.Status)
	}
	after, _ := os.ReadFile(stateFile)
	if string(after) == string(before) {
		t.Fatal("snapshot apply made no state change")
	}

	// Undo restores the prior managed state.
	if err := e2.UndoSnapshot(id); err != nil {
		t.Fatalf("undo: %v", err)
	}
	restoredEntries := partitionOf(t, stateFile)
	if !equalPartitions(beforeEntries, restoredEntries) {
		t.Fatalf("undo did not restore the prior managed state")
	}
	file := filepath.Join(home, ".config", "opencode", "opencode.jsonc")
	if got, err := os.ReadFile(file); err != nil || !strings.Contains(string(got), "opencode-dark") {
		t.Fatalf("undo did not restore the theme on disk: %s, %v", got, err)
	}
	// The journal is rolled back; a second undo refuses.
	if j, _, _ := snapshot.Load(e2.StateDir, id); j.Status != snapshot.StatusRolledBack {
		t.Fatalf("journal not rolled back: %s", j.Status)
	}
	if err := e2.UndoSnapshot(id); err == nil {
		t.Fatal("undo of a rolled-back journal must refuse")
	}
	if err := e2.UndoSnapshot(first); err != nil {
		t.Fatalf("undo of the preceding snapshot: %v", err)
	}
	if got, err := os.ReadFile(file); err != nil || strings.Contains(string(got), "theme") || strings.Contains(string(got), "share") {
		t.Fatalf("undo left settings it created: %s, %v", got, err)
	}
}

// TestSnapshotUndoRefusesUserEdit (S6/S7): changing a managed value after the
// snapshot makes undo refuse with zero mutation.
func TestSnapshotUndoRefusesUserEdit(t *testing.T) {
	home, cfg, e := snapSetup(t)
	if err := e.Apply(context.Background(), mustPlan(t, e)); err != nil {
		t.Fatal(err)
	}
	// Change the config so the snapshot has something to record.
	os.WriteFile(cfg, []byte(`[settings.opencode]
theme = "new-theme"
share = "manual"
`), 0o644)
	e2, err := Build(context.Background(), cfg, home, "homonto")
	if err != nil {
		t.Fatal(err)
	}
	e2.Resolver = &secret.Resolver{Getenv: func(string) string { return "" }, Pass: func(string) (string, error) { return "", nil }}
	id, err := e2.ApplySnapshot(context.Background(), mustPlan(t, e2))
	if err != nil {
		t.Fatal(err)
	}
	// User edit: change the theme on disk (a managed value).
	stateFile := filepath.Join(filepath.Dir(cfg), ".homonto", "state.json")
	data, _ := os.ReadFile(stateFile)
	os.WriteFile(stateFile, []byte(strings.Replace(string(data), "new-theme", "user-edited", 1)), 0o600)

	if err := e2.UndoSnapshot(id); err == nil {
		t.Fatal("undo over a user edit must refuse")
	}
}

// TestSnapshotFailureRollsBack (S4/S8): a failing snapshot apply rolls back
// and the journal ends rolled-back with no undo possible.
func TestSnapshotFailureRollsBack(t *testing.T) {
	home, cfg, e := snapSetup(t)
	// First a real apply so there is state to preserve.
	if err := e.Apply(context.Background(), mustPlan(t, e)); err != nil {
		t.Fatal(err)
	}
	stateFile := filepath.Join(filepath.Dir(cfg), ".homonto", "state.json")
	before, _ := os.ReadFile(stateFile)
	// Change the config so the snapshot apply has work to fail on.
	os.WriteFile(cfg, []byte(`[settings.opencode]
theme = "new-theme"
share = "manual"
`), 0o644)

	// A secret-bearing change makes the broken resolver actually fail:
	// plain values resolve through without consulting the backend, so the
	// failure must ride a ${...} reference.
	os.WriteFile(cfg, []byte(`[settings.opencode]
theme = "new-theme"

provider = { sec = { options = { apiKey = "${SNP_TOKEN}" } } }
`), 0o644)

	// A broken resolver makes the snapshot apply fail before any write.
	e2, err := Build(context.Background(), cfg, home, "homonto")
	if err != nil {
		t.Fatal(err)
	}
	e2.Resolver = &secret.Resolver{Getenv: func(string) string { return "" }, Pass: func(string) (string, error) { return "", os.ErrPermission }}
	if _, err := e2.ApplySnapshot(context.Background(), mustPlan(t, e2)); err == nil {
		t.Fatal("broken resolver must fail the apply")
	}
	after, _ := os.ReadFile(stateFile)
	if string(after) != string(before) {
		t.Fatal("failed snapshot apply mutated state")
	}
	// The journal exists and is rolled back (rollback ran), or prepared
	// (recover needed) — either way state is intact.
	ids, err := snapshot.List(e2.StateDir)
	if err != nil || len(ids) == 0 {
		t.Fatalf("no journal after failure: %v %v", ids, err)
	}
}

// TestPlainApplyLeavesNoJournal (S4): the default apply path never creates a
// journal or snapshot — ADR 0004 semantics stand.
func TestPlainApplyLeavesNoJournal(t *testing.T) {
	_, _, e := snapSetup(t)
	if err := e.Apply(context.Background(), mustPlan(t, e)); err != nil {
		t.Fatal(err)
	}
	ids, err := snapshot.List(e.StateDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 0 {
		t.Fatalf("plain apply created snapshots: %v", ids)
	}
	if _, err := os.Stat(filepath.Join(e.StateDir, "snapshots")); err == nil {
		t.Fatal("plain apply created the snapshots dir")
	}
}

// TestSnapshotRetention (S3): only the latest 10 committed journals are kept.
func TestSnapshotRetention(t *testing.T) {
	home, cfg, _ := snapSetup(t)
	for i := 0; i < 12; i++ {
		e2, err := Build(context.Background(), cfg, home, "homonto")
		if err != nil {
			t.Fatal(err)
		}
		e2.Resolver = &secret.Resolver{Getenv: func(string) string { return "" }, Pass: func(string) (string, error) { return "", nil }}
		_, err = e2.ApplySnapshot(context.Background(), mustPlan(t, e2))
		if err != nil {
			t.Fatalf("snapshot %d: %v", i, err)
		}
		if i == 0 {
			if err := snapshot.Retain(e2.StateDir, 10); err != nil {
				t.Fatal(err)
			}
		}
		// Seed a retained-first state: after 12, at most 10 committed remain.
		if i == 11 {
			if err := snapshot.Retain(e2.StateDir, 10); err != nil {
				t.Fatal(err)
			}
			ids, err := snapshot.List(e2.StateDir)
			if err != nil {
				t.Fatal(err)
			}
			if len(ids) > 10 {
				t.Fatalf("retention kept %d journals", len(ids))
			}
		}
	}
}

// TestSnapshotLinkUndo (S8 disk): snapshot+undo restores a managed link's
// target after a config-driven relink.
func TestSnapshotLinkUndo(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	os.MkdirAll(filepath.Join(repo, "homonto", "skills", "demo"), 0o755)
	os.WriteFile(filepath.Join(repo, "homonto", "skills", "demo", "SKILL.md"), []byte("# demo\n"), 0o644)
	cfg := filepath.Join(repo, "homonto.toml")
	os.WriteFile(cfg, []byte("[skills.demo]\nsource = \"builtin:handoff\"\nscope = \"project\"\n"), 0o644)

	e, err := Build(context.Background(), cfg, home, filepath.Join(repo, "homonto"))
	if err != nil {
		t.Fatal(err)
	}
	e.Resolver = &secret.Resolver{Getenv: func(string) string { return "" }, Pass: func(string) (string, error) { return "", nil }}
	if err := e.Apply(context.Background(), mustPlan(t, e)); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(repo, ".opencode", "skills", "demo")
	targetBefore, _ := os.Readlink(link)

	// Re-apply as snapshot: the link already points at content; the snapshot
	// records no change, but a second snapshot with a real change (a new setting)
	// then undo restores the link untouched.
	e2, err := Build(context.Background(), cfg, home, filepath.Join(repo, "homonto"))
	if err != nil {
		t.Fatal(err)
	}
	e2.Resolver = &secret.Resolver{Getenv: func(string) string { return "" }, Pass: func(string) (string, error) { return "", nil }}
	id, err := e2.ApplySnapshot(context.Background(), mustPlan(t, e2))
	if err != nil {
		t.Fatal(err)
	}
	if err := e2.UndoSnapshot(id); err != nil {
		t.Fatal(err)
	}
	targetAfter, _ := os.Readlink(link)
	if targetAfter != targetBefore {
		t.Fatalf("undo changed the link target: %q -> %q", targetBefore, targetAfter)
	}
}

func commandProjector(t *testing.T, repo, home, scope string) *Projector {
	t.Helper()
	cfg := filepath.Join(repo, "homonto.toml")
	if err := os.WriteFile(cfg, []byte("[commands.handoff]\nsource = \"builtin:handoff\"\nscope = \""+scope+"\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e, err := Build(t.Context(), cfg, home, filepath.Join(repo, "homonto"))
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func commandSnapshot(t *testing.T) (*Projector, string, string) {
	t.Helper()
	e := commandProjector(t, t.TempDir(), t.TempDir(), "project")
	id, err := e.ApplySnapshot(t.Context(), mustPlan(t, e))
	if err != nil {
		t.Fatal(err)
	}
	link, _ := recordedLinkDst(e, "opencode", "command.handoff")
	if _, err := os.Readlink(link); err != nil {
		t.Fatalf("apply created no link: %v", err)
	}
	return e, id, link
}

func TestRecoverSnapshotRefusesForeignLinkBeforeApply(t *testing.T) {
	repo := t.TempDir()
	e := commandProjector(t, repo, t.TempDir(), "project")
	j := snapshot.Journal{
		SchemaVersion: snapshot.SchemaVersion, ApplyID: "interrupted", Status: snapshot.StatusPrepared,
		Partitions: []snapshot.Partition{{Path: stateFileName(e.StateDir, ""), Before: snapshot.PartitionState(e.State)}},
	}
	blobs := snapshot.NewBlobStore(snapshot.BlobDir(e.StateDir, j.ApplyID))
	if err := recordDiskBefore(e, mustPlan(t, e), blobs, &j); err != nil {
		t.Fatal(err)
	}
	if err := j.Save(e.StateDir); err != nil {
		t.Fatal(err)
	}
	// The process stopped after preparing the journal but before Apply.
	link := filepath.Join(repo, ".opencode", "command", "handoff.md")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("mine", link); err != nil {
		t.Fatal(err)
	}
	if err := e.RecoverSnapshot(j.ApplyID); err == nil {
		t.Fatal("recovery accepted a foreign link")
	}
	if got, err := os.Readlink(link); err != nil || got != "mine" {
		t.Fatalf("recovery touched the foreign link: %q, %v", got, err)
	}
}

func TestSnapshotUndoScopeSwitchRefusesNewLinkAtOldPath(t *testing.T) {
	home, repo := t.TempDir(), t.TempDir()
	e := commandProjector(t, repo, home, "project")
	if err := e.Apply(t.Context(), mustPlan(t, e)); err != nil {
		t.Fatal(err)
	}
	old, _ := recordedLinkDst(e, "opencode", "command.handoff")
	e = commandProjector(t, repo, home, "user")
	id, err := e.ApplySnapshot(t.Context(), mustPlan(t, e))
	if err != nil {
		t.Fatal(err)
	}
	current, _ := recordedLinkDst(e, "opencode", "command.handoff")
	if err := os.Symlink("mine", old); err != nil {
		t.Fatal(err)
	}
	if err := e.UndoSnapshot(id); err == nil {
		t.Fatal("undo accepted a new link at the vacated path")
	}
	if got, err := os.Readlink(old); err != nil || got != "mine" {
		t.Fatalf("undo touched the new link: %q, %v", got, err)
	}
	if _, err := os.Readlink(current); err != nil {
		t.Fatalf("undo already removed the active link: %v", err)
	}
	if err := os.Remove(old); err != nil {
		t.Fatal(err)
	}
	if err := e.UndoSnapshot(id); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Readlink(old); err != nil {
		t.Fatalf("old link not restored: %v", err)
	}
	if _, err := os.Lstat(current); !os.IsNotExist(err) {
		t.Fatalf("new link not removed: %v", err)
	}
}

func TestSnapshotUndoRemovesCreatedLink(t *testing.T) {
	e, id, link := commandSnapshot(t)
	if err := e.UndoSnapshot(id); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Fatalf("undo left the link it created: %v", err)
	}
}

func TestSnapshotUndoKeepsFileThatReplacedLink(t *testing.T) {
	e, id, link := commandSnapshot(t)
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(link, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := e.UndoSnapshot(id); err == nil {
		t.Error("undo over a user's file must refuse")
	}
	// Recovery has no after-image to compare, so the restore guards itself.
	j, _, err := snapshot.Load(e.StateDir, id)
	if err != nil {
		t.Fatal(err)
	}
	if err := restoreAll(e, j, false); err == nil {
		t.Error("restore over a user's file must refuse")
	}
	if data, err := os.ReadFile(link); err != nil || string(data) != "mine" {
		t.Fatalf("user's file was touched: %q, %v", data, err)
	}
}

func TestSnapshotUndoRefusesEditedHarnessFile(t *testing.T) {
	home, _, e := snapSetup(t)
	id, err := e.ApplySnapshot(t.Context(), mustPlan(t, e))
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(home, ".config", "opencode", "opencode.jsonc")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(data), "opencode-dark", "user-edited", 1)
	if edited == string(data) {
		t.Fatalf("theme not projected: %s", data)
	}
	if err := os.WriteFile(file, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.UndoSnapshot(id); err == nil {
		t.Error("undo over an edited setting must refuse")
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != edited {
		t.Fatalf("user's edit was changed: %s, %v", got, err)
	}
}

func TestSnapshotUndoChecksVacatedSettingBeforeWriting(t *testing.T) {
	home, cfg, e := snapSetup(t)
	if err := e.Apply(t.Context(), mustPlan(t, e)); err != nil {
		t.Fatal(err)
	}
	// Applying a command in place of the settings removes both managed keys.
	e = commandProjector(t, filepath.Dir(cfg), home, "project")
	id, err := e.ApplySnapshot(t.Context(), mustPlan(t, e))
	if err != nil {
		t.Fatal(err)
	}
	link, _ := recordedLinkDst(e, "opencode", "command.handoff")
	file := filepath.Join(home, ".config", "opencode", "opencode.jsonc")
	const edited = `{"theme":"user-edited","unmanaged":true}`
	if err := os.WriteFile(file, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.UndoSnapshot(id); err == nil {
		t.Fatal("undo accepted a new value at the vacated key")
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != edited {
		t.Fatalf("undo changed the user's settings: %s, %v", got, err)
	}
	if _, err := os.Readlink(link); err != nil {
		t.Fatalf("undo already removed the command: %v", err)
	}
	if err := os.WriteFile(file, []byte(`{"unmanaged":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.UndoSnapshot(id); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(file); err != nil || !strings.Contains(string(got), "opencode-dark") || !strings.Contains(string(got), "unmanaged") {
		t.Fatalf("undo did not merge the original settings: %s, %v", got, err)
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Fatalf("undo left the command behind: %v", err)
	}
}

func TestSnapshotUndoLeavesAdoptedSetting(t *testing.T) {
	home, _, e := snapSetup(t)
	file := filepath.Join(home, ".config", "opencode", "opencode.jsonc")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(`{"theme":"opencode-dark"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	id, err := e.ApplySnapshot(t.Context(), mustPlan(t, e))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.UndoSnapshot(id); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(got), "opencode-dark") || strings.Contains(string(got), "share") {
		t.Fatalf("undo must keep the adopted theme and remove only the created key: %s, %v", got, err)
	}
}

func hasRealChanges(sets []adapter.ChangeSet) bool {
	for _, cs := range sets {
		for _, c := range cs.Changes {
			if c.Action != "noop" && c.Action != "adopt" {
				return true
			}
		}
	}
	return false
}

func TestSnapshotUndoAntigravityPlugin(t *testing.T) {
	root := t.TempDir()
	cfg := writeClaudeConfig(t, root, `harnesses=["antigravity"]
[engines.to]
source="builtin:to"
scope="project"
`)
	e, err := Build(t.Context(), cfg, t.TempDir(), "homonto")
	if err != nil {
		t.Fatal(err)
	}
	id, err := e.ApplySnapshot(t.Context(), mustPlan(t, e))
	if err != nil {
		t.Fatal(err)
	}
	plugin := filepath.Join(root, ".agents/plugins/homonto")
	files := []string{"plugin.json", "hooks.json", "mcp_config.json", "rules/AGENTS.md"}
	for _, name := range files {
		if _, err := os.Stat(filepath.Join(plugin, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.UndoSnapshot(id); err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if _, err := os.Lstat(filepath.Join(plugin, name)); !os.IsNotExist(err) {
			t.Errorf("undo left %s: %v", name, err)
		}
	}
	if keys := e.State.Keys("antigravity"); len(keys) != 0 {
		t.Errorf("undo retained %v", keys)
	}
}

func TestSnapshotUndoAntigravityRemoval(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	build := func(doc string) *Projector {
		e, err := Build(t.Context(), writeClaudeConfig(t, root, doc), home, "homonto")
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	e := build(`harnesses=["antigravity"]
[engines.to]
source="builtin:to"
scope="project"
`)
	if err := e.Apply(t.Context(), mustPlan(t, e)); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ".agents/plugins/homonto/hooks.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	e = build(`harnesses=["antigravity"]`)
	id, err := e.ApplySnapshot(t.Context(), mustPlan(t, e))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("plugin not removed: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.UndoSnapshot(id); err == nil {
		t.Fatal("accepted replacement at vacated path")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "mine" {
		t.Fatal("replacement changed")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := e.UndoSnapshot(id); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != string(before) {
		t.Fatal("removed plugin not restored")
	}
}

func TestSnapshotUndoRemovedHarness(t *testing.T) {
	home, cfg, e := snapSetup(t)
	if err := e.Apply(t.Context(), mustPlan(t, e)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, []byte(`harnesses=["claude"]`), 0o600); err != nil {
		t.Fatal(err)
	}
	rebuild := func() *Projector {
		p, err := Build(t.Context(), cfg, home, "homonto")
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	e = rebuild()
	id, err := e.ApplySnapshot(t.Context(), mustPlan(t, e))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, ".config/opencode/opencode.jsonc")
	e = rebuild()
	if e.adapterFor("opencode") != nil {
		t.Fatal("expected removed adapter")
	}
	if err := e.UndoSnapshot(id); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(got), "opencode-dark") || len(e.State.Keys("opencode")) == 0 {
		t.Fatalf("missing restored setting: %s %v", got, err)
	}
}

func TestSnapshotRejectsUnknownEffectBeforeWriting(t *testing.T) {
	_, _, e := snapSetup(t)
	sets := mustPlan(t, e)
	sets = append(sets, adapter.ChangeSet{Tool: "opencode", Changes: []adapter.Change{{Key: "new-kind.example", Action: adapter.ActionCreate}}})
	if id, err := e.ApplySnapshot(t.Context(), sets); err == nil || id != "" || !strings.Contains(err.Error(), "unknown effect") {
		t.Fatalf("unexpected result %q %v", id, err)
	}
	if _, err := os.Stat(e.CatalogRoot); !os.IsNotExist(err) {
		t.Fatalf("catalog was touched: %v", err)
	}
}

func TestSnapshotLegacySharedEntryWire(t *testing.T) {
	// The schema-1 checkpoint must retain both empty containers after an undo.
	var j snapshot.Journal
	if err := json.Unmarshal([]byte(`{"mcp":[{"path":"settings.json","format":"mcp","keepMap":true,"keepFile":true,"after":"managed"}]}`), &j); err != nil {
		t.Fatal(err)
	}
	if len(j.Entries) != 1 || !j.Entries[0].KeepMap || !j.Entries[0].KeepFile || j.Entries[0].After != "managed" {
		t.Fatalf("lost original checkpoint: %+v", j.Entries)
	}
}

func TestSnapshotAdapterRoundTrip(t *testing.T) {
	for _, host := range config.HarnessIDs() {
		t.Run(host, func(t *testing.T) {
			root, home := t.TempDir(), t.TempDir()
			build := func(scope string) *Projector {
				doc := "harnesses = ['" + host + "']\n"
				source := "handoff"
				if scope == "update" {
					source = "grilling"
					scope = "project"
				}
				if scope != "" {
					doc += "[skills.handoff]\nsource='builtin:" + source + "'\nscope='" + scope + "'\n"
				}
				cfg := writeClaudeConfig(t, root, doc)
				e, err := Build(t.Context(), cfg, home, "homonto")
				if err != nil {
					t.Fatal(err)
				}
				return e
			}
			e := build("project")
			id, err := e.ApplySnapshot(t.Context(), mustPlan(t, e))
			if err != nil {
				t.Fatal(err)
			}
			created, ok := recordedLinkDst(e, host, "skill.handoff")
			if !ok {
				t.Fatal("missing new skill")
			}
			if err := e.UndoSnapshot(id); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Lstat(created); !os.IsNotExist(err) || len(e.State.Keys(host)) != 0 {
				t.Fatal("installation survived undo")
			}
			e = build("project")
			if err := e.Apply(t.Context(), mustPlan(t, e)); err != nil {
				t.Fatal(err)
			}
			before := snapshot.PartitionState(e.State)
			old, ok := recordedLinkDst(e, host, "skill.handoff")
			if !ok {
				t.Fatal("missing projected skill")
			}
			target, err := os.Readlink(old)
			if err != nil {
				t.Fatal(err)
			}
			for _, tc := range []struct{ scope, mode string }{{"update", "undo"}, {"user", "undo"}, {"", "undo"}, {"user", "rollback"}, {"", "recover"}} {
				e = build(tc.scope)
				id, err := e.ApplySnapshot(t.Context(), mustPlan(t, e))
				if err != nil {
					t.Fatal(err)
				}
				dst, _ := recordedLinkDst(e, host, "skill.handoff")
				if tc.scope == "update" {
					if got, err := os.Readlink(old); err != nil || got == target {
						t.Fatalf("link not updated: %s %v", got, err)
					}
				} else if _, err := os.Lstat(old); !os.IsNotExist(err) {
					t.Fatalf("%s: old path not vacated: %v", tc.mode, err)
				}
				if tc.mode != "undo" {
					j, ok, err := snapshot.Load(e.StateDir, id)
					if err != nil || !ok {
						t.Fatalf("missing journal: %v", err)
					}
					j.Status = snapshot.StatusPrepared
					if err := j.Save(e.StateDir); err != nil {
						t.Fatal(err)
					}
				}
				switch tc.mode {
				case "undo":
					err = e.UndoSnapshot(id)
				case "recover":
					err = e.RecoverSnapshot(id)
				case "rollback":
					err = e.RollbackSnapshot(id)
				}
				if err != nil {
					t.Fatalf("%s: %v", tc.mode, err)
				}
				if got, err := os.Readlink(old); err != nil || got != target {
					t.Fatalf("%s: restored %q: %v", tc.mode, got, err)
				}
				if dst != "" && dst != old {
					if _, err := os.Lstat(dst); !os.IsNotExist(err) {
						t.Errorf("left relocated link %s", dst)
					}
				}
				if !snapshot.EqualEntries(before, partitionOf(t, stateFileName(e.StateDir, ""))) {
					t.Fatalf("%s: state differs", tc.mode)
				}
			}
		})
	}
}

func TestSnapshotMultiHostEditBlocksAllRestores(t *testing.T) {
	root := t.TempDir()
	cfg := writeClaudeConfig(t, root, `harnesses=["generic","antigravity"]
[settings.generic]
preset="pi"
[engines.to]
source="builtin:to"
scope="project"
`)
	e, err := Build(t.Context(), cfg, t.TempDir(), "homonto")
	if err != nil {
		t.Fatal(err)
	}
	id, err := e.ApplySnapshot(t.Context(), mustPlan(t, e))
	if err != nil {
		t.Fatal(err)
	}
	pi := filepath.Join(root, ".pi/hooks.json")
	before, err := os.ReadFile(pi)
	if err != nil {
		t.Fatal(err)
	}
	ag := filepath.Join(root, ".agents/plugins/homonto/hooks.json")
	if err := os.WriteFile(ag, []byte("user edit"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.UndoSnapshot(id); err == nil {
		t.Fatal("accepted foreign edit")
	}
	for path, want := range map[string]string{pi: string(before), ag: "user edit"} {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Errorf("changed %s: %v", path, err)
		}
	}
}

func TestSnapshotUndoReopensRemovedHosts(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	build := func(doc string) *Projector {
		p, err := Build(t.Context(), writeClaudeConfig(t, root, doc), home, "homonto")
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	e := build(`harnesses=["antigravity","opencode"]
[engines.to]
source="builtin:to"
targets=["antigravity"]
scope="project"
[settings.opencode]
theme="before"
`)
	if err := e.Apply(t.Context(), mustPlan(t, e)); err != nil {
		t.Fatal(err)
	}
	before := snapshot.PartitionState(e.State)
	plugin := filepath.Join(root, ".agents/plugins/homonto/hooks.json")
	original, err := os.ReadFile(plugin)
	if err != nil {
		t.Fatal(err)
	}
	const removed = `harnesses=["claude"]`
	e = build(removed)
	id, err := e.ApplySnapshot(t.Context(), mustPlan(t, e))
	if err != nil {
		t.Fatal(err)
	}
	e = build(removed)
	if err := e.UndoSnapshot(id); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(plugin); err != nil || string(got) != string(original) {
		t.Fatal("plugin not restored")
	}
	if got, err := os.ReadFile(filepath.Join(home, ".config/opencode/opencode.jsonc")); err != nil || !strings.Contains(string(got), "before") {
		t.Fatal("setting not restored")
	}
	if !snapshot.EqualEntries(before, partitionOf(t, stateFileName(e.StateDir, ""))) {
		t.Fatal("restored state differs")
	}
}
