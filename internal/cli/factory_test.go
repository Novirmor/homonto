package cli

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/Novirmor/homonto/internal/factory/store"
)

func TestFactoryLSAndStatusCommands(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveRun(store.RunRecord{
		ID:       "run-abc",
		Title:    "Sample run",
		Workflow: "quick",
		Runner:   "mock",
		Status:   store.StatusDone,
	}); err != nil {
		t.Fatal(err)
	}

	root := NewRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetArgs([]string{"factory", "ls", "--project", dir, "--json"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	var runs []store.RunRecord
	if err := json.Unmarshal(out.Bytes(), &runs); err != nil || len(runs) != 1 || runs[0].ID != "run-abc" {
		t.Fatalf("unexpected factory ls output: %s, err=%v", out.String(), err)
	}

	out.Reset()
	root.SetArgs([]string{"factory", "status", "run-abc", "--project", dir, "--json"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	var got store.RunRecord
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || got.Status != store.StatusDone {
		t.Fatalf("unexpected factory status output: %s, err=%v", out.String(), err)
	}
}
