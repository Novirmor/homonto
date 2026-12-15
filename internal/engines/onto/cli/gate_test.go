package ontocli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/engines/onto/state"
)

func TestGatePredictsAdvance(t *testing.T) {
	for _, tc := range []struct {
		name, phase, issue string
		blocking           bool
	}{
		{"missing design", "design", "missing-design.md", true},
		{"dependency", "design", "dependencies", true},
		{"unfinished task", "build", "tasks", true},
		{"execution choices", "build", "build-mode", false},
		{"uncommitted source before verify", "build", "dirty-worktree", false},
		{"uncommitted source at verify", "verify", "dirty-worktree", true},
		{"stale pass", "verify", "verify-result", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := prepWorkspace(t)
			seedChange(t, root, "demo", tc.phase)
			dir := filepath.Join(root, "docs", "changes", "demo")
			mutateState(t, root, "demo", func(st *ontostate.State) {
				st.ApproachConfirmed, st.Isolation = "confirmed", "branch"
				if tc.issue == "dependencies" {
					st.Deps = []string{"unfinished"}
				}
			})
			writeFile(t, filepath.Join(dir, "tasks.md"), "- [x] done\n")
			switch tc.issue {
			case "missing-design.md":
				if err := os.Remove(filepath.Join(dir, "design.md")); err != nil {
					t.Fatal(err)
				}
			case "tasks":
				writeFile(t, filepath.Join(dir, "tasks.md"), "- [ ] unfinished\n")
			}
			if tc.phase == "verify" {
				writeFile(t, filepath.Join(dir, "verification.md"), "Result: pass\n")
				if _, err := runOnto(t, "set", "verify-result", "demo", "pass", "--dir", root); err != nil {
					t.Fatal(err)
				}
			}
			commitAll(t, root, "prepare change")
			if tc.issue == "dirty-worktree" || tc.issue == "verify-result" {
				writeFile(t, filepath.Join(root, "source"), "later edit\n")
				if tc.issue == "verify-result" {
					commitAll(t, root, "change verified source")
				}
			}
			out, err := runOnto(t, "gate", "demo", "--json", "--dir", root)
			var gates []struct {
				ID       string `json:"id"`
				Blocking *bool  `json:"blocking"`
			}
			if err != nil || json.Unmarshal([]byte(out), &gates) != nil {
				t.Fatalf("gate: %s %v", out, err)
			}
			found, blocked := false, false
			for _, g := range gates {
				if g.Blocking == nil {
					t.Fatalf("unclassified gate: %s", out)
				}
				found = found || (g.ID == tc.issue && *g.Blocking == tc.blocking)
				blocked = blocked || *g.Blocking
			}
			if !found || blocked != tc.blocking {
				t.Errorf("expected %s blocking=%v, got %s", tc.issue, tc.blocking, out)
			}
			if _, err := runOnto(t, "advance", "demo", "--dir", root); (err != nil) != tc.blocking {
				t.Errorf("advance: %v, want blocked=%v", err, tc.blocking)
			}
		})
	}
}

