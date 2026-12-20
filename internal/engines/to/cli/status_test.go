package tocli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/engines/to/state"
)

func TestStatusAndHandoffPointToFirstOpenTask(t *testing.T) {
	t.Parallel()
	root := setUpGatedWorkspace(t)
	run(t, false, "new", "demo", "--dir", root)
	run(t, false, "phase", "demo", "--dir", root)
	path := planPath(root, "demo")
	writeFile(t, path, "```md\n- [ ] example\n```\n+ [X] landed\n\n* [ ] private outcome\n- [ ] later\n## Verification\n- [ ] output\n")
	status := run(t, false, "status", "--dir", root)
	if !strings.Contains(status, "1/3") || !strings.Contains(status, "plan.md:6") || strings.Contains(status, "private outcome") {
		t.Fatalf("progress: %s", status)
	}
	var entries []struct {
		Progress struct{ Completed, Total, FirstUncheckedLine int }
	}
	data := run(t, false, "status", "--json", "--dir", root)
	if err := json.Unmarshal([]byte(data), &entries); err != nil || len(entries) != 1 || entries[0].Progress.FirstUncheckedLine != 6 || entries[0].Progress.Completed != 1 || entries[0].Progress.Total != 3 || strings.Contains(data, "private outcome") {
		t.Fatalf("status JSON: %s", data)
	}
	if got := run(t, false, "handoff", "demo", "--dir", root); !strings.Contains(got, "plan.md:6") || !strings.Contains(got, "private outcome") {
		t.Fatalf("resume: %s", got)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(statePath(root, "demo"), path); err != nil {
		t.Fatal(err)
	}
	if got := run(t, false, "status", "--dir", root); !strings.Contains(got, "plan.md") || strings.Contains(got, "0/0") {
		t.Fatalf("unsafe plan: %s", got)
	}
	runErr(t, "handoff", "demo", "--dir", root)
}

func TestStatusDeliverySeparatesGenerations(t *testing.T) {
	t.Parallel()
	root := setUpGatedWorkspace(t)
	for _, id := range []string{"old", "newer", "bypassed", "abandoned", "pending"} {
		dir := filepath.Join(archiveDir(root), id+"-demo")
		if id == "pending" {
			dir = changeDir(root, "demo")
		}
		st := tostate.State{Change: "demo", ID: id, Phase: tostate.PhaseDone, Verified: id != "bypassed" && id != "abandoned"}
		if id == "abandoned" {
			st.Phase = tostate.PhaseAbandoned
		}
		if err := tostate.Save(filepath.Join(dir, tostate.FileName), st); err != nil {
			t.Fatal(err)
		}
	}
	before := auditSnapshot(t, tasksDir(root))
	var result struct {
		Tasks []struct{ Identity, RecoveryAction, Delivery string }
	}
	out := run(t, false, "status", "--delivery", "--json", "--dir", root)
	if err := json.Unmarshal([]byte(out), &result); err != nil || len(result.Tasks) != 3 {
		t.Fatalf("delivery inventory: %s", out)
	}
	want := map[string]string{"old": "reconcile-delivery", "newer": "reconcile-delivery", "pending": "complete-archive"}
	for _, task := range result.Tasks {
		if want[task.Identity] != task.RecoveryAction || task.Delivery != "unknown" {
			t.Fatalf("wrong delivery action: %s", out)
		}
		delete(want, task.Identity)
	}
	if len(want) != 0 || !reflect.DeepEqual(before, auditSnapshot(t, tasksDir(root))) {
		t.Fatalf("missing generations or inventory changed: %v", want)
	}
	runErr(t, "status", "--delivery", "--all", "--dir", root)
}

// TestStatus_TextOutputShape verifies the text (non-JSON) rendering of status:
// "name\tphase" per line, and the invalid-entry shape surfaces the underlying
// error inline.
func TestStatus_TextOutputShape(t *testing.T) {
	dir := setUpGatedWorkspace(t)
	run(t, false, "new", "alpha", "--dir", dir)
	run(t, false, "new", "beta", "--dir", dir)
	run(t, false, "phase", "beta", "--dir", dir)

	out := run(t, false, "status", "--dir", dir)
	if !strings.Contains(out, "alpha\tplan\n") {
		t.Errorf("status text %q missing an 'alpha\\tplan' line", out)
	}
	if !strings.Contains(out, "beta\tdo\n") {
		t.Errorf("status text %q missing a 'beta\\tdo' line", out)
	}
}

// TestStatus_TextOutputInvalidEntry verifies an invalid entry in text mode is
// reported as "name\tinvalid\t<error>" rather than aborting the listing.
func TestStatus_TextOutputInvalidEntry(t *testing.T) {
	dir := setUpGatedWorkspace(t)
	run(t, false, "new", "ok", "--dir", dir)
	writeFile(t, statePath(dir, "broken"), "phase: nonsense\n")
	out := run(t, false, "status", "--dir", dir)
	if !strings.Contains(out, "broken\tinvalid\t") {
		t.Errorf("status text %q missing a 'broken\\tinvalid\\t…' line", out)
	}
}

// TestStatus_EntryCarriesCreatedAndVerified verifies the JSON entry surface
// for a done-flag-but-active change carries the Verified flag.
func TestStatus_EntryCarriesCreatedAndVerified(t *testing.T) {
	dir := setUpGatedWorkspace(t)
	run(t, false, "new", "v", "--dir", dir)
	if err := tostate.Save(statePath(dir, "v"), tostate.State{
		Change: "v", Phase: tostate.PhaseDo, Created: "2030-09-09", Verified: true,
	}); err != nil {
		t.Fatal(err)
	}
	out := run(t, false, "status", "--json", "--dir", dir)
	for _, want := range []string{`"verified": true`, `"created": "2030-09-09"`, `"phase": "do"`} {
		if !strings.Contains(out, want) {
			t.Errorf("status JSON %q missing %s", out, want)
		}
	}
}
