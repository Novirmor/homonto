package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStorePersistenceAndTraversalRejection(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}

	// Traversal IDs must fail closed.
	for _, bad := range []string{"", "../etc", "a/b", "run.1", ".hidden"} {
		if err := ValidateID(bad); err == nil {
			t.Errorf("ValidateID(%q) succeeded, want error", bad)
		}
		if _, _, err := s.GetRun(bad); err == nil {
			t.Errorf("GetRun(%q) succeeded, want error", bad)
		}
	}

	now := time.Now().UTC()
	r := RunRecord{
		ID:        "run-1",
		ProjectID: "proj",
		Title:     "Fix bug",
		Task:      "Fix bug",
		Workflow:  "quick",
		Runner:    "mock",
		Status:    StatusQueued,
		Usage:     &Usage{CPUPct: 12.5, RSSBytes: 1024, ProcCount: 1},
		CreatedAt: now,
	}
	if err := s.SaveRun(r); err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.GetRun("run-1")
	if err != nil || !ok {
		t.Fatalf("GetRun: ok=%v err=%v", ok, err)
	}
	if got.Usage != nil {
		t.Fatalf("live Usage must not be persisted, got %+v", got.Usage)
	}
	if got.Title != "Fix bug" {
		t.Fatalf("Title = %q", got.Title)
	}

	if err := s.AppendEvent("run-1", Event{Seq: 1, Type: "text", Text: "hello"}); err != nil {
		t.Fatal(err)
	}
	if err := s.AppendEvent("run-1", Event{Seq: 2, Type: "status", Text: "done"}); err != nil {
		t.Fatal(err)
	}
	evs, err := s.ReadEvents("run-1")
	if err != nil || len(evs) != 2 || evs[1].Seq != 2 {
		t.Fatalf("ReadEvents = %+v, err=%v", evs, err)
	}

	if err := s.DeleteRun("run-1"); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.GetRun("run-1"); err != nil || ok {
		t.Fatalf("expected run-1 deleted, ok=%v err=%v", ok, err)
	}
}

func TestRegistryCRUDAndSlugDeduplication(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	reg, err := OpenRegistry(filepath.Join(root, "factory.json"))
	if err != nil {
		t.Fatal(err)
	}
	p1 := filepath.Join(root, "a", "my-app")
	p2 := filepath.Join(root, "b", "my-app")
	for _, p := range []string{p1, p2} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	e1, err := reg.Register(p1)
	if err != nil {
		t.Fatal(err)
	}
	if e1.ID != "my-app" {
		t.Fatalf("e1.ID = %q, want my-app", e1.ID)
	}
	// Re-registering same path returns existing entry.
	e1Again, err := reg.Register(p1)
	if err != nil || e1Again.ID != e1.ID {
		t.Fatalf("re-register = %+v, err=%v", e1Again, err)
	}

	e2, err := reg.Register(p2)
	if err != nil {
		t.Fatal(err)
	}
	if e2.ID != "my-app-2" {
		t.Fatalf("e2.ID = %q, want my-app-2", e2.ID)
	}

	if err := reg.Remove(e1.ID); err != nil {
		t.Fatal(err)
	}
	list, err := reg.List()
	if err != nil || len(list) != 1 || list[0].ID != "my-app-2" {
		t.Fatalf("List = %+v, err=%v", list, err)
	}
}
