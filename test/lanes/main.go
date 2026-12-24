// Command lanes checks the test lane inventory (test/lanes.txt) and runs the
// tests of one lane (ADR 0098, docs/agents/testing.md).
//
//	go run ./test/lanes check
//	go run ./test/lanes run <lane> [go test flags...]
//
// Until tests move into their lane's package, a package can hold tests of
// several lanes; run selects that lane's tests by name with -run.
package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
)

const (
	inventory = "test/lanes.txt"
	// guide lists the numbered safety guarantees; test/safety attacks them.
	guide     = "docs/agents/testing.md"
	safetyDir = "test/safety"
)

var lanes = []string{"unit", "projection", "engine", "safety", "compat", "evals"}

// skipDirs are never searched for test files.
var skipDirs = map[string]bool{
	".git": true, "testdata": true, ".claude": true, ".codegraph": true,
	"node_modules": true, "dist": true, "bin": true, ".homonto": true, ".opencode": true,
}

type entry struct {
	lane, path string
	wording    bool
}

func main() {
	if len(os.Args) < 2 {
		fail(errors.New("usage: lanes check | lanes run <lane> [go test flags...]"))
	}
	entries, err := readInventory(inventory)
	if err != nil {
		fail(err)
	}
	files, err := testFiles(".")
	if err != nil {
		fail(err)
	}
	if err := check(entries, files); err != nil {
		fail(err)
	}
	switch os.Args[1] {
	case "check":
		n, err := checkGuarantees(guide, safetyDir)
		if err != nil {
			fail(err)
		}
		fmt.Printf("lanes: %d test files, each in one lane; %d safety guarantees, each attacked by a test\n", len(entries), n)
	case "run":
		if len(os.Args) < 3 || !slices.Contains(lanes, os.Args[2]) {
			fail(fmt.Errorf("run needs a lane: %s", strings.Join(lanes, ", ")))
		}
		if err := run(entries, os.Args[2], os.Args[3:]); err != nil {
			fail(err)
		}
	default:
		fail(fmt.Errorf("unknown command %q", os.Args[1]))
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "lanes:", err)
	os.Exit(1)
}

func readInventory(path string) ([]entry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var out []entry
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 || len(fields) > 3 || (len(fields) == 3 && fields[2] != "wording") {
			return nil, fmt.Errorf("%s:%d: want <lane> <path> [wording]", path, n)
		}
		if !slices.Contains(lanes, fields[0]) {
			return nil, fmt.Errorf("%s:%d: unknown lane %q", path, n, fields[0])
		}
		out = append(out, entry{lane: fields[0], path: fields[1], wording: len(fields) == 3})
	}
	return out, sc.Err()
}

// testFiles lists every Go test file under root, slash-separated.
func testFiles(root string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, "_test.go") {
			out = append(out, filepath.ToSlash(path))
		}
		return nil
	})
	return out, err
}

// check requires every test file to be listed exactly once and every listed
// file to exist.
func check(entries []entry, files []string) error {
	listed := map[string]int{}
	var problems []string
	for _, e := range entries {
		listed[e.path]++
		if listed[e.path] == 2 {
			problems = append(problems, "listed twice: "+e.path)
		}
	}
	for _, f := range files {
		if listed[f] == 0 {
			problems = append(problems, "not in "+inventory+": "+f)
		}
	}
	for path := range listed {
		if !slices.Contains(files, path) {
			problems = append(problems, "listed but missing: "+path)
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return errors.New(strings.Join(problems, "\n  "))
	}
	return nil
}

var testFunc = regexp.MustCompile(`(?m)^func ((?:Test|Fuzz)\w*)\(`)

// run tests one lane: whole packages whose test files are all in the lane in
// one go test call, and each mixed package in its own call selecting the
// lane's tests by name.
func run(entries []entry, lane string, flags []string) error {
	byDir := map[string][]entry{}
	for _, e := range entries {
		dir := filepath.Dir(e.path)
		byDir[dir] = append(byDir[dir], e)
	}
	var whole []string
	mixed := map[string][]string{}
	for dir, es := range byDir {
		var names []string
		all := true
		for _, e := range es {
			if e.lane != lane {
				all = false
				continue
			}
			src, err := os.ReadFile(e.path)
			if err != nil {
				return err
			}
			for _, m := range testFunc.FindAllSubmatch(src, -1) {
				names = append(names, string(m[1]))
			}
		}
		switch {
		case all:
			whole = append(whole, "./"+dir)
		case len(names) > 0:
			sort.Strings(names)
			mixed["./"+dir] = names
		}
	}
	sort.Strings(whole)
	type result struct {
		name string
		out  []byte
		err  error
	}
	var wg sync.WaitGroup
	results := make(chan result, len(mixed)+1)
	goTest := func(name string, args ...string) {
		defer wg.Done()
		cmd := exec.Command("go", append(append([]string{"test"}, flags...), args...)...)
		var b bytes.Buffer
		cmd.Stdout, cmd.Stderr = &b, &b
		err := cmd.Run()
		results <- result{name, b.Bytes(), err}
	}
	if len(whole) > 0 {
		wg.Add(1)
		go goTest("packages wholly in "+lane, whole...)
	}
	dirs := make([]string, 0, len(mixed))
	for dir := range mixed {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	for _, dir := range dirs {
		wg.Add(1)
		go goTest(dir, dir, "-run", "^("+strings.Join(mixed[dir], "|")+")$")
	}
	wg.Wait()
	close(results)
	failed := 0
	for r := range results {
		_, _ = os.Stdout.Write(r.out)
		if r.err != nil {
			failed++
			fmt.Fprintf(os.Stderr, "lanes: %s: %v\n", r.name, r.err)
		}
	}
	if failed > 0 {
		return fmt.Errorf("%s lane: %d go test call(s) failed", lane, failed)
	}
	return nil
}

var (
	guaranteeRow = regexp.MustCompile(`(?m)^\| S(\d+) \|`)
	safetyTest   = regexp.MustCompile(`(?m)^func TestS(\d+)_\w+\(`)
)

// checkGuarantees requires every guarantee in the guide to have a test in
// dir named TestS<n>_..., and every such test to name a listed guarantee. It
// returns the number of guarantees.
func checkGuarantees(guidePath, dir string) (int, error) {
	doc, err := os.ReadFile(guidePath)
	if err != nil {
		return 0, err
	}
	listed := map[string]bool{}
	for _, m := range guaranteeRow.FindAllSubmatch(doc, -1) {
		listed[string(m[1])] = true
	}
	if len(listed) == 0 {
		return 0, fmt.Errorf("%s lists no safety guarantees", guidePath)
	}
	files, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
	if err != nil {
		return 0, err
	}
	tested := map[string]bool{}
	var problems []string
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			return 0, err
		}
		for _, m := range safetyTest.FindAllSubmatch(src, -1) {
			id := string(m[1])
			tested[id] = true
			if !listed[id] {
				problems = append(problems, fmt.Sprintf("%s: a test attacks S%s, which %s does not list", f, id, guidePath))
			}
		}
	}
	for id := range listed {
		if !tested[id] {
			problems = append(problems, fmt.Sprintf("S%s has no TestS%s_ test in %s", id, id, dir))
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return 0, errors.New(strings.Join(problems, "\n  "))
	}
	return len(listed), nil
}
