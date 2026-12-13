// Package projection is the projection lane: config in, native files out.
//
// Each scenario in testdata/<name>/ is applied to a fresh set of directories
// and the whole result — every file and link homonto leaves, the plan it
// printed and the state it recorded — is compared to testdata/<name>/out.txtar.
// `go test ./test/projection -update` rewrites the trees; review the diff like
// code. Catalog prose is elided so a wording change never moves a golden.
package projection

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/plan"
	"github.com/Novirmor/homonto/internal/projection"
)

var update = flag.Bool("update", false, "rewrite the golden trees")

func TestScenarios(t *testing.T) {
	// The OpenCode CLI honors an absolute XDG_CONFIG_HOME even when Build
	// receives a different home. Set this once, before parallel subtests.
	t.Setenv("XDG_CONFIG_HOME", "")
	entries, err := os.ReadDir("testdata")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := filepath.Join("testdata", name)
			in, err := os.ReadFile(filepath.Join(dir, "in.txtar"))
			if err != nil {
				t.Fatal(err)
			}
			got := run(t, parseTxtar(in))
			golden := filepath.Join(dir, "out.txtar")
			if *update {
				if err := os.WriteFile(golden, got, 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("%v (run with -update to create it)", err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("projection differs from %s; run `go test ./test/projection -update` and review the diff\n%s", golden, firstDiff(want, got))
			}
		})
	}
}

