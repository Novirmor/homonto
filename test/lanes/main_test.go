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

func TestCheckGuaranteesNeedsATestPerGuarantee(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	guidePath := filepath.Join(dir, "guide.md")
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(guidePath, "| ID | Guarantee |\n|---|---|\n| S1 | one |\n| S2 | two |\n")
	write(filepath.Join(dir, "a_test.go"), "package s\nfunc TestS1_Attack(t *testing.T) {}\nfunc TestS3_Unknown(t *testing.T) {}\n")
	_, err := checkGuarantees(guidePath, dir)
	if err == nil || !strings.Contains(err.Error(), "S2 has no TestS2_ test") || !strings.Contains(err.Error(), "attacks S3") {
		t.Fatalf("check missed an untested or unknown guarantee: %v", err)
	}
	write(filepath.Join(dir, "a_test.go"), "package s\nfunc TestS1_Attack(t *testing.T) {}\nfunc TestS2_Attack(t *testing.T) {}\n")
	if n, err := checkGuarantees(guidePath, dir); err != nil || n != 2 {
		t.Fatalf("complete coverage refused: %d, %v", n, err)
	}
}