func TestGateStateAndHandoffDistinguishBlockersFromAdvice(t *testing.T) {
	root := prepWorkspace(t)
	seedChange(t, root, "demo", "build")
	dir := filepath.Join(root, "docs", "changes", "demo")
	read := func(command string, dst any) {
		t.Helper()
		out, err := runOnto(t, command, "demo", "--json", "--dir", root)
		if err != nil || json.Unmarshal([]byte(out), dst) != nil {
			t.Fatalf("%s: %s %v", command, out, err)
		}
	}
	for _, checked := range []bool{false, true} {
		item := "- [ ] unfinished\n"
		if checked {
			item = "- [x] done\n"
		}
		writeFile(t, filepath.Join(dir, "tasks.md"), item)
		commitAll(t, root, "update checklist")
		var gates []pendingGate
		var state struct {
			Gates []pendingGate `json:"pending_gates"`
		}
		var recovery struct {
			Gates    []pendingGate `json:"pendingGates"`
			Next     []string      `json:"nextArgv"`
			Commands []string      `json:"setCommands"`
		}
		read("gate", &gates)
		read("state", &state)
		read("handoff", &recovery)
		want := "build-mode,tdd-mode"
		if !checked {
			want = "tasks," + want
		}
		for _, entries := range [][]pendingGate{gates, state.Gates} {
			if strings.Join(gateIDs(entries), ",") != want {
				t.Fatalf("checked=%v: got %+v, want %s", checked, entries, want)
			}
			for _, entry := range entries {
				if entry.ID == "tasks" {
					if !entry.Blocking || entry.Kind != "blocker" || entry.SetCommand != "" {
						t.Errorf("invalid checklist blocker: %+v", entry)
					}
				} else if entry.Blocking || entry.Kind != "decision" || entry.SetCommand == "" {
					t.Errorf("invalid build advice: %+v", entry)
				}
			}
		}
		if len(recovery.Next) < 2 || recovery.Next[1] != "state" || len(recovery.Commands) != 0 {
			t.Fatalf("handoff suggested a mutation: %+v", recovery)
		}
		if checked && len(recovery.Gates) != 0 || !checked && strings.Join(gateIDs(recovery.Gates), ",") != "tasks" {
			t.Fatalf("handoff blockers: %+v", recovery.Gates)
		}
	}
}

func gateIDs(gs []pendingGate) []string {
	var ids []string
	for _, g := range gs {
		ids = append(ids, g.ID)
	}
	return ids
}

func TestPendingGates_ByPhaseAndState(t *testing.T) {
	// full open with no token → the proposal-approved judgment gate.
	if ids := gateIDs(pendingGates("c", ontostate.State{Phase: "open", Workflow: "full"})); strings.Join(ids, ",") != "proposal-approved" {
		t.Errorf("full open gates = %v, want [proposal-approved]", ids)
	}
	// a preset open never gates proposal approval.
	if ids := gateIDs(pendingGates("c", ontostate.State{Phase: "open", Workflow: "light"})); len(ids) != 0 {
		t.Errorf("fix open gates = %v, want none", ids)
	}
	// full design with nothing recorded → approach first, then isolation.
	if ids := gateIDs(pendingGates("c", ontostate.State{Phase: "design", Workflow: "full"})); strings.Join(ids, ",") != "approach-confirmed,isolation" {
		t.Errorf("design gates = %v, want [approach-confirmed isolation]", ids)
	}
	// design with both answered → no gate.
	if ids := gateIDs(pendingGates("c", ontostate.State{Phase: "design", Workflow: "full", Isolation: "branch", ApproachConfirmed: "2026-07-22 ok"})); len(ids) != 0 {
		t.Errorf("design/answered gates = %v, want none", ids)
	}
	// a preset design gates isolation only.
	if ids := gateIDs(pendingGates("c", ontostate.State{Phase: "design", Workflow: "light"})); strings.Join(ids, ",") != "isolation" {
		t.Errorf("tweak design gates = %v, want [isolation]", ids)
	}
	// build with nothing recorded → build-mode + tdd-mode.
	if ids := gateIDs(pendingGates("c", ontostate.State{Phase: "build"})); strings.Join(ids, ",") != "build-mode,tdd-mode" {
		t.Errorf("build gates = %v, want [build-mode tdd-mode]", ids)
	}
	// full close missing everything → prepare guides/integration, validate, then merge.
	full := ontostate.State{Phase: "close", Workflow: "full"}
	if ids := gateIDs(pendingGates("c", full)); strings.Join(ids, ",") != "verify-result,guides,base-ref,base-branch,integration,close-confirmed,close-merged" {
		t.Errorf("full close gates = %v, want [verify-result guides base-ref base-branch integration close-confirmed close-merged]", ids)
	}
	// a tweak close does not gate guides but does gate confirmation.
	tweak := ontostate.State{Phase: "close", Workflow: "light", BaseRef: "abc123", BaseBranch: "main", Verify: ontostate.Verify{Result: "pass"}, Close: ontostate.Close{Merged: true}, Integration: "merge"}
	if ids := gateIDs(pendingGates("c", tweak)); strings.Join(ids, ",") != "close-confirmed" {
		t.Errorf("resolved tweak close gates = %v, want [close-confirmed]", ids)
	}
	if ids := gateIDs(pendingGates("c", ontostate.State{Phase: "close", Workflow: "light", BaseRef: "abc123", BaseBranch: "main", Verify: ontostate.Verify{Result: "pass"}, Close: ontostate.Close{Merged: true}, Integration: "merge", CloseConfirmed: "2026-07-22 ok"})); len(ids) != 0 {
		t.Errorf("fully answered tweak close gates = %v, want none", ids)
	}
}