// run lays out the input, applies each step and renders the result. Files
// under stepN/ are written over the tree before the Nth apply; everything else
// is the tree before the first. Top-level directories other than home are git
// repositories; repo/homonto.toml is the config.
func run(t *testing.T, files []txtarFile) []byte {
	t.Helper()
	root := t.TempDir()
	steps := map[int][]txtarFile{}
	for _, f := range files {
		n := 1
		if rest, ok := strings.CutPrefix(f.name, "step"); ok {
			fmt.Sscanf(rest, "%d", &n)
			f.name = rest[strings.Index(rest, "/")+1:]
		}
		steps[n] = append(steps[n], f)
	}
	for _, f := range steps[1] {
		top := strings.SplitN(f.name, "/", 2)[0]
		if top == "home" {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, top, ".git")); err == nil {
			continue
		}
		if err := os.MkdirAll(filepath.Join(root, top), 0o755); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command("git", "init", "-q", filepath.Join(root, top)).CombinedOutput(); err != nil {
			t.Fatalf("git init: %v: %s", err, out)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "home"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	for n := 1; n <= len(steps); n++ {
		if steps[n] == nil {
			t.Fatalf("step%d is missing", n)
		}
		write(t, root, steps[n])
		fmt.Fprintf(&out, "-- plan %d --\n%s", n, normalize(root, apply(t, root)))
	}
	out.Write(dump(t, root))
	return out.Bytes()
}

func write(t *testing.T, root string, files []txtarFile) {
	t.Helper()
	for _, f := range files {
		path := filepath.Join(root, f.name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, f.data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// apply plans and applies repo/homonto.toml, then checks that a second plan
// has nothing to do. It returns the rendered first plan.
func apply(t *testing.T, root string) string {
	t.Helper()
	config, home := filepath.Join(root, "repo", "homonto.toml"), filepath.Join(root, "home")
	p, err := projection.Build(context.Background(), config, home, "homonto")
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	sets, err := p.Plan()
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if err := p.Apply(context.Background(), sets); err != nil {
		t.Fatalf("apply: %v", err)
	}
	again, err := projection.Build(context.Background(), config, home, "homonto")
	if err != nil {
		t.Fatalf("rebuild: %v", err)
	}
	resets, err := again.Plan()
	if err != nil {
		t.Fatalf("replan: %v", err)
	}
	if plan.HasChanges(resets) {
		t.Errorf("a second apply would change:\n%s", plan.Render(resets))
	}
	return plan.Render(sets)
}

// dump renders every file and link under root as txtar sections.
func dump(t *testing.T, root string) []byte {
	t.Helper()
	var paths []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if !d.IsDir() {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(paths)
	var out bytes.Buffer
	for _, path := range paths {
		rel := filepath.ToSlash(strings.TrimPrefix(path, root+string(filepath.Separator)))
		info, err := os.Lstat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			if err != nil {
				t.Fatal(err)
			}
			dangling := ""
			if _, err := os.Stat(path); err != nil {
				dangling = " (dangling)"
			}
			fmt.Fprintf(&out, "-- %s -> %s%s --\n", rel, strings.TrimSuffix(normalize(root, target), "\n"), dangling)
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		label, body := render(rel, data)
		fmt.Fprintf(&out, "-- %s%s --\n%s", rel, label, normalize(root, body))
	}
	return out.Bytes()
}

// render decides how much of a file the golden records. Generated config,
// state and agent frontmatter are recorded; catalog prose and plugin code are
// not, because they are copied, not projected.
func render(rel string, data []byte) (label, body string) {
	switch {
	case strings.HasSuffix(rel, "/.homonto/state.json") || strings.HasPrefix(filepath.Base(rel), "state.") && strings.Contains(rel, "/.homonto/"):
		return " (state)", renderState(data)
	case strings.Contains(rel, "/.homonto/catalog/subagents/"):
		return " (frontmatter)", frontmatter(string(data))
	case strings.Contains(rel, "/.homonto/catalog/") && !strings.HasSuffix(rel, ".json"):
		return " (catalog)", ""
	}
	return "", string(data)
}

// frontmatter keeps an agent's frontmatter, with its policy decoded.
func frontmatter(s string) string {
	rest, ok := strings.CutPrefix(s, "---\n")
	if !ok {
		return ""
	}
	end := strings.Index(rest, "\n---\n")
	if end < 0 {
		return ""
	}
	var b strings.Builder
	for line := range strings.Lines(rest[:end+1]) {
		if enc, ok := strings.CutPrefix(line, "homonto_policy: "); ok {
			raw, err := base64.StdEncoding.DecodeString(strings.Trim(strings.TrimSpace(enc), `"`))
			var v map[string]any
			if err == nil && json.Unmarshal(raw, &v) == nil {
				line = "homonto_policy (decoded):\n" + policy(v)
			}
		}
		b.WriteString(line)
	}
	return b.String()
}

// policy prints a decoded Claude Code agent policy one rule per line.
func policy(v map[string]any) string {
	var b strings.Builder
	for _, k := range slices.Sorted(maps.Keys(v)) {
		list, ok := v[k].([]any)
		if !ok {
			fmt.Fprintf(&b, "  %s: %v\n", k, v[k])
			continue
		}
		fmt.Fprintf(&b, "  %s:\n", k)
		for _, item := range list {
			if rule, ok := item.(map[string]any); ok && len(rule) == 2 && rule["action"] != nil && rule["pattern"] != nil {
				fmt.Fprintf(&b, "    %v %v\n", rule["action"], rule["pattern"])
				continue
			}
			line, _ := json.Marshal(item)
			fmt.Fprintf(&b, "    %s\n", line)
		}
	}
	return b.String()
}

// renderState records each managed key and where it came from. Desired values
// are in the plan; applied hashes, events and versions change with every
// catalog edit and are left out.
func renderState(data []byte) string {
	var s struct {
		SchemaVersion int                                   `json:"schemaVersion"`
		Managed       map[string]map[string]json.RawMessage `json:"managed"`
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return "unreadable: " + err.Error() + "\n"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "schemaVersion %d\n", s.SchemaVersion)
	for _, tool := range slices.Sorted(maps.Keys(s.Managed)) {
		for _, key := range slices.Sorted(maps.Keys(s.Managed[tool])) {
			var e struct {
				Origin json.RawMessage `json:"origin"`
			}
			_ = json.Unmarshal(s.Managed[tool][key], &e)
			var origin bytes.Buffer
			_ = json.Compact(&origin, e.Origin)
			fmt.Fprintf(&b, "%s %s %s\n", tool, key, origin.String())
		}
	}
	return b.String()
}

var (
	hashRE = regexp.MustCompile(`\b[0-9a-f]{64}\b`)
	timeRE = regexp.MustCompile(`\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?Z`)
)

// normalize replaces the temporary root, hashes and times, and ends the text
// with a newline.
func normalize(root, s string) string {
	s = strings.ReplaceAll(s, root, "$ROOT")
	s = hashRE.ReplaceAllString(s, "<sha256>")
	s = timeRE.ReplaceAllString(s, "<time>")
	if s != "" && !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	return s
}

func firstDiff(want, got []byte) string {
	w, g := strings.Split(string(want), "\n"), strings.Split(string(got), "\n")
	for i := 0; i < len(w) || i < len(g); i++ {
		var wl, gl string
		if i < len(w) {
			wl = w[i]
		}
		if i < len(g) {
			gl = g[i]
		}
		if wl != gl {
			return fmt.Sprintf("line %d:\n  want: %s\n  got:  %s", i+1, wl, gl)
		}
	}
	return ""
}

type txtarFile struct {
	name string
	data []byte
}

// parseTxtar reads the txtar format: "-- name --" lines start each file.
func parseTxtar(data []byte) []txtarFile {
	var files []txtarFile
	for line := range strings.Lines(string(data)) {
		trimmed := strings.TrimSuffix(line, "\n")
		if strings.HasPrefix(trimmed, "-- ") && strings.HasSuffix(trimmed, " --") && len(trimmed) > 6 {
			files = append(files, txtarFile{name: trimmed[3 : len(trimmed)-3]})
			continue
		}
		if len(files) > 0 {
			files[len(files)-1].data = append(files[len(files)-1].data, line...)
		}
	}
	return files
}
