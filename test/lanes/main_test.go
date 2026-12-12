package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckRequiresEveryTestFileOnce(t *testing.T) {
	t.Parallel()
	entries := []entry{{lane: "unit", path: "a/x_test.go"}, {lane: "unit", path: "a/x_test.go"}, {lane: "engine", path: "gone_test.go"}}
	err := check(entries, []string{"a/x_test.go", "b/new_test.go"})
	if err == nil {
		t.Fatal("check accepted a duplicate, a missing and an unlisted file")
	}
	for _, want := range []string{"listed twice: a/x_test.go", "not in test/lanes.txt: b/new_test.go", "listed but missing: gone_test.go"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("check error lacks %q:\n%v", want, err)
		}
	}
	if err := check([]entry{{lane: "unit", path: "a/x_test.go"}}, []string{"a/x_test.go"}); err != nil {
		t.Fatalf("complete inventory refused: %v", err)
	}
}

func TestReadInventoryRefusesUnknownLanesAndFlags(t *testing.T) {
	t.Parallel()
	for _, line := range []string{"fast a_test.go", "unit a_test.go slow", "unit"} {
		path := filepath.Join(t.TempDir(), "lanes.txt")
		if err := os.WriteFile(path, []byte("# header\n"+line+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := readInventory(path); err == nil {
			t.Errorf("accepted %q", line)
		}
	}
}