func TestGateCommand_JSONAndHuman(t *testing.T) {
	dir := prepWorkspace(t)
	seedCloseState(t, dir, ontostate.State{
		Change: "demo", Workflow: "full", Phase: "close", Created: "2026-07-10",
		Verify: ontostate.Verify{Result: "pass"}, Close: ontostate.Close{Merged: true}, Guides: "updated",
		CloseConfirmed: "reviewed", Integration: "", // the only pending decision
	})

	// JSON carries the structured schema a dialog renders.
	jout, err := runOnto(t, "gate", "demo", "--dir", dir, "--json")
	if err != nil {
		t.Fatalf("gate --json: %v", err)
	}
	for _, want := range []string{`"id": "integration"`, `"set_command"`, `"merge"`, `"pr"`} {
		if !strings.Contains(jout, want) {
			t.Errorf("gate --json missing %q:\n%s", want, jout)
		}
	}
	// Human form names the set command.
	hout, err := runOnto(t, "gate", "demo", "--dir", dir)
	if err != nil {
		t.Fatalf("gate: %v", err)
	}
	if !strings.Contains(hout, "onto set integration demo") {
		t.Errorf("gate human output missing set command:\n%s", hout)
	}
}

func TestPendingGatesExposeAutonomousDefaults(t *testing.T) {
	build := pendingGates("demo", ontostate.State{Phase: "build"})
	if len(build) != 2 || len(build[0].Options) != 2 || !build[0].Options[1].Recommended || build[0].Options[0].Recommended {
		t.Fatalf("build mode must recommend subagent execution when available: %#v", build)
	}
	close := pendingGates("demo", ontostate.State{
		Phase: "close", Workflow: "light", BaseRef: "abc123", BaseBranch: "main", CloseConfirmed: "reviewed",
		Verify: ontostate.Verify{Result: "pass"}, Close: ontostate.Close{Merged: true},
	})
	if len(close) != 1 || close[0].ID != "integration" || !close[0].Options[0].Recommended {
		t.Fatalf("integration must expose local merge as the default: %#v", close)
	}
	for _, gate := range pendingGates("demo", ontostate.State{Phase: "open", Workflow: "full"}) {
		if strings.Contains(strings.ToLower(gate.Question), "the user") {
			t.Errorf("recorded review must not claim a user supplied it: %q", gate.Question)
		}
	}
}

func TestGateCommandRejectsMalformedState(t *testing.T) {
	dir := prepWorkspace(t)
	seedCloseState(t, dir, ontostate.State{
		Change: "demo", Workflow: "unknown", Phase: "close", Created: "2026-07-10",
	})
	if _, err := runOnto(t, "gate", "demo", "--dir", dir); err == nil || !strings.Contains(err.Error(), "workflow") {
		t.Fatalf("gate must reject malformed state, got %v", err)
	}
}

func TestGateCommand_UnreceiptedMergedMarkerRemainsPending(t *testing.T) {
	dir := prepWorkspace(t)
	changeDir := filepath.Join(dir, "docs", "changes", "demo")
	seedCloseState(t, dir, ontostate.State{
		Change: "demo", Workflow: "light", Phase: "close", BaseRef: "abc123", BaseBranch: "main",
		Verify: ontostate.Verify{Result: "pass"}, Close: ontostate.Close{Merged: true},
		Integration: "merge", CloseConfirmed: "reviewed",
	})
	if err := os.Remove(mergeReceiptPath(changeDir)); err != nil {
		t.Fatal(err)
	}
	out, err := runOnto(t, "gate", "demo", "--dir", dir, "--json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"id": "close-merged"`) {
		t.Fatalf("unreceipted marker must leave merge gate pending:\n%s", out)
	}
}
