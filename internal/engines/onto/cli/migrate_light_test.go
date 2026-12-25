package ontocli

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/engines/onto/state"
)

func TestMigrateLightHistoricalWorkspace(t *testing.T) {
	root := prepWorkspace(t)
	writeFile(t, filepath.Join(root, "homonto.toml"), "[workflow]\nroot = 'records'\n[engines.onto]\n")
	changes := filepath.Join(root, "records", "changes")
	dir := filepath.Join(changes, "checkout")
	writeFile(t, filepath.Join(dir, "onto-state.yaml"), `schema_version: 3
change: checkout
id: original-id
workflow: light
phase: close
base_ref: abc123
base_branch: release
repos: [shop]
proposal_approved: reduced review
build_mode: direct
tdd_mode: tdd
verify: {scale: light, result: pass, heads: {shop: abc123}}
close: {merged: true}
close_confirmed: ready
guides: updated
`)
	writeFile(t, filepath.Join(dir, "proposal.md"), "Fix checkout\n")
	writeFile(t, filepath.Join(dir, "tasks.md"), "- [x] Reproduce and fix\n")
	writeFile(t, filepath.Join(dir, "verification.md"), "Result: pass\n")
	writeFile(t, filepath.Join(changes, "payment", "onto-state.yaml"), `schema_version: 3
change: payment
workflow: full
phase: close
approach_confirmed: approved
build_mode: direct
verify: {scale: light, result: pass}
`)
	for name, extra := range map[string]string{
		"current": "workflow: full\n", "cancelled": "workflow: light\nabandoned: true\n",
		"archive/old": "workflow: light\narchived: true\n",
	} {
		writeFile(t, filepath.Join(changes, name, "onto-state.yaml"),
			"schema_version: 3\nphase: close\nchange: "+filepath.Base(name)+"\n"+extra)
	}
	before := treeSnapshot(t, root)
	out, err := runOnto(t, "migrate-light", "--all", "--dry-run", "--dir", root)
	if err != nil || !strings.Contains(out, "checkout: would upgrade to full (phase: design)") ||
		!strings.Contains(out, "payment: would upgrade to full (phase: verify)") || strings.Count(out, "\n") != 2 {
		t.Fatalf("preview: %s (%v)", out, err)
	}
	if !reflect.DeepEqual(before, treeSnapshot(t, root)) {
		t.Fatal("preview modified workspace")
	}
	before = treeSnapshot(t, changes)
	if _, err := runOnto(t, "migrate-light", "--all", "--dir", root); err != nil {
		t.Fatal(err)
	}
	after := treeSnapshot(t, changes)
	for _, name := range []string{"checkout", "payment"} {
		delete(before, filepath.Join(name, "onto-state.yaml"))
		delete(after, filepath.Join(name, "onto-state.yaml"))
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatal("migration touched artifacts, full changes or terminal records")
	}
	st, err := ontostate.LoadChange(dir)
	if err != nil || st.Workflow != "full" || st.Phase != "design" || st.ID != "original-id" ||
		st.BaseRef != "abc123" || st.BaseBranch != "release" || !reflect.DeepEqual(st.Repos, []string{"shop"}) ||
		st.ProposalApproved != "" || st.Verify.Result != "pending" || len(st.Verify.Heads) != 0 ||
		st.Close.Merged || st.CloseConfirmed != "" {
		t.Fatalf("upgraded checkout: %+v (%v)", st, err)
	}
	next, err := inspectNext(root, "checkout")
	if err != nil || next.Skill != "onto-design" || next.Blocker == "workflow-upgrade" {
		t.Fatalf("cannot resume full design: %+v (%v)", next, err)
	}
	st, err = ontostate.LoadChange(filepath.Join(changes, "payment"))
	if err != nil || st.Phase != "verify" || st.Verify.Result != "pending" || st.Verify.Scale != "full" ||
		st.ApproachConfirmed != "approved" || st.BuildMode != "direct" {
		t.Fatalf("verification-only migration: %+v (%v)", st, err)
	}
	before = treeSnapshot(t, changes)
	out, err = runOnto(t, "migrate-light", "--all", "--dir", root)
	if err != nil || !strings.Contains(out, "No light changes") || !reflect.DeepEqual(before, treeSnapshot(t, changes)) {
		t.Fatalf("retry should be a no-op: %s (%v)", out, err)
	}
}

func TestMigrateLightPreflightsSelection(t *testing.T) {
	root := prepWorkspace(t)
	seedChange(t, root, "first", "build")
	mutateState(t, root, "first", func(st *ontostate.State) { st.Workflow = "light" })
	seedChange(t, root, "second", "build")
	mutateState(t, root, "second", func(st *ontostate.State) { st.Change = "wrong" })
	before := treeSnapshot(t, changesDir(root))
	for _, args := range [][]string{{}, {"first", "--all"}, {"--all"}, {"--all", "--dry-run"}} {
		if _, err := runOnto(t, append([]string{"migrate-light", "--dir", root}, args...)...); err == nil {
			t.Fatalf("accepted %v", args)
		}
		if !reflect.DeepEqual(before, treeSnapshot(t, changesDir(root))) {
			t.Fatalf("%v wrote a partial migration", args)
		}
	}
	if _, err := runOnto(t, "migrate-light", "first", "--dir", root); err != nil {
		t.Fatal(err)
	}
	st, err := ontostate.LoadChange(filepath.Join(changesDir(root), "first"))
	if err != nil || st.Workflow != "full" || st.Phase != "design" {
		t.Fatalf("named migration: %+v (%v)", st, err)
	}
}
